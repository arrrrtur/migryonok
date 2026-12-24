// Очередь действий, которые не удалось отправить: нет сети, сервер недоступен или подпись запуска
// устарела. Лежит в localStorage и уходит сама по порядку: при запуске, при появлении сети, при
// возврате в приложение и раз в 30 секунд. У каждого действия свой ключ, поэтому повтор после
// потерянного ответа не создаёт второй приступ, замер или приём.
import { ApiError } from '../api/client';
import type { AttackInput } from '../api/types';
import { createdBy, refsOf, resolveId, type Ids, type Op } from './pending';
import { createStore, readLocal, useStore, writeLocal } from './store';
import { now } from './time';

export type CreateOp = Extract<Op, { kind: 'create' }>;

export interface Outbox {
  ops: Op[];
  ids: Ids;
}

/** Отправляет действие; возвращает пары «временный id — настоящий». */
export type Send = (op: Op, id: (local: number) => number) => Promise<[number, number][]>;
/** Обновляет данные экранов после отправки; false — не вышло, результат пока держим на устройстве. */
export type Refresh = () => Promise<boolean>;

const KEY = 'mg.outbox';
const RETRY_MS = 30_000;
/** Сколько соответствий id помнить: экран мог остаться открытым с временным id. */
const KEEP_IDS = 200;

const EMPTY: Outbox = { ops: [], ids: {} };
const store = createStore<Outbox>(EMPTY);

export const useOutbox = () => useStore(store);
export const outbox = () => store.get();
export const waitingOps = (o = store.get()) => o.ops.filter((x) => !x.rejected && !x.sent);
export const serverId = (id: number) => resolveId(store.get().ids, id);
export const rejectedRecord = (key: string) =>
  (store.get().ops.find((o) => o.kind === 'create' && o.key === key) as CreateOp | undefined) ?? null;

let lastTemp = 0;
/** Временный id: отрицательный, на сервере таких нет. */
export function tempId(): number {
  lastTemp = Math.max(lastTemp + 1, Date.now() * 100);
  return -lastTemp;
}

function save(next: Partial<Outbox>) {
  const o = { ...store.get(), ...next };
  const ids = Object.entries(o.ids);
  if (ids.length > KEEP_IDS) o.ids = Object.fromEntries(ids.sort(([a], [b]) => Number(a) - Number(b)).slice(0, KEEP_IDS));
  const stored = writeLocal(KEY, o.ops.length || ids.length ? o : null);
  store.set(o);
  return stored;
}

/** Очередь прошлой версии: только новые приступы. */
interface OldItem {
  client_id: string;
  body: AttackInput;
  queued_at: string;
  rejected?: boolean;
}

/** Читает очередь с устройства. Вызывается при запуске, когда известен её владелец. */
export function loadOutbox() {
  const raw = readLocal<Outbox | OldItem[]>(KEY);
  if (!raw) return store.set(EMPTY);
  if (!Array.isArray(raw)) return store.set({ ops: raw.ops ?? [], ids: raw.ids ?? {} });
  save({
    ids: {},
    ops: raw.map((i) => ({
      kind: 'create', key: i.client_id, at: i.queued_at, id: tempId(), body: i.body,
      intakes: (i.body.intakes ?? []).map(tempId), ...(i.rejected ? { rejected: true } : {}),
    })),
  });
}

/**
 * Ошибка, после которой действие стоит сохранить на устройстве и отправить позже: запрос не дошёл
 * (fetch бросает TypeError), сервер временно недоступен (5xx, 408, 429) или initData устарела
 * (401 — после перезапуска Mini App подпись будет свежей). Остальные 4xx — ошибка в данных.
 */
export function isRetryable(e: unknown): boolean {
  if (e instanceof ApiError) return e.status >= 500 || [401, 408, 429].includes(e.status);
  return e instanceof TypeError;
}

/** Хранилище переполнено или запрещено: действие пропадёт, если закрыть приложение. */
export class StorageError extends Error {}

