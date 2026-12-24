// Последние данные экранов на устройстве: приложение открывается сразу, не дожидаясь сервера, и
// работает, когда он не отвечает. Лежат в localStorage под id пользователя, вместе с черновиком и
// очередью удаляются при «Удалить все данные».
import type { QueryClient, QueryKey } from '@tanstack/react-query';
import { readLocal, writeLocal } from './store';

const KEY = 'mg.cache';
/** Ссылку врачу (doctor-link) не храним: по ней отчёт открывается без входа. */
const KINDS = new Set(['me', 'medications', 'triggers', 'today', 'calendar', 'attack', 'insights', 'report', 'reminders', 'midas', 'visit']);
/** Обязательные для запуска; остальное — самые свежие, не больше MAX_EXTRA. */
const CORE = new Set(['me', 'medications', 'triggers', 'today']);
const MAX_EXTRA = 24;
const MAX_AGE_MS = 30 * 24 * 3600_000;
const SAVE_DELAY_MS = 500;

interface Saved {
  /** Версия приложения: форма данных могла измениться, чужие не читаем. */
  version: string;
  entries: { key: QueryKey; data: unknown; at: number }[];
}

export function restoreCache(qc: QueryClient, version: string) {
  const saved = readLocal<Saved>(KEY);
  if (!saved) return;
  if (saved.version !== version || !Array.isArray(saved.entries)) {
    writeLocal(KEY, null);
    return;
  }
  for (const e of saved.entries) {
    if (Date.now() - e.at < MAX_AGE_MS) qc.setQueryData(e.key, e.data, { updatedAt: e.at });
  }
}

function snapshot(qc: QueryClient): Saved['entries'] {
  const all = qc.getQueryCache().getAll()
    .filter((q) => q.state.data !== undefined && KINDS.has(String(q.queryKey[0])))
    .map((q) => ({ key: q.queryKey, data: q.state.data, at: q.state.dataUpdatedAt }));
  const core = all.filter((e) => CORE.has(String(e.key[0])));
  const extra = all.filter((e) => !CORE.has(String(e.key[0]))).sort((a, b) => b.at - a.at);
  return [...core, ...extra.slice(0, MAX_EXTRA)];
}

/** Сохраняет данные экранов по мере обновления. Возвращает функцию остановки. */
export function startCache(qc: QueryClient, version: string): () => void {
  let timer: ReturnType<typeof setTimeout> | null = null;
  const save = () => {
    if (timer) clearTimeout(timer);
    timer = null;
    const entries = snapshot(qc);
    if (!entries.length) return void writeLocal(KEY, null);
    // Не помещается — хватит того, без чего приложение не откроется.
    if (!writeLocal(KEY, { version, entries })) {
      writeLocal(KEY, null);
      writeLocal(KEY, { version, entries: entries.filter((e) => CORE.has(String(e.key[0]))) });
    }
  };
  const unsubscribe = qc.getQueryCache().subscribe((e) => {
    if (e.type === 'removed' || (e.type === 'updated' && e.action.type === 'success')) timer ??= setTimeout(save, SAVE_DELAY_MS);
  });
  const onHide = () => {
    if (document.visibilityState === 'hidden' && timer) save();
  };
  document.addEventListener('visibilitychange', onHide);
  return () => {
    unsubscribe();
    document.removeEventListener('visibilitychange', onHide);
    if (timer) clearTimeout(timer);
  };
}

/** Забывает сохранённые данные: после сбоя экрана или удаления дневника. */
export const clearCache = () => void writeLocal(KEY, null);
