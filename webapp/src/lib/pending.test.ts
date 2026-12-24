import { describe, expect, it } from 'vitest';
import type { Attack, CalendarMonth, Medication, Today } from '../api/types';
import { buildAttack } from './localAttack';
import { applyToAttacks, applyToCalendar, applyToToday, type Op } from './pending';
import { DateTime } from 'luxon';

const tz = 'Europe/Moscow';
const today = '2026-12-04';
const meds = [{ id: 1, name: 'Суматриптан', dose: '50 мг', kind: 'triptan' }] as Medication[];
const ctx = { tz, meds, ids: {} };
const at = (time: string) => `2026-12-04T${time}:00.000Z`;

const attack = (id: number, started_at: string, p: Partial<Attack> = {}): Attack => ({
  ...buildAttack({ intensity: 4, started_at }, { id, tz, at: DateTime.fromISO(started_at), intakes: [] }), ...p,
});
const create = (id: number, time: string, body = {}): Op => ({
  kind: 'create', key: `c${id}`, id, at: at(time), body: { intensity: 6, started_at: at(time), ...body }, intakes: [-11],
});

const base: Today = {
  streak: 3, best_streak_month: 3, pill_days: { count: 0, limit: 10 }, pressure: null,
  week: [{ date: '2026-12-03', max_intensity: null, had_pain: false }, { date: today, max_intensity: null, had_pain: false }],
  last_attack: attack(1, '2026-11-20T10:00:00.000Z', { ended_at: '2026-11-20T12:00:00.000Z', last_date: '2026-11-20' }),
  active_attack: null, unfinished_attack: null,
};

describe('главная с неотправленными действиями', () => {
  it('без действий — те же данные', () => expect(applyToToday(base, [], ctx, today)).toBe(base));

  it('«Болит сейчас», замер, таблетка и «помогло» видны сразу', () => {
    const ops: Op[] = [
      create(-1, '10:00'),
      { kind: 'reading', key: 'r', at: at('11:00'), attack: -1, intensity: 8 },
      { kind: 'intake', key: 'i', at: at('11:05'), id: -2, attack: -1, body: { medication_id: 1, taken_at: at('11:05') } },
      { kind: 'intake-patch', key: 'p', at: at('13:10'), intake: -2, body: { relief: 'partial' } },
    ];
    const d = applyToToday(base, ops, ctx, today);
    expect(d.active_attack).toMatchObject({
      id: -1, intensity: 8, readings: [{ intensity: 6 }, { intensity: 8 }],
      intakes: [{ medication_name: 'Суматриптан', relief: 'partial' }],
    });
    expect(d.streak).toBe(0);
    expect(d.week[1]).toMatchObject({ had_pain: true, max_intensity: 8 });
  });

  it('«Прошло» закрывает приступ временем нажатия', () => {
    const d = applyToToday(base, [create(-1, '10:00'), { kind: 'patch', key: 'e', at: at('12:30'), attack: -1, body: { end: true } }], ctx, today);
    expect(d.active_attack).toBeNull();
    expect(d.last_attack).toMatchObject({ id: -1, ended_at: at('12:30') });
  });

  it('отправленное, но ещё лежащее в очереди действие не удваивается', () => {
    const server = attack(42, at('10:00'), {
      intakes: [{ id: 5, attack_id: 42, medication_id: 1, medication_name: 'Суматриптан', dose: '', qty: 1, taken_at: at('11:05'), relief: null }],
    });
    const ops: Op[] = [
      { ...create(-1, '10:00'), sent: true },
      { kind: 'intake', key: 'i', at: at('11:05'), id: -2, attack: -1, body: { medication_id: 1 }, sent: true },
    ];
    const d = applyToToday({ ...base, active_attack: server, last_attack: server }, ops, { ...ctx, ids: { '-1': 42, '-2': 5 } }, today);
    expect(d.active_attack?.id).toBe(42);
    expect(d.active_attack?.intakes).toHaveLength(1);
  });

  it('«Не болело» без сети сразу видно в неделе', () => {
    const week = [{ date: today, max_intensity: null, had_pain: false, pain_free: false }];
    const mark = (on: boolean) => applyToToday({ ...base, week }, [{ kind: 'free', key: 'f', at: at('10:00'), date: today, on }], ctx, today);
    expect(mark(true).week[0].pain_free).toBe(true);
    expect(mark(false).week[0].pain_free).toBe(false);
  });

  it('отклонённое действие на экран не попадает', () => {
    expect(applyToToday(base, [{ ...create(-1, '10:00'), rejected: true }], ctx, today).active_attack).toBeNull();
  });

  it('новый приступ забирает «идёт» у прежнего', () => {
    const m = applyToAttacks([attack(1, at('08:00'))], [create(-1, '10:00')], ctx);
    expect(m.get(1)).toMatchObject({ end_unknown: true });
    expect(m.get(-1)).toMatchObject({ end_unknown: false, ended_at: null });
  });

  it('«Не помню» убирает вопрос о конце', () => {
    const a = attack(3, '2026-12-01T10:00:00.000Z', { end_unknown: true });
    const d = applyToToday({ ...base, last_attack: a, unfinished_attack: a },
      [{ kind: 'patch', key: 'x', at: at('10:00'), attack: 3, body: { end_dismissed: true } }], ctx, today);
    expect(d.unfinished_attack).toBeNull();
  });
});

describe('календарь с неотправленными действиями', () => {
  const cal = {
    month: '2026-12', summary: { pain_days: 0, avg_intensity: null, med_days: 0, warning: null },
    days: ['2026-12-03', today].map((date) => ({ date, max_intensity: null, had_med: false, pain_free: false, cycle_start: false, attacks: [] })),
  } as CalendarMonth;

  it('показывает новый приступ и отметку «Не болело»', () => {
    const c = applyToCalendar(cal, [create(-1, '10:00'), { kind: 'free', key: 'f', at: at('10:00'), date: '2026-12-03', on: true }], ctx, today);
    expect(c.days[0]).toMatchObject({ pain_free: true, attacks: [] });
    expect(c.days[1]).toMatchObject({ max_intensity: 6, had_pain: true, attacks: [{ id: -1 }] });
  });

  it('удалённый приступ исчезает из дня', () => {
    const a = attack(1, at('08:00'));
    const c = applyToCalendar({ ...cal, days: [{ ...cal.days[1], attacks: [a], had_pain: true, max_intensity: 4 }] },
      [{ kind: 'delete', key: 'd', at: at('10:00'), attack: 1 }], ctx, today);
    expect(c.days[0]).toMatchObject({ attacks: [], had_pain: false, max_intensity: null });
  });
});
