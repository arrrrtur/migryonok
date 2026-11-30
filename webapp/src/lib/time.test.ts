import { DateTime } from 'luxon';
import { describe, expect, it } from 'vitest';
import { formatDuration, formatOffset, tzLabel, utcPreview } from './time';

const at = (iso: string) => DateTime.fromISO(iso, { zone: 'utc' });

describe('utcPreview: живой расчёт напоминания', () => {
  it.each([
    ['15:00', 'Europe/Moscow', '2026-11-29T08:00:00Z', '12:00', 'UTC+3', 0],
    ['15:00', 'Europe/Berlin', '2026-01-15T08:00:00Z', '14:00', 'UTC+1', 0],
    ['15:00', 'Europe/Berlin', '2026-07-15T08:00:00Z', '13:00', 'UTC+2', 0],
    ['15:00', 'Asia/Bishkek', '2026-11-29T08:00:00Z', '09:00', 'UTC+6', 0],
    ['02:00', 'Europe/Moscow', '2026-11-29T08:00:00Z', '23:00', 'UTC+3', -1],
    ['20:00', 'America/New_York', '2026-11-29T08:00:00Z', '01:00', 'UTC−5', 1],
  ] as const)('%s %s', (local, tz, now, utc, offset, shift) => {
    expect(utcPreview(local, tz, at(now))).toEqual({ local, offset, utc, dayShift: shift });
  });
});

describe('форматирование', () => {
  it('смещение', () => {
    expect(formatOffset(180)).toBe('UTC+3');
    expect(formatOffset(-300)).toBe('UTC−5');
    expect(formatOffset(330)).toBe('UTC+5:30');
  });

  it('подпись зоны', () => {
    expect(tzLabel('Europe/Moscow', at('2026-11-29T08:00:00Z'))).toBe('Москва (UTC+3)');
    expect(tzLabel('Pacific/Auckland', at('2026-11-29T08:00:00Z'))).toBe('Auckland (UTC+13)');
  });

  it('длительность', () => {
    expect(formatDuration(150 * 60_000)).toBe('2 ч 30 мин');
    expect(formatDuration(45 * 60_000)).toBe('45 мин');
    expect(formatDuration(3 * 3600_000)).toBe('3 ч');
  });
});
