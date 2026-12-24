// Действие с «Отменить»: удаление выполняется не сразу, а через 5 секунд. Одно отложенное
// действие на приложение; панель с кнопкой живёт в корне и переживает переход между экранами.
// Действие выполняется сразу, если пользователь начал новое или свернул приложение.
import { createStore, readLocal, useStore, writeLocal } from './store';

export const UNDO_MS = 5000;

export interface UndoAction {
  /** Что откладываем: `attack:42`, `draft`. */
  key: string;
  /** Текст панели: «Приступ удалён». */
  text: string;
  commit: () => Promise<void> | void;
  undo?: () => void;
  /**
   * Отложенное удаление приступа переживает выгрузку вебвью: id лежит в localStorage, и при
   * следующем запуске удаление выполняется.
   */
  attackId?: number;
}

const PERSIST_KEY = 'mg.undo';

const store = createStore<UndoAction | null>(null);
let timer: ReturnType<typeof setTimeout> | null = null;

export const usePendingUndo = () => useStore(store);

/** id приступов, удалённых с «Отменить»: скрыты в списках, пока данные не обновятся с сервера. */
const hidden = createStore<ReadonlySet<number>>(new Set());
export const useHiddenAttacks = () => useStore(hidden);

function setHidden(id: number, on: boolean) {
  const next = new Set(hidden.get());
  if (on) next.add(id);
  else next.delete(id);
  hidden.set(next);
}

/** Откладывает действие на UNDO_MS. Предыдущее отложенное выполняется сразу. */
export function scheduleUndo(a: UndoAction, ms = UNDO_MS) {
  commitNow();
  store.set(a);
  if (a.attackId != null) {
    setHidden(a.attackId, true);
    writeLocal(PERSIST_KEY, { attack_id: a.attackId });
  }
  timer = setTimeout(commitNow, ms);
}

/** «Отменить»: действие не выполняется. */
export function undo() {
  const a = store.get();
  if (!a) return;
  if (timer) clearTimeout(timer);
  timer = null;
  store.set(null);
  if (a.attackId != null) {
    setHidden(a.attackId, false);
    writeLocal(PERSIST_KEY, null);
  }
  a.undo?.();
}

/** Забывает отложенное действие, не выполняя его: данных, к которым оно относится, больше нет. */
export function dropUndo() {
  if (timer) clearTimeout(timer);
  timer = null;
  store.set(null);
  writeLocal(PERSIST_KEY, null);
}

/** Выполняет отложенное действие сейчас (истекло время, новое действие, приложение свернули). */
export function commitNow(): Promise<void> {
  const a = store.get();
  if (!a) return Promise.resolve();
  if (timer) clearTimeout(timer);
  timer = null;
  store.set(null);
  return Promise.resolve(a.commit()).then(
    () => {
      if (a.attackId != null) writeLocal(PERSIST_KEY, null);
    },
    (e: unknown) => console.warn('undo: действие не выполнено', e),
  );
}

/**
 * При запуске выполняет удаление, которое не успело уйти до выгрузки вебвью, и выполняет
 * отложенное действие при сворачивании приложения. Возвращает функцию остановки.
 */
export function startUndo(deleteAttack: (id: number) => Promise<void>): () => void {
  const left = readLocal<{ attack_id?: number }>(PERSIST_KEY);
  if (left?.attack_id != null && store.get()?.attackId !== left.attack_id) {
    const id = left.attack_id;
    setHidden(id, true);
    deleteAttack(id).then(() => writeLocal(PERSIST_KEY, null), () => {});
  }
  const onHide = () => {
    if (document.visibilityState === 'hidden') void commitNow();
  };
  document.addEventListener('visibilitychange', onHide);
  return () => document.removeEventListener('visibilitychange', onHide);
}
