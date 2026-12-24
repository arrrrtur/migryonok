import { useSyncExternalStore } from 'react';

/** Маленькое внешнее хранилище для useSyncExternalStore: значение + подписчики. */
export function createStore<T>(initial: T) {
  let value = initial;
  const subs = new Set<() => void>();
  return {
    get: () => value,
    set(next: T) {
      value = next;
      for (const f of subs) f();
    },
    subscribe(f: () => void) {
      subs.add(f);
      return () => {
        subs.delete(f);
      };
    },
  };
}

export type Store<T> = ReturnType<typeof createStore<T>>;

export function useStore<T>(s: Store<T>): T {
  return useSyncExternalStore(s.subscribe, s.get, s.get);
}

/** Владелец данных на устройстве; '' — ещё не известен. */
let owner = '';
const scoped = (key: string) => (owner ? `${key}.${owner}` : key);

/** Ключи прошлых версий, где данные лежали без владельца. */
const LEGACY_KEYS = ['mg.draft', 'mg.outbox', 'mg.undo'];

/**
 * Данные на устройстве принадлежат одному аккаунту Telegram: в одном клиенте их бывает несколько, а
 * localStorage у вебвью может быть общим. Вызывается один раз при запуске, до первого чтения.
 */
export function setStorageOwner(id: string) {
  owner = id;
  if (!id) return;
  try {
    for (const key of LEGACY_KEYS) {
      const old = localStorage.getItem(key);
      if (old == null) continue;
      if (localStorage.getItem(scoped(key)) == null) localStorage.setItem(scoped(key), old);
      localStorage.removeItem(key);
    }
  } catch {
    /* хранилище запрещено — живём без него */
  }
}

/** JSON из localStorage; битое значение или недоступное хранилище — null. */
export function readLocal<T>(key: string): T | null {
  try {
    const raw = localStorage.getItem(scoped(key));
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

/** Пишет JSON; false — хранилище переполнено или запрещено. */
export function writeLocal(key: string, value: unknown): boolean {
  try {
    if (value == null) localStorage.removeItem(scoped(key));
    else localStorage.setItem(scoped(key), JSON.stringify(value));
    return true;
  } catch {
    return false;
  }
}
