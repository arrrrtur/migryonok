import { DateTime } from 'luxon';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import type { Reading } from '../api/types';
import { currentPain, endPresets, forgottenEnds, isStale, withPeak, withReading } from './readings';
import { setFixedNow } from './time';

const TZ = 'Europe/Moscow';
const at = (hhmm: string, day = '29') => DateTime.fromISO(`2026-11-${day}T${hhmm}`, { zone: TZ }).toUTC().toISO()!;
const line = (...p: [string, number][]): Reading[] => p.map(([t, intensity]) => ({ at: at(t), intensity }));
const values = (l: Reading[]) => l.map((r) => r.intensity);

beforeAll(() => setFixedNow('2026-11-29T18:40:00+03:00'));
afterAll(() => setFixedNow(null));

describe('замеры', () => {
  it('новый замер встаёт по времени, в течение 5 минут — заменяет прошлый', () => {
    const l = line(['14:00', 4], ['16:00', 7]);
    expect(values(withReading(l, DateTime.fromISO(at('17:00')), 2))).toEqual([4, 7, 2]);
    expect(values(withReading(l, DateTime.fromISO(at('16:02')), 6))).toEqual([4, 6]);
    expect(values(withReading(l, DateTime.fromISO(at('15:00')), 5))).toEqual([4, 5, 7]);
  });
  it('сила из формы меняет максимум', () => {
    expect(values(withPeak(line(['14:00', 4], ['16:00', 7], ['17:00', 2]), 7, 5))).toEqual([4, 5, 2]);
    expect(values(withPeak(line(['14:00', 4], ['16:00', 7]), 7, 3))).toEqual([3, 3]);
  });
  it('сейчас болит как в последнем замере, а не как в максимуме', () => {
    expect(currentPain({ intensity: 7, readings: line(['14:00', 7], ['17:00', 2]) })).toBe(2);
    expect(currentPain({ intensity: 6, readings: [] })).toBe(6);
  });
});

describe('когда прошло', () => {
  const ends = (readings: Reading[]) => endPresets({ started_at: at('14:00'), readings }).map((p) => p.minutes);

  it('варианты раньше последнего замера не показываются', () => {
    expect(ends(line(['14:00', 4]))).toEqual([30, 60, 180]);
    expect(ends(line(['14:00', 4], ['16:00', 7]))).toEqual([30, 60]);
    expect(ends(line(['14:00', 4], ['18:30', 7]))).toEqual([]);
  });

  it('приступ забыт, если сутки ничего не отмечали', () => {
    expect(isStale({ seen_at: at('12:00', '28') })).toBe(true);
    expect(isStale({ seen_at: at('19:00', '28') })).toBe(false);
  });

  it('примерный конец считается от последней отметки', () => {
    const ask = (day: string, hhmm: string) => {
      const e = forgottenEnds({ started_at: at('09:00', day), seen_at: at(hhmm, day), readings: [], intakes: [] }, TZ);
      return [e.sameDay, e.nextDay].map((x) => x?.toFormat('dd HH:mm'));
    };
    expect(ask('25', '10:00')).toEqual(['25 14:00', '26 12:00']);
    expect(ask('25', '22:00')).toEqual(['25 23:59', '26 12:00']);
    expect(ask('29', '10:00')).toEqual(['29 14:00', undefined]);
  });
});
