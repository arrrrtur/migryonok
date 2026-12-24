// Ошибки приложения уходят в журнал сервера, чтобы о сбое узнавать не от пользователя. Данных
// дневника в них нет: из сообщения убраны числа, строки в кавычках и всё, кроме латиницы, адрес
// экрана — без номера записи, из стека — только места в коде.
import { ApiError, api } from '../api/client';
import type { ErrorReport } from '../api/types';
import { isMock } from '../telegram/init';
import { APP_VERSION } from './version';

/** Одна и та же ошибка на экране может повторяться каждый кадр. */
const MAX_PER_LAUNCH = 5;
const MAX_FRAMES = 8;
const seen = new Set<string>();

const clean = (s: string) =>
  s.replace(/"[^"]*"?/g, '"…"').replace(/[^\x20-\x7e…]+/g, '…').replace(/\d+/g, 'N').slice(0, 200);

export function describeError(e: unknown, hash: string): ErrorReport {
  const err = e instanceof Error ? e : null;
  const frames = [...(err?.stack ?? '').matchAll(/([\w.-]+\.(?:js|tsx?)):(\d+:\d+)/g)].map((m) => `${m[1]}:${m[2]}`);
  return {
    name: clean(err?.name ?? 'Unknown').slice(0, 40),
    message: clean(err?.message ?? typeof e),
    screen: clean(hash.replace(/^#/, '').split('?')[0] || '/').slice(0, 60),
    version: APP_VERSION,
    stack: frames.slice(0, MAX_FRAMES),
  };
}

/** Нет связи и отказ сервера — не ошибка приложения: они видны в журнале сервера. */
const expected = (e: unknown) =>
  e instanceof ApiError || (e instanceof TypeError && /fetch|load failed|network|no response/i.test(e.message));

export function logError(e: unknown) {
  if (isMock || expected(e)) return;
  const r = describeError(e, window.location.hash);
  const key = `${r.name} ${r.message} ${r.stack[0]}`;
  if (seen.has(key) || seen.size >= MAX_PER_LAUNCH) return;
  seen.add(key);
  api.logError(r).catch(() => {});
}

export function startErrorLog() {
  window.addEventListener('error', (e) => {
    // Ошибка чужого скрипта приходит без подробностей: разбирать в ней нечего.
    if (e.error) logError(e.error);
  });
  window.addEventListener('unhandledrejection', (e) => logError(e.reason));
}
