import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../telegram/init', () => ({ isMock: false, rawInitData: () => '', deviceTimezone: () => 'UTC' }));

const mem = new Map<string, string>();
let full = false;
vi.stubGlobal('localStorage', {
  getItem: (k: string) => mem.get(k) ?? null,
  setItem: (k: string, v: string) => {
    if (full) throw new Error('QuotaExceededError');
    mem.set(k, v);
  },
  removeItem: (k: string) => mem.delete(k),
});

const { ApiError } = await import('../api/client');
const {
  clearOutbox, dropOp, enqueue, flushOutbox, isRetryable, loadOutbox, mustQueue, outbox, serverId, settleOp, StorageError,
  tempId, waitingOps,
} = await import('./outbox');
type Op = import('./pending').Op;

const at = '2026-12-04T11:20:00Z';
const create = (key: string, id = tempId()): Op => ({ kind: 'create', key, id, at, body: { intensity: 6, client_id: key }, intakes: [] });
const reading = (key: string, attack: number): Op => ({ kind: 'reading', key, at, attack, intensity: 7 });
const ok = async () => true;
const keysOf = () => outbox().ops.map((o) => o.key);
const offline = () => Promise.reject(new TypeError('Failed to fetch'));

beforeEach(() => {
  full = false;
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
  it('переживает перезапуск и не дублирует действие', () => {
    enqueue(create('a'));
    enqueue(create('a'));
    enqueue(create('b'));
    expect(keysOf()).toEqual(['a', 'b']);
    loadOutbox();
    expect(keysOf()).toEqual(['a', 'b']);
  });

  it('читает очередь прошлой версии', () => {
    mem.set('mg.outbox', JSON.stringify([
      { client_id: 'old', queued_at: at, body: { intensity: 5, client_id: 'old', intakes: [{ medication_id: 1 }] } },
      { client_id: 'bad', queued_at: at, body: { intensity: 5 }, rejected: true },
    ]));
    loadOutbox();
    expect(outbox().ops).toMatchObject([
      { kind: 'create', key: 'old', at, body: { intensity: 5 } }, { kind: 'create', key: 'bad', rejected: true },
    ]);
    expect(waitingOps()).toHaveLength(1);
  });

  it('хранилище переполнено — ошибка, а не молчаливая потеря', () => {
    enqueue(create('a'));
    full = true;
    expect(() => enqueue(create('b'))).toThrow(StorageError);
    expect(keysOf()).toEqual(['a']);
  });

  it('отправляет по порядку и подставляет настоящий id приступа', async () => {
    const id = tempId();
    enqueue(create('a', id));
    enqueue(reading('r', id));
    const seen: [string, number?][] = [];
    const sent = await flushOutbox(async (op, real) => {
      seen.push([op.key, op.kind === 'reading' ? real(op.attack) : undefined]);
      return op.kind === 'create' ? [[op.id, 42]] : [];
    }, ok);
    expect(sent).toBe(2);
    expect(seen).toEqual([['a', undefined], ['r', 42]]);
    expect(keysOf()).toEqual([]);
    expect(serverId(id)).toBe(42);
  });

  it('останавливается без сети и сохраняет остаток', async () => {
    enqueue(create('a'));
    enqueue(create('b'));
    const send = vi.fn().mockResolvedValueOnce([]).mockImplementation(offline);
    expect(await flushOutbox(send, ok)).toBe(1);
    expect(keysOf()).toEqual(['b']);
  });

  it('отправленное остаётся на экране, пока данные не обновились', async () => {
    enqueue(create('a'));
    const send = vi.fn(async () => [] as [number, number][]);
    await flushOutbox(send, async () => false);
    expect(outbox().ops).toMatchObject([{ key: 'a', sent: true }]);
    expect(waitingOps()).toEqual([]);
    await flushOutbox(send, ok);
    expect(send).toHaveBeenCalledOnce();
    expect(keysOf()).toEqual([]);
  });

  it('отклонённая запись остаётся, её замеры ждут, остальные уходят', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const id = tempId();
    enqueue(create('bad', id));
    enqueue(reading('r', id));
    enqueue(create('ok'));
    const send = vi.fn(async (op: Op) => {
      if (op.key === 'bad') throw new ApiError(422, 'bad');
      return [] as [number, number][];
    });
    expect(await flushOutbox(send, ok)).toBe(1);
    expect(outbox().ops).toMatchObject([{ key: 'bad', rejected: true }, { key: 'r' }]);
    // Сама повторно не уходит; исправленная отпускает свои замеры.
    expect(await flushOutbox(send, ok)).toBe(0);
    settleOp('bad', [[id, 7]]);
    expect(await flushOutbox(send, ok)).toBe(1);
    expect(keysOf()).toEqual([]);
  });

  it('удалённая запись забирает с собой свои замеры и приёмы', () => {
    const id = tempId();
    const pill = tempId();
    enqueue(create('bad', id));
    enqueue({ kind: 'intake', key: 'i', at, id: pill, attack: id, body: { medication_id: 1 } });
    enqueue({ kind: 'intake-patch', key: 'p', at, intake: pill, body: { relief: 'full' } });
    enqueue(reading('other', 5));
    dropOp('bad');
    expect(keysOf()).toEqual(['other']);
  });

  it('новое действие не обгоняет ждущие', () => {
    expect(mustQueue(reading('r', 5))).toBe(false);
    expect(mustQueue(reading('r', tempId()))).toBe(true);
    enqueue(create('a'));
    expect(mustQueue(reading('r', 5))).toBe(true);
  });

  it('параллельные вызовы не отправляют дважды', async () => {
    enqueue(create('a'));
    const send = vi.fn(async () => [] as [number, number][]);
    await Promise.all([flushOutbox(send, ok), flushOutbox(send, ok)]);
    expect(send).toHaveBeenCalledOnce();
  });
});
