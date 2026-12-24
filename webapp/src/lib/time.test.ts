import { DateTime } from 'luxon';
import { describe, expect, it } from 'vitest';
import {
  dayMonth, formatDuration, formatOffset, fromLocalInput, inTz, toLocalInput, tzLabel,
} from './time';

const at = (iso: string) => DateTime.fromISO(iso, { zone: 'utc' });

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

describe('поле даты приёма', () => {
  it('переводит UTC в «часы» пользователя и обратно', () => {
    expect(toLocalInput('2026-12-15T08:00:00Z', 'Europe/Moscow')).toBe('2026-12-15T11:00');
    expect(fromLocalInput('2026-12-15T11:00', 'Europe/Moscow')).toBe('2026-12-15T08:00:00Z');
    expect(fromLocalInput('2027-03-30T09:00', 'Europe/Berlin')).toBe('2027-03-30T07:00:00Z');
  });

  it('пустое или неполное поле — null', () => {
    expect(fromLocalInput('', 'Europe/Moscow')).toBeNull();
    expect(fromLocalInput('2026-12-', 'Europe/Moscow')).toBeNull();
  });

  it('«15 декабря»', () => {
    expect(dayMonth(inTz('2026-12-15T08:00:00Z', 'Europe/Moscow').toISODate()!)).toBe('15 декабря');
  });
});
