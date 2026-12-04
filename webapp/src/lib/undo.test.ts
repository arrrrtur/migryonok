import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mem = new Map<string, string>();
vi.stubGlobal('localStorage', {
  getItem: (k: string) => mem.get(k) ?? null,
  setItem: (k: string, v: string) => mem.set(k, v),
  removeItem: (k: string) => mem.delete(k),
});
const listeners = new Map<string, () => void>();
vi.stubGlobal('document', {
  visibilityState: 'visible',
  addEventListener: (e: string, f: () => void) => listeners.set(e, f),
  removeEventListener: (e: string) => listeners.delete(e),
});

const { commitNow, scheduleUndo, startUndo, undo, UNDO_MS } = await import('./undo');

beforeEach(() => {
  vi.useFakeTimers();
  mem.clear();
});
afterEach(async () => {
  await commitNow();
  vi.useRealTimers();
});

describe('отложенное действие', () => {
  it('выполняется через 5 секунд', async () => {
    const commit = vi.fn();
    scheduleUndo({ key: 'draft', text: 'x', commit });
    vi.advanceTimersByTime(UNDO_MS - 1);
    expect(commit).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(commit).toHaveBeenCalledOnce();
  });

  it('«Отменить» — не выполняется', () => {
    const commit = vi.fn();
    const back = vi.fn();
    scheduleUndo({ key: 'draft', text: 'x', commit, undo: back });
    undo();
    vi.advanceTimersByTime(UNDO_MS * 2);
    expect(commit).not.toHaveBeenCalled();
    expect(back).toHaveBeenCalledOnce();
  });

  it('новое действие сразу выполняет предыдущее', () => {
    const first = vi.fn();
    scheduleUndo({ key: 'attack:1', text: 'x', commit: first });
    scheduleUndo({ key: 'attack:2', text: 'x', commit: vi.fn() });
    expect(first).toHaveBeenCalledOnce();
  });

  it('удаление приступа запоминается до выполнения', async () => {
    scheduleUndo({ key: 'attack:7', text: 'x', commit: async () => {}, attackId: 7 });
    expect(JSON.parse(mem.get('mg.undo')!)).toEqual({ attack_id: 7 });
    await commitNow();
    expect(mem.has('mg.undo')).toBe(false);
  });

  it('удаление, которое не успело уйти, выполняется при запуске', async () => {
    mem.set('mg.undo', JSON.stringify({ attack_id: 9 }));
    const del = vi.fn(async () => {});
    const stop = startUndo(del);
    expect(del).toHaveBeenCalledWith(9);
    await vi.runAllTimersAsync();
    expect(mem.has('mg.undo')).toBe(false);
    stop();
  });

  it('сворачивание приложения выполняет действие сразу', () => {
    const commit = vi.fn();
    const stop = startUndo(vi.fn(async () => {}));
    scheduleUndo({ key: 'draft', text: 'x', commit });
    (document as { visibilityState: string }).visibilityState = 'hidden';
    listeners.get('visibilitychange')!();
    expect(commit).toHaveBeenCalledOnce();
    (document as { visibilityState: string }).visibilityState = 'visible';
    stop();
  });
});
