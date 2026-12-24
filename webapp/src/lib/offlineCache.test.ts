import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QueryClient } from '@tanstack/react-query';
import { restoreCache, startCache } from './offlineCache';
import { readLocal, setStorageOwner, writeLocal } from './store';

const mem = new Map<string, string>();
vi.stubGlobal('localStorage', {
  getItem: (k: string) => mem.get(k) ?? null,
  setItem: (k: string, v: string) => mem.set(k, v),
  removeItem: (k: string) => mem.delete(k),
});
vi.stubGlobal('document', { visibilityState: 'visible', addEventListener: () => {}, removeEventListener: () => {} });

beforeEach(() => {
  mem.clear();
  setStorageOwner('');
});

function saved() {
  vi.useFakeTimers();
  const qc = new QueryClient();
  const stop = startCache(qc, 'v1');
  qc.setQueryData(['me'], { id: 1 });
  qc.setQueryData(['doctor-link'], { url: 'secret' });
  vi.advanceTimersByTime(1000);
  stop();
  vi.useRealTimers();
}

describe('данные экранов на устройстве', () => {
  it('восстанавливаются при запуске, ссылка врачу не хранится', () => {
    saved();
    const qc = new QueryClient();
    restoreCache(qc, 'v1');
    expect(qc.getQueryData(['me'])).toEqual({ id: 1 });
    expect([...mem.values()].join()).not.toContain('secret');
  });

  it('после обновления приложения не читаются', () => {
    saved();
    const qc = new QueryClient();
    restoreCache(qc, 'v2');
    expect(qc.getQueryData(['me'])).toBeUndefined();
    expect(mem.size).toBe(0);
  });

  it('у каждого аккаунта Telegram свои; старые достаются первому', () => {
    mem.set('mg.outbox', '[1]');
    setStorageOwner('10');
    expect(readLocal('mg.outbox')).toEqual([1]);
    writeLocal('mg.cache', { a: 1 });
    setStorageOwner('20');
    expect(readLocal('mg.outbox')).toBeNull();
    expect(readLocal('mg.cache')).toBeNull();
  });
});
