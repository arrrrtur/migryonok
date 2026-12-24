import { describe, expect, it } from 'vitest';
import { DateTime } from 'luxon';
import type { Attack, Medication } from '../api/types';
import { earlierAttacks, MOCK_TZ, mockMedications, mockTriggers, novemberAttacks } from '../mock/data';
import {
  averagePerMonth, computeCalendar, computeStats, computeToday, cycleShare, periodWindow, pillWarning, type DiaryInput,
} from './diary';

function toAttack(s: (typeof novemberAttacks)[number], i: number): Attack {
  const start = DateTime.fromISO(`${s.date}T${s.start}`, { zone: MOCK_TZ });
  const med = mockMedications.find((m) => m.id === s.med?.id);
  return {
    id: i, started_at: start.toUTC().toISO()!, ended_at: start.plus({ minutes: s.minutes }).toUTC().toISO()!,
    end_unknown: false, last_date: s.date,
    local_date: s.date, tz: MOCK_TZ, duration_bucket: s.bucket, intensity: s.intensity, readings: [], seen_at: start.toUTC().toISO()!,
    zones: [], side_pattern: null, radiates: [], character: s.character, symptoms: [], trigger_ids: s.triggers,
    impact: null, aura_types: [], aura_duration: null, aura_timing: null,
    note: '', quiet_mode_used: false,
    intakes: med ? [{
      id: i, attack_id: i, medication_id: med.id, medication_name: med.name, dose: med.dose, qty: 1,
      taken_at: DateTime.fromISO(`${s.date}T${s.med!.at}`, { zone: MOCK_TZ }).toUTC().toISO()!, relief: s.med!.relief,
    }] : [],
  };
}

const input = (today = '2026-11-29', meds: Medication[] = mockMedications): DiaryInput => ({
  attacks: [...earlierAttacks(), ...novemberAttacks].map(toAttack),
  medications: meds,
  triggers: mockTriggers,
  today,
});

describe('сводки по данным макета (ноябрь 2026)', () => {
  it('календарь: 10 дней с болью, средняя 5,3, 7 дней с таблетками', () => {
    const c = computeCalendar(input(), '2026-11');
    expect(c.summary.pain_days).toBe(10);
    expect(c.summary.avg_intensity).toBe(5.3);
    expect(c.summary.med_days).toBe(7);
    expect(c.summary.warning).toEqual({ kind: 'triptan', days: 7, limit: 10 });
    expect(c.days.find((d) => d.date === '2026-11-16')).toMatchObject({ max_intensity: 8, had_med: true });
    expect(c.days.find((d) => d.date === '2026-11-01')).toMatchObject({ max_intensity: null, had_med: false });
  });

  it('календарь: had_pain у дней с приступом, «без боли» — только без приступа', () => {
    const d = { ...input(), painFreeDays: new Set(['2026-11-02', '2026-11-16']) };
    const c = computeCalendar(d, '2026-11');
    expect(c.days.find((x) => x.date === '2026-11-16')).toMatchObject({ had_pain: true, pain_free: false });
    expect(c.days.find((x) => x.date === '2026-11-02')).toMatchObject({ had_pain: false, pain_free: true });
    expect(c.days.find((x) => x.date === '2026-11-01')).toMatchObject({ had_pain: false, pain_free: false });
  });

  it('главная: серия, лучшая серия месяца, неделя, дни с таблетками', () => {
    const free = ['05', '06', '07', '08', '10', '29'].map((x) => `2026-11-${x}`);
    const t = computeToday({ ...input(), painFreeDays: new Set(free) });
    expect(t.streak).toBe(1);
    expect(t.best_streak_month).toBe(4);
    expect(t.week.map((d) => d.max_intensity)).toEqual([null, 6, null, null, 7, 4, null]);
    expect(t.pill_days).toEqual({ count: 7, limit: 10, warning: { kind: 'triptan', days: 7, limit: 10 } });
    expect(t.last_attack?.local_date).toBe('2026-11-28');
  });

  it('динамика: топ триггеров и эффективность за месяц', () => {
    const s = computeStats(input(), '1m');
    expect(s.top_triggers[0]).toEqual({ title: 'Недосып', count: 4 });
    expect(s.effectiveness.find((e) => e.medication === 'Суматриптан 50 мг')).toEqual({
      medication: 'Суматриптан 50 мг', helped: 3, partial: 0, total: 3,
    });
    expect(s.bar_unit).toBe('week');
    expect(computeStats(input(), '1y').bar_unit).toBe('month');
  });
});

