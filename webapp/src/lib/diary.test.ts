import { describe, expect, it } from 'vitest';
import { DateTime } from 'luxon';
import type { Attack, Medication } from '../api/types';
import { earlierAttacks, MOCK_TZ, mockMedications, mockTriggers, novemberAttacks } from '../mock/data';
import { computeCalendar, computeStats, computeToday, pillWarning, type DiaryInput } from './diary';

function toAttack(s: (typeof novemberAttacks)[number], i: number): Attack {
  const start = DateTime.fromISO(`${s.date}T${s.start}`, { zone: MOCK_TZ });
  const med = mockMedications.find((m) => m.id === s.med?.id);
  return {
    id: i, started_at: start.toUTC().toISO()!, ended_at: start.plus({ minutes: s.minutes }).toUTC().toISO()!,
    local_date: s.date, tz: MOCK_TZ, duration_bucket: s.bucket, intensity: s.intensity, intensity_log: [],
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

  it('главная: серия, лучшая серия месяца, неделя, дни с таблетками', () => {
    const t = computeToday(input());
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
      medication: 'Суматриптан 50 мг', helped: 3, total: 3,
    });
    expect(s.bar_unit).toBe('week');
    expect(computeStats(input(), '1y').bar_unit).toBe('month');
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
