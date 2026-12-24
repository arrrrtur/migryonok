import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import type { Attack } from '../api/types';
import {
  draftMeds, emptyForm, endError, formOfAttack, formOfInput, intakeChanges, intakeInput, timeFields, withTime, type FormState,
} from './recordForm';
import { setFixedNow } from './time';

const TZ = 'Europe/Moscow';
const NOW = '2026-12-04T15:40'; // по Москве

beforeEach(() => setFixedNow('2026-12-04T12:40:20Z'));
afterEach(() => setFixedNow(null));

const attack = (p: Partial<Attack>): Attack => ({
  id: 7, started_at: '2026-12-01T07:00:30Z', ended_at: '2026-12-01T10:00:10Z', end_unknown: false, last_date: '2026-12-01',
  local_date: '2026-12-01', tz: TZ, duration_bucket: '1to4h', intensity: 6, readings: [], seen_at: '2026-12-01T06:00:00Z', zones: [], side_pattern: null,
  radiates: [], character: [], symptoms: [], impact: null, aura_types: [], aura_duration: null, aura_timing: null,
  trigger_ids: [], note: '', quiet_mode_used: false, intakes: [], ...p,
});

describe('timeFields: новая запись', () => {
  const form = (p: Partial<FormState>) => ({ ...emptyForm(TZ), start: '2026-12-04T14:20', ...p });
  const started_at = '2026-12-04T11:20:00Z';
  it.each([
    ['идёт сейчас', {}, { started_at, duration_bucket: 'ongoing' }],
    ['уже закончился', { stillHurts: false }, { started_at, ended_at: '2026-12-04T12:40:00Z' }],
    ['закончился раньше', { stillHurts: false, end: '2026-12-04T15:00' }, { started_at, ended_at: '2026-12-04T12:00:00Z' }],
    ['чип без конца', { bucket: '4to72h' }, { started_at, duration_bucket: '4to72h' }],
    ['чип и конец', { bucket: '1to4h', end: '2026-12-04T15:30' },
      { started_at, duration_bucket: '1to4h', ended_at: '2026-12-04T12:30:00Z' }],
  ] as [string, Partial<FormState>, object][])('%s', (_, p, want) => {
    expect(timeFields(form(p), TZ)).toEqual(want);
  });
});

describe('timeFields: правка', () => {
  const edit = (a: Attack, p: Partial<FormState>) => {
    const form = formOfAttack(a, TZ);
    return timeFields({ ...form, ...p }, TZ, { form, attack: a });
  };
  const open = attack({ ended_at: null, last_date: null, duration_bucket: 'ongoing', started_at: '2026-12-04T12:40:10Z' });
  const unknown = attack({ ended_at: null, end_unknown: true, duration_bucket: null });

  it('только заметка — время не отправляется', () => {
    expect(edit(attack({}), { note: 'x' })).toEqual({});
    expect(edit(unknown, { note: 'x' })).toEqual({});
    expect(edit(open, { note: 'x' })).toEqual({});
  });
  it('конец поправили', () => {
    expect(edit(attack({}), { end: '2026-12-01T12:00' })).toEqual({ duration_bucket: '1to4h', ended_at: '2026-12-01T09:00:00Z' });
    expect(edit(unknown, { end: '2026-12-02T01:00' })).toEqual({ ended_at: '2026-12-01T22:00:00Z' });
  });
  it('выбрали другой чип — прежний конец снимается', () => {
    expect(edit(attack({}), { bucket: '4to72h', end: null })).toEqual({ duration_bucket: '4to72h', ended_at: null });
  });
  it('снова болит', () => {
    expect(edit(attack({}), { bucket: 'ongoing', end: null, stillHurts: true })).toEqual({ duration_bucket: 'ongoing', ended_at: null });
  });
  it('закрыли в минуту начала — конец не раньше начала', () => {
    expect(edit(open, { stillHurts: false, end: NOW })).toEqual({ ended_at: '2026-12-04T12:40:10Z' });
  });
});

describe('endError', () => {
  const s = { ...emptyForm(TZ), bucket: '1to4h' as const, start: '2026-12-04T14:20' };
  it.each([
    [null, null], ['2026-12-04T15:00', null], ['2026-12-04T14:00', 'before'], ['2026-12-04T16:00', 'future'],
  ])('%s → %s', (end, want) => expect(endError({ ...s, end }, NOW)).toBe(want));
  it('идёт сейчас: конец не проверяется', () => {
    expect(endError({ ...s, bucket: 'ongoing', end: '2026-12-04T14:00' }, NOW)).toBeNull();
  });
});

describe('приёмы', () => {
  const intake = (id: number, taken_at: string) => ({
    id, attack_id: 7, medication_id: 2, medication_name: 'Ибупрофен', dose: '', qty: 1, taken_at, relief: null,
  });
  const a = attack({ intakes: [intake(1, '2026-12-01T07:00:00Z'), intake(2, '2026-12-01T15:00:00Z')] });

  it('два приёма одного лекарства — две строки, правка одной не трогает другую', () => {
    const { meds } = formOfAttack(a, TZ);
    expect(meds.map((l) => l.at)).toEqual(['2026-12-01T10:00', '2026-12-01T18:00']);
    expect(intakeChanges(meds, meds, TZ)).toEqual({ add: [], update: [], remove: [] });
    const next = [{ ...meds[0], at: '2026-12-01T09:30' }, meds[1]];
    expect(intakeChanges(meds, next, TZ)).toEqual({ add: [], remove: [], update: [{ id: 1, taken_at: '2026-12-01T06:30:00Z' }] });
  });

  it('новый приём уходит с client_id, убранный удаляется', () => {
    const { meds } = formOfAttack(a, TZ);
    const line = { key: 'uuid', med: 2, qty: 2, at: '2026-12-01T20:00' };
    expect(intakeChanges(meds, [meds[1], line], TZ)).toEqual({
      add: [{ medication_id: 2, qty: 2, taken_at: '2026-12-01T17:00:00Z', client_id: 'uuid' }], update: [], remove: [1],
    });
  });

  it('лекарства старого черновика', () => {
    expect(draftMeds({ 1: { qty: 2, time: '14:25' } }, '2026-12-04T14:20')).toMatchObject([{ med: 1, qty: 2, at: '2026-12-04T14:25' }]);
    // Начало в 23:00, таблетка в 00:30 — следующий день.
    expect(draftMeds({ 1: { qty: 1, time: '00:30' } }, '2026-12-03T23:00')[0].at).toBe('2026-12-04T00:30');
    expect(draftMeds(undefined, '2026-12-04T14:20')).toEqual([]);
  });

  it('время из будущего — это вчера', () => {
    expect(withTime('2026-12-04T15:00', '15:30', NOW)).toBe('2026-12-04T15:30');
    expect(withTime('2026-12-04T15:00', '23:30', NOW)).toBe('2026-12-03T23:30');
  });

  it('форма отклонённой записи восстанавливается без потерь', () => {
    const line = { key: 'uuid', med: 2, qty: 1, at: '2026-12-04T14:30' };
    const s: FormState = { ...emptyForm(TZ), start: '2026-12-04T14:20', bucket: '1to4h', end: '2026-12-04T15:00', stillHurts: false, meds: [line] };
    const body = { intensity: 6, ...timeFields(s, TZ), intakes: [intakeInput(line, TZ)] };
    expect(formOfInput(body, TZ)).toEqual(s);
  });
});
