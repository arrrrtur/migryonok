import { describe, expect, it } from 'vitest';
import { DateTime } from 'luxon';
import type { Attack, Medication } from '../api/types';
import { earlierAttacks, MOCK_TZ, mockMedications, mockTriggers, novemberAttacks } from '../mock/data';
import {
  computeCalendar, computeInsights, computeReport, computeToday, cycleShare, filled, pillWarning, type DiaryInput,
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

  it('выводы: месяцы, время начала, триггеры и эффективность за 3 месяца', () => {
    const s = computeInsights(input());
    expect(s.months.map((m) => m.month)).toEqual(['2026-09', '2026-10', '2026-11']);
    expect(s.months[2]).toMatchObject({ pain_days: 10, med_days: 7, attacks: 10, avg_intensity: 5.3, full: false });
    expect(Object.values(s.day_parts).reduce((x, y) => x + y)).toBe(s.attacks);
    expect(s.top_triggers[0].count).toBeGreaterThanOrEqual(s.top_triggers[1].count);
    expect(s.effectiveness[0].total).toBeGreaterThanOrEqual(3);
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
    expect(computeInsights(d).top_triggers.every((x) => x.count === 1)).toBe(true);
  });

  // Те же примеры, что в backend/internal/diary/insights_test.go.
  it.each([
    ['2026-12-24', '2026-12-01', '2026-12-24', '2026-11-01', '2026-11-24'],
    ['2027-03-31', '2027-03-01', '2027-03-31', '2027-02-01', '2027-02-28'],
    ['2026-12-06', '2026-11-01', '2026-11-30', '2026-10-01', '2026-10-31'],
    ['2027-01-10', '2027-01-01', '2027-01-10', '2026-12-01', '2026-12-10'],
  ])('сравнение %s', (today, curFrom, curTo, prevFrom, prevTo) => {
    const c = computeInsights({ ...input(today), attacks: [], since: '2026-10-01' }).comparison!;
    expect([c.cur.from, c.cur.to, c.prev.from, c.prev.to]).toEqual([curFrom, curTo, prevFrom, prevTo]);
    expect(c.reliable).toBe(false);
  });

  it('заполненные дни: сегодня без записи не пропуск', () => {
    const free = new Set(Array.from({ length: 20 }, (_, i) => `2026-12-${String(i + 1).padStart(2, '0')}`));
    const d = { ...input('2026-12-24'), attacks: [attack('2026-12-22', '2026-12-22')], painFreeDays: free, since: '2026-01-01' };
    expect(filled(d, '2026-12-01', '2026-12-31')).toEqual({ days: 23, filled_days: 21 });
    expect(filled({ ...d, today: '2026-12-22' }, '2026-12-01', '2026-12-31')).toEqual({ days: 22, filled_days: 21 });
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
    expect(computeInsights(d).cycle).toBeUndefined();
    expect(computeCalendar(d, '2026-11').days.some((x) => x.cycle_start)).toBe(false);
  });

  it('включено: точка в календаре и доля в выводах', () => {
    const d = { ...input(), trackCycle: true, cycleStarts: new Set(['2026-11-15']) };
    expect(computeCalendar(d, '2026-11').days.filter((x) => x.cycle_start).map((x) => x.date)).toEqual(['2026-11-15']);
    // Ноябрь макета: 16-е и 17-е попадают в окно 13–18 ноября.
    expect(computeInsights(d).cycle).toMatchObject({ in_window: 2, starts: 1 });
  });
});

describe('отчёт врачу', () => {
  // Те же примеры, что в backend/internal/diary/report_test.go.
  const at = (day: string, over: Partial<Attack> = {}): Attack => ({
    ...toAttack(novemberAttacks[0], 1), id: Number(day.slice(5).replace('-', '')), local_date: day, last_date: day,
    started_at: `${day}T09:00:00.000Z`, ended_at: `${day}T10:00:00.000Z`, intakes: [], trigger_ids: [], ...over,
  });
  const took = (day: string, relief: 'full' | null) => ({
    id: 1, attack_id: 1, medication_id: 1, medication_name: 'Суматриптан', dose: '', qty: 1, taken_at: `${day}T09:10:00.000Z`, relief,
  });
  const d: DiaryInput = {
    attacks: [
      at('2026-10-20', { intensity: 8, last_date: '2026-10-21', intakes: [took('2026-10-20', 'full'), took('2026-10-20', null)] }),
      at('2026-11-05', { intensity: 4 }),
    ],
    medications: mockMedications, triggers: mockTriggers, today: '2026-11-29', since: '2026-10-15', painFreeDays: new Set(['2026-11-06']),
  };

  it('итоги с начала дневника, месяцы и лекарства', () => {
    const r = computeReport(d, '3m');
    expect(r).toMatchObject({
      from: '2026-10-15', to: '2026-11-29', days: 45, filled_days: 4, pain_days: 3, med_days: 1, attacks_count: 2,
      pain_days_per_month: 2, avg_intensity: 6.7,
      months: [{ month: '2026-10', pain_days: 2, med_days: 1 }, { month: '2026-11', pain_days: 1, med_days: 0 }],
      medicines: [{ medication: 'Суматриптан', days: 1, intakes: 2, helped: 1, partial: 0, answered: 1 }],
    });
    expect(r.calendar).toHaveLength(46);
    expect(r.calendar[22]).toEqual({ date: '2026-11-06', state: 'free', intensity: null });
    expect(r.recent_attacks[0].local_date).toBe('2026-11-05');
  });

  it('две недели дневника: среднего на месяц нет', () => {
    const r = computeReport({ ...d, attacks: [], since: '2026-11-16' }, '1y');
    expect(r.pain_days_per_month).toBeNull();
    expect(r.calendar).toHaveLength(14);
  });
});

describe('порог шкалы обезболивающих', () => {
  const kit = (kinds: Medication['kind'][]) => kinds.map((kind, i) => ({ ...mockMedications[0], id: i + 1, kind }));
  const loose = (id: number) => [{
    tz: MOCK_TZ,
    intake: { id: 1, attack_id: null, medication_id: id, medication_name: '', dose: '', qty: 1, taken_at: '2026-11-10T09:00:00Z', relief: null },
  }];
  it.each([
    ['приёмов нет, триптан в аптечке', [], 10],
    ['принят только ибупрофен', loose(1), 15],
    ['принят триптан', loose(2), 10],
  ])('%s', (_, l, want) => {
    const d = { ...input('2026-11-29', kit(['nsaid', 'triptan'])), attacks: [], loose: l };
    expect(computeToday(d).pill_days.limit).toBe(want);
  });
});
