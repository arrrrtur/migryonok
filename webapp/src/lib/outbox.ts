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
}

const KEY = 'mg.outbox';
const RETRY_MS = 30_000;

const store = createStore<OutboxItem[]>(readLocal<OutboxItem[]>(KEY) ?? []);

export const useOutbox = () => useStore(store);
export const outboxItems = () => store.get();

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

let flushing: Promise<number> | null = null;

/**
 * Отправляет очередь по порядку. Возвращает число отправленных. На ошибке, которую стоит
 * повторить, останавливается; запись, которую сервер отклонил как неверную, убирает — иначе она
 * держала бы очередь вечно.
 */
export function flushOutbox(send: (b: AttackInput) => Promise<Attack>, onSent?: () => void): Promise<number> {
  flushing ??= (async () => {
    let sent = 0;
    try {
      for (const item of [...store.get()]) {
        try {
          await send(item.body);
          sent++;
        } catch (e) {
          if (isRetryable(e)) break;
          console.warn('outbox: запись отклонена сервером', e);
        }
        save(store.get().filter((i) => i.client_id !== item.client_id));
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
    if (store.get().length) void flushOutbox(send, onSent);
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

/** Только для тестов. */
export function resetOutbox() {
  save([]);
}
