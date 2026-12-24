import { describe, expect, it } from 'vitest';
import { DateTime } from 'luxon';
import { bucketFor, endFor, lastDate, spanDays } from './span';

const MSK = 'Europe/Moscow';
const at = (iso: string) => DateTime.fromISO(iso, { setZone: true });

// Те же примеры, что в backend/internal/diary/span_test.go.
describe('endFor', () => {
  const start = at('2026-11-28T09:00:00Z');
  const later = start.plus({ days: 30 });
  it.each([
    ['без чипа — идёт', null, later, null, false],
    ['идёт сейчас', 'ongoing', later, null, false],
    ['меньше часа', 'lt1h', later, '2026-11-28T10:00:00Z', false],
    ['1–4 часа', '1to4h', later, '2026-11-28T13:00:00Z', false],
    ['конец не позже сейчас', '1to4h', start.plus({ hours: 1 }), '2026-11-28T10:00:00Z', false],
    ['весь день — до полуночи', 'all_day', later, '2026-11-28T21:00:00Z', false],
    ['4–72 часа — неизвестно', '4to72h', later, null, true],
  ] as const)('%s', (_, bucket, now, end, unknown) => {
    const e = endFor(bucket, start, now, MSK);
    expect(e.unknown).toBe(unknown);
    expect(e.at?.toMillis() ?? null).toBe(end ? at(end).toMillis() : null);
  });
});

describe('bucketFor', () => {
  const start = at('2026-11-28T09:00:00Z');
  it.each([
    [0, null, 'lt1h'], [1, null, 'lt1h'], [3, 'ongoing', '1to4h'], [4, 'lt1h', '1to4h'], [5, null, '4to72h'],
    [15, 'all_day', 'all_day'], [30, 'all_day', '4to72h'],
  ] as const)('%i ч, выбран %s', (hours, chosen, want) => {
    expect(bucketFor(start, start.plus({ hours }), chosen)).toBe(want);
  });
});

describe('lastDate', () => {
  it.each([
    ['идёт', '2026-11-10T09:00:00+03:00', null, false, null],
    ['неизвестен', '2026-11-10T09:00:00+03:00', null, true, '2026-11-10'],
    ['трое суток', '2026-11-10T09:00:00+03:00', '2026-11-12T20:00:00+03:00', false, '2026-11-12'],
    ['после полуночи', '2026-11-10T23:00:00+03:00', '2026-11-11T01:00:00+03:00', false, '2026-11-11'],
    ['ровно в полночь', '2026-11-10T23:00:00+03:00', '2026-11-11T00:00:00+03:00', false, '2026-11-10'],
  ] as const)('%s', (_, start, end, unknown, want) => {
    expect(lastDate(at(start), { at: end ? at(end) : null, unknown }, MSK)).toBe(want);
  });
});

describe('spanDays', () => {
  it.each([
    ['2026-11-10', '2026-11-12', '2026-11-30', 3],
    ['2026-11-10', null, '2026-11-11', 2],
    ['2026-11-10', null, '2026-11-30', 4],
    ['2026-11-10', '2026-11-12', '2026-11-09', 1],
  ])('%s … %s, сегодня %s', (local_date, last_date, today, n) => {
    expect(spanDays({ local_date, last_date }, today)).toHaveLength(n);
  });
});
