// Очередь новых записей, которые не удалось отправить: нет сети, сервер недоступен или подпись
// запуска устарела. Лежит в localStorage и уходит сама — при запуске, при появлении сети, при
// возврате в приложение и раз в 30 секунд. У каждой записи свой client_id, поэтому повтор после
// потерянного ответа не создаёт второй приступ.
import { ApiError } from '../api/client';
import type { Attack, AttackInput } from '../api/types';
import { createStore, readLocal, useStore, writeLocal } from './store';
import { now } from './time';

export interface OutboxItem {
  client_id: string;
  body: AttackInput & { client_id: string };
  /** Когда запись легла в очередь, ISO UTC. */
  queued_at: string;
  /** Сервер отклонил запись как неверную: не отправляем, пока пользователь её не исправит. */
  rejected?: boolean;
}

const KEY = 'mg.outbox';
const RETRY_MS = 30_000;

const store = createStore<OutboxItem[]>(readLocal<OutboxItem[]>(KEY) ?? []);

export const useOutbox = () => useStore(store);
export const outboxItems = () => store.get();
export const outboxItem = (clientId: string) => store.get().find((i) => i.client_id === clientId) ?? null;
const waiting = () => store.get().filter((i) => !i.rejected);

function save(items: OutboxItem[]) {
  writeLocal(KEY, items.length ? items : null);
  store.set(items);
}

/**
 * Ошибка, после которой запись стоит сохранить на телефоне и отправить позже: запрос не дошёл
 * (fetch бросает TypeError), сервер временно недоступен (5xx, 408, 429) или initData устарела
 * (401 — после перезапуска Mini App подпись будет свежей). Остальные 4xx — ошибка в данных.
 */
export function isRetryable(e: unknown): boolean {
  if (e instanceof ApiError) return e.status >= 500 || [401, 408, 429].includes(e.status);
  return e instanceof TypeError;
}

export function enqueue(body: AttackInput & { client_id: string }) {
  const items = store.get().filter((i) => i.client_id !== body.client_id);
  save([...items, { client_id: body.client_id, body, queued_at: now().toUTC().toISO()! }]);
}

/** Запись исправлена и сохранена или удалена пользователем. */
export function dropFromOutbox(clientId: string) {
  save(store.get().filter((i) => i.client_id !== clientId));
}

let flushing: Promise<number> | null = null;

/**
 * Отправляет очередь по порядку. Возвращает число отправленных. На ошибке, которую стоит
 * повторить, останавливается; запись, которую сервер отклонил как неверную, помечает и идёт дальше:
 * она остаётся на телефоне и ждёт, пока пользователь её исправит или удалит.
 */
export function flushOutbox(send: (b: AttackInput) => Promise<Attack>, onSent?: () => void): Promise<number> {
  // Без записей функция ниже завершилась бы до присваивания flushing, и очередь больше не отправлялась бы.
  if (!flushing && !waiting().length) return Promise.resolve(0);
  flushing ??= (async () => {
    let sent = 0;
    try {
      for (const item of waiting()) {
        try {
          await send(item.body);
          sent++;
        } catch (e) {
          if (isRetryable(e)) break;
          console.warn('outbox: запись отклонена сервером', e);
          save(store.get().map((i) => (i.client_id === item.client_id ? { ...i, rejected: true } : i)));
          continue;
        }
        dropFromOutbox(item.client_id);
      }
    } finally {
      flushing = null;
    }
    if (sent > 0) onSent?.();
    return sent;
  })();
  return flushing;
}

/** Запускает автоматическую отправку. Возвращает функцию остановки. */
export function startOutbox(send: (b: AttackInput) => Promise<Attack>, onSent?: () => void): () => void {
  const flush = () => {
    if (waiting().length) void flushOutbox(send, onSent);
  };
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

/** Удаляет все записи: «Удалить все данные». */
export function clearOutbox() {
  save([]);
}