describe('честные числа', () => {
  const attack = (local_date: string, last_date: string | null) =>
    ({ ...toAttack({ ...novemberAttacks[0], date: local_date, med: undefined }, 1), last_date });

  it('серия: день без данных её прерывает, пустой дневник — 0', () => {
    const d = { ...input('2026-11-30'), attacks: [] };
    expect(computeToday(d).streak).toBe(0);
    expect(computeToday({ ...d, painFreeDays: new Set(['2026-11-26', '2026-11-28', '2026-11-29']) }).streak).toBe(2);
  });

  it('приступ на три дня: три дня боли в двух месяцах, триггеры считаются один раз', () => {
    const d = { ...input('2026-12-05'), attacks: [attack('2026-11-30', '2026-12-02')] };
    expect(computeCalendar(d, '2026-11').summary.pain_days).toBe(1);
    const dec = computeCalendar(d, '2026-12');
    expect(dec.summary.pain_days).toBe(2);
    expect(dec.days[1].attacks).toHaveLength(1);
    expect(computeStats(d, '1m').top_triggers.every((x) => x.count === 1)).toBe(true);
  });

  // Те же примеры, что в backend/internal/diary/stats_test.go.
  it.each([
    ['две недели, год', '2026-11-17', '1y', 6, { pain_days_per_month: 6, covered_days: 14, averaged: false }],
    ['46 дней, три месяца', '2026-10-16', '3m', 9, { pain_days_per_month: 6, covered_days: 46, averaged: true }],
    ['весь период', '2026-01-01', '1m', 3, { pain_days_per_month: 3, covered_days: 31, averaged: true }],
  ] as const)('среднее: %s', (_, first, period, days, want) => {
    const months = { '1m': 1, '3m': 3, '1y': 12 }[period];
    expect(averagePerMonth(days, periodWindow('2026-11-30', period), first, months)).toEqual(want);
  });
});

describe('предупреждение о частоте обезболивающих', () => {
  it.each([
    [6, true, null],
    [7, true, { kind: 'triptan', days: 7, limit: 10 }],
    [7, false, null],
    [8, false, { kind: 'analgesic', days: 8, limit: 15 }],
    [10, false, { kind: 'analgesic', days: 10, limit: 15 }],
  ] as const)('%i дней, триптан=%s', (days, triptan, want) => {
    expect(pillWarning(days, triptan)).toEqual(want);
  });
});

// Те же примеры, что в backend/internal/diary/cycle_test.go.
describe('приступы около начала месячных (−2…+3)', () => {
  const cases: [string, string[], string[], { in_window: number; attacks: number; starts: number }][] = [
    ['ноябрь из макета', ['2026-11-03', '2026-11-09', '2026-11-10', '2026-11-17', '2026-11-22', '2026-11-26'],
      ['2026-11-08'], { in_window: 2, attacks: 6, starts: 1 }],
    ['границы окна', ['2026-11-08', '2026-11-13', '2026-11-14'], ['2026-11-10'], { in_window: 2, attacks: 3, starts: 1 }],
    ['отметка до начала периода', ['2026-11-02'], ['2026-10-30'], { in_window: 1, attacks: 1, starts: 1 }],
    ['отметка после конца периода', ['2026-11-29'], ['2026-12-01'], { in_window: 1, attacks: 1, starts: 1 }],
    ['далёкие отметки не считаются', ['2026-11-15'], ['2026-10-28', '2026-12-03'], { in_window: 0, attacks: 1, starts: 0 }],
    ['два окна — приступ один раз', ['2026-11-12', '2026-11-12'], ['2026-11-10', '2026-11-13'],
      { in_window: 2, attacks: 2, starts: 2 }],
    ['приступы вне периода', ['2026-10-31', '2026-11-01'], ['2026-11-01'], { in_window: 1, attacks: 1, starts: 1 }],
    ['нет отметок', ['2026-11-05'], [], { in_window: 0, attacks: 1, starts: 0 }],
  ];
  it.each(cases)('%s', (_, attacks, starts, want) => {
    expect(cycleShare(attacks, starts, '2026-11-01', '2026-11-30')).toEqual(want);
  });

  it('без включённого отслеживания ни точек, ни карточки', () => {
    const d = { ...input(), cycleStarts: new Set(['2026-11-15']) };
    expect(computeStats(d, '1m').cycle).toBeUndefined();
    expect(computeCalendar(d, '2026-11').days.some((x) => x.cycle_start)).toBe(false);
  });

  it('включено: точка в календаре и доля в динамике', () => {
    const d = { ...input(), trackCycle: true, cycleStarts: new Set(['2026-11-15']) };
    expect(computeCalendar(d, '2026-11').days.filter((x) => x.cycle_start).map((x) => x.date)).toEqual(['2026-11-15']);
    // Ноябрь макета: 16-е и 17-е попадают в окно 13–18 ноября.
    expect(computeStats(d, '1m').cycle).toMatchObject({ in_window: 2, starts: 1 });
  });
});