/** Кладёт действие в очередь; с прежним ключом — заменяет его на том же месте. */
export function enqueue(op: Op) {
  const { ops } = store.get();
  const known = ops.some((o) => o.key === op.key);
  if (save({ ops: known ? ops.map((o) => (o.key === op.key ? op : o)) : [...ops, op] })) return;
  save({ ops });
  throw new StorageError('outbox: действие не сохранено на устройстве');
}

const unresolved = (op: Op) => refsOf(op).filter((id) => serverId(id) < 0);

/** Действие нельзя отправить в обход очереди: перед ним ждут другие или то, на что оно ссылается. */
export const mustQueue = (op: Op) => waitingOps().length > 0 || unresolved(op).length > 0;

/** Убирает действие и всё, что без него не имеет смысла: замеры удалённого приступа, ответы о приёме. */
export function dropOp(key: string) {
  let { ops } = store.get();
  const gone = new Set(ops.filter((o) => o.key === key).flatMap(createdBy).filter((id) => serverId(id) < 0));
  ops = ops.filter((o) => o.key !== key);
  for (const o of ops) {
    if (refsOf(o).some((id) => gone.has(id))) for (const id of createdBy(o)) gone.add(id);
  }
  save({ ops: ops.filter((o) => !refsOf(o).some((id) => gone.has(id))) });
}

/** Действие записано в обход очереди: запоминаем настоящие id и убираем его. */
export function settleOp(key: string, ids: [number, number][]) {
  const o = store.get();
  save({ ids: { ...o.ids, ...Object.fromEntries(ids) }, ops: o.ops.filter((x) => x.key !== key) });
}

const mark = (key: string, p: Partial<Op>, ids: [number, number][] = []) => {
  const o = store.get();
  save({
    ids: { ...o.ids, ...Object.fromEntries(ids) },
    ops: o.ops.map((x) => (x.key === key ? ({ ...x, ...p } as Op) : x)),
  });
};

/** Первое действие, которое можно отправить. Ждущие отклонённую запись очередь не держат. */
const nextOp = () => waitingOps().find((o) => !unresolved(o).length);

let flushing: Promise<number> | null = null;

/**
 * Отправляет очередь по порядку. Возвращает число отправленных. На ошибке, которую стоит повторить,
 * останавливается; действие, которое сервер отклонил, помечает и идёт дальше: оно остаётся на
 * устройстве, пока пользователь его не увидит.
 */
export function flushOutbox(send: Send, refresh: Refresh): Promise<number> {
  // Без действий функция ниже завершилась бы до присваивания flushing, и очередь больше не отправлялась бы.
  if (!flushing && !nextOp() && !store.get().ops.some((o) => o.sent)) return Promise.resolve(0);
  flushing ??= (async () => {
    let count = 0;
    try {
      for (let op = nextOp(); op; op = nextOp()) {
        try {
          const ids = await send(op, serverId);
          mark(op.key, { sent: true }, ids);
          count++;
        } catch (e) {
          if (isRetryable(e)) break;
          console.warn('outbox: действие отклонено сервером', op.kind, e);
          mark(op.key, { rejected: true });
        }
      }
      const sent = new Set(store.get().ops.filter((o) => o.sent).map((o) => o.key));
      if (sent.size && (await refresh())) save({ ops: store.get().ops.filter((o) => !sent.has(o.key)) });
    } finally {
      flushing = null;
    }
    return count;
  })();
  return flushing;
}

/** Запускает автоматическую отправку. Возвращает функцию остановки. */
export function startOutbox(flush: () => void): () => void {
  const onVisible = () => {
    if (document.visibilityState === 'visible') flush();
  };
  window.addEventListener('online', flush);
  document.addEventListener('visibilitychange', onVisible);
  const timer = setInterval(flush, RETRY_MS);
  flush();
  return () => {
    window.removeEventListener('online', flush);
    document.removeEventListener('visibilitychange', onVisible);
    clearInterval(timer);
  };
}

/** Удаляет всю очередь: «Удалить все данные». */
export function clearOutbox() {
  save(EMPTY);
}

export const stamp = () => now().toUTC().toISO()!;
