import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../telegram/init', () => ({ isMock: false, rawInitData: () => '', deviceTimezone: () => 'UTC' }));

const mem = new Map<string, string>();
vi.stubGlobal('localStorage', {
  getItem: (k: string) => mem.get(k) ?? null,
  setItem: (k: string, v: string) => mem.set(k, v),
  removeItem: (k: string) => mem.delete(k),
});

const { ApiError } = await import('../api/client');
const { dropFromOutbox, enqueue, flushOutbox, isRetryable, outboxItems, clearOutbox } = await import('./outbox');
type Attack = import('../api/types').Attack;

const body = (id: string) => ({ intensity: 6, client_id: id, started_at: '2026-12-04T11:20:00Z' });

beforeEach(() => {
  clearOutbox();
  mem.clear();
});

describe('isRetryable', () => {
  it.each([
    ['нет сети', new TypeError('Failed to fetch'), true],
    ['503', new ApiError(503, 'x'), true],
    ['401 — устарела initData', new ApiError(401, 'x'), true],
    ['429', new ApiError(429, 'x'), true],
    ['422 — ошибка данных', new ApiError(422, 'x'), false],
    ['404', new ApiError(404, 'x'), false],
    ['другое', new Error('x'), false],
  ])('%s', (_, e, want) => expect(isRetryable(e)).toBe(want));
});

describe('очередь', () => {
  it('сохраняется в localStorage и не дублирует client_id', () => {
    enqueue(body('a'));
    enqueue(body('a'));
    enqueue(body('b'));
    expect(outboxItems().map((i) => i.client_id)).toEqual(['a', 'b']);
    expect(JSON.parse(mem.get('mg.outbox')!)).toHaveLength(2);
  });

  it('отправляет всё и очищает', async () => {
    enqueue(body('a'));
    enqueue(body('b'));
    const send = vi.fn(async () => ({}) as Attack);
    const onSent = vi.fn();
    expect(await flushOutbox(send, onSent)).toBe(2);
    expect(send).toHaveBeenCalledTimes(2);
    expect(onSent).toHaveBeenCalledOnce();
    expect(outboxItems()).toEqual([]);
    expect(mem.has('mg.outbox')).toBe(false);
  });

  it('останавливается без сети и сохраняет остаток', async () => {
    enqueue(body('a'));
    enqueue(body('b'));
    const send = vi.fn().mockResolvedValueOnce({}).mockRejectedValueOnce(new TypeError('Failed to fetch'));
    expect(await flushOutbox(send)).toBe(1);
    expect(outboxItems().map((i) => i.client_id)).toEqual(['b']);
  });

  it('запись, которую сервер отклонил, остаётся и не держит остальные', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    enqueue(body('bad'));
    enqueue(body('ok'));
    const send = vi.fn().mockRejectedValueOnce(new ApiError(422, 'bad')).mockResolvedValueOnce({});
    expect(await flushOutbox(send)).toBe(1);
    expect(outboxItems()).toMatchObject([{ client_id: 'bad', rejected: true }]);
    // Сама повторно не уходит, исправленная — снова в очереди.
    expect(await flushOutbox(send)).toBe(0);
    expect(send).toHaveBeenCalledTimes(2);
    enqueue(body('bad'));
    expect(outboxItems()[0].rejected).toBeUndefined();
    dropFromOutbox('bad');
    expect(outboxItems()).toEqual([]);
  });

  it('параллельные вызовы не отправляют дважды', async () => {
    enqueue(body('a'));
    const send = vi.fn(async () => ({}) as Attack);
    await Promise.all([flushOutbox(send), flushOutbox(send)]);
    expect(send).toHaveBeenCalledOnce();
  });
});
