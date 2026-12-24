import { describe, expect, it, vi } from 'vitest';
import { DateTime } from 'luxon';

vi.mock('../telegram/cloud', () => ({ cloudGet: async () => null, cloudSet: () => false, cloudDelete: () => {} }));

const { draftSummary, parseDraft } = await import('./draft');
const { newClientId } = await import('./id');
const { setFixedNow } = await import('./time');

const form = {
  intensity: 6, zones: [], side: null, radiates: [], character: [], triggers: [], symptoms: [], impact: null,
  auraTypes: [], auraDuration: null, auraTiming: null, bucket: 'ongoing' as const, start: '2026-12-04T14:20',
  stillHurts: true, meds: { 1: { qty: 1, time: '14:25' } }, note: '',
};
const draft = (saved_at: string) => ({ saved_at, client_id: '8a3f2c1e-5b7d-4e9a-a1c2-3d4e5f6a7b8c', form });
const at = DateTime.fromISO('2026-12-04T12:00:00Z');

describe('parseDraft', () => {
  it.each([
    ['свежий', draft('2026-12-04T11:25:00Z'), true],
    ['строкой JSON', JSON.stringify(draft('2026-12-04T11:25:00Z')), true],
    ['71 час', draft('2026-12-01T13:00:00Z'), true],
    ['старше 72 часов', draft('2026-12-01T11:00:00Z'), false],
    ['битый JSON', '{"saved_at":', false],
    ['без формы', { saved_at: '2026-12-04T11:25:00Z', client_id: 'x' }, false],
    ['без силы', { ...draft('2026-12-04T11:25:00Z'), form: { start: '2026-12-04T14:20' } }, false],
    ['пусто', null, false],
  ])('%s', (_, raw, ok) => {
    expect(parseDraft(raw, at) != null).toBe(ok);
  });
});

describe('draftSummary', () => {
  const meds = [{ id: 1, name: 'Суматриптан' }] as Parameters<typeof draftSummary>[2];

  it.each([
    ['2026-12-04T11:30:00Z', 'Сегодня 14:20, сила 6, суматриптан'],
    ['2026-12-05T09:00:00Z', 'Вчера 14:20, сила 6, суматриптан'],
    ['2026-12-06T09:00:00Z', '4 дек. 14:20, сила 6, суматриптан'],
  ])('сейчас %s', (nowIso, want) => {
    setFixedNow(nowIso);
    expect(draftSummary(draft('2026-12-04T11:25:00Z'), 'Europe/Moscow', meds)).toBe(want);
    setFixedNow(null);
  });

  it('лекарство, которого уже нет в аптечке, пропускается', () => {
    setFixedNow('2026-12-04T11:30:00Z');
    expect(draftSummary(draft('2026-12-04T11:25:00Z'), 'Europe/Moscow', [])).toBe('Сегодня 14:20, сила 6');
    setFixedNow(null);
  });
});

describe('newClientId', () => {
  it('UUID v4', () => {
    expect(newClientId()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  });
});
