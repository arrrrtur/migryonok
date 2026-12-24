// In-memory реализация API для режима ?mock=1. Повторяет контракт backend настолько, насколько
// это нужно экранам; данные живут до перезагрузки страницы.
import { DateTime } from 'luxon';
import { ApiError } from '../api/client';
import type {
  Attack, AttackInput, AttackPatch, Course, DurationBucket, Intake, IntakeInput, Me, Medication, MedicationInput, MedReminderInput,
  OnboardingInput, Period, ReadingInput, ReminderPatch, ReminderSettings, Trigger,
} from '../api/types';
import { computeCourse, nextDose } from '../lib/course';
import { computeCalendar, computeStats, computeToday, medDaysThisMonth, painByDay, type DiaryInput } from '../lib/diary';
import { peakOf, withPeak, withReading } from '../lib/readings';
import { bucketFor, endFor, isOngoing, lastDate, type End } from '../lib/span';
import { now, setFixedNow } from '../lib/time';
import {
  earlierAttacks, MOCK_NOW, MOCK_TZ, mockDayFactors, mockMedications, mockPainFreeDays, mockTriggers, novemberAttacks,
  summerAttacks, type SeedAttack,
} from './data';
import { resetVisit, visitRoutes, type MockHandler } from './visit';

setFixedNow(MOCK_NOW);

const params = new URLSearchParams(window.location.search);

let nextId = 1000;
const id = () => nextId++;

const me: Me = {
  id: 1,
  first_name: 'Артур',
  tz: MOCK_TZ,
  onboarded: params.get('onboarding') !== '1',
  tz_mismatch: false,
  write_access: true,
  track_cycle: params.get('cycle') === '1',
};

// Отметки начала месячных для режима ?cycle=1.
const cycleStarts = new Set(['2026-10-18', '2026-11-15']);

let medications: Medication[] = structuredClone(mockMedications);
let triggers: Trigger[] = structuredClone(mockTriggers);
let attacks: Attack[] = [];
const reminders: ReminderSettings = {
  tz: MOCK_TZ,
  daily_checkin: { enabled: true, local_time: '21:00', days_mask: 127 },
  weekly_summary: { enabled: true },
  med_followup: { enabled: true },
  checkin_factors: { enabled: true },
  next_checkin_at: null,
};

function seed(s: SeedAttack): Attack {
  const start = DateTime.fromISO(`${s.date}T${s.start}`, { zone: MOCK_TZ });
  const attackId = id();
  const med = s.med && medications.find((m) => m.id === s.med!.id)!;
  return {
    id: attackId,
    started_at: start.toUTC().toISO()!,
    ended_at: start.plus({ minutes: s.minutes }).toUTC().toISO()!,
    end_unknown: false,
    last_date: lastDate(start, { at: start.plus({ minutes: s.minutes }), unknown: false }, MOCK_TZ),
    local_date: s.date,
    tz: MOCK_TZ,
    duration_bucket: s.bucket,
    intensity: s.intensity,
    readings: [{ at: start.toUTC().toISO()!, intensity: s.intensity }],
    seen_at: start.toUTC().toISO()!,
    zones: s.zones.map(([zid, level]) => ({ id: zid, level })),
    side_pattern: null,
    radiates: [],
    character: s.character,
    symptoms: [],
    impact: null,
    aura_types: [],
    aura_duration: null,
    aura_timing: null,
    trigger_ids: s.triggers,
    note: s.note ?? '',
    quiet_mode_used: false,
    intakes: med
      ? [{
          id: id(),
          attack_id: attackId,
          medication_id: med.id,
          medication_name: med.name,
          dose: med.dose,
          qty: 1,
          taken_at: DateTime.fromISO(`${s.date}T${s.med!.at}`, { zone: MOCK_TZ }).toUTC().toISO()!,
          relief: s.med!.relief,
        }]
      : [],
  };
}

if (params.get('empty') === '1') mockPainFreeDays.clear();
// ?short=1 — дневник ведётся две недели: «за 14 дней дневника» вместо среднего за месяц.
const short = params.get('short') === '1';
if (params.get('empty') !== '1') {
  attacks = [...summerAttacks(), ...earlierAttacks(), ...novemberAttacks]
    .filter((a) => !short || a.date >= '2026-11-16').map(seed);
}
if (params.get('active') === '1') {
  // Идущий приступ: начался в 16:10, как на макете тихого режима; ответа «помогло?» ещё нет.
  const a = seed({ ...novemberAttacks[8], date: '2026-11-29', start: '16:10', intensity: 7, note: '' });
  Object.assign(a, { ended_at: null, last_date: null, duration_bucket: 'ongoing', seen_at: '2026-11-29T15:00:00.000Z' });
  a.intakes[0].relief = null;
  a.readings = [[a.started_at, 4], ['2026-11-29T14:15:00.000Z', 7], ['2026-11-29T15:00:00.000Z', 6]]
    .map(([at, intensity]) => ({ at: at as string, intensity: intensity as number }));
  attacks.push(a);
}
if (params.get('stale') === '1') {
  // Сутки без отметок: «Приступ всё ещё идёт?»
  const a = seed({ ...novemberAttacks[9], date: '2026-11-28', start: '15:00', med: undefined });
  attacks.push(Object.assign(a, { ended_at: null, last_date: null, duration_bucket: 'ongoing' }));
}
if (params.get('unfinished') === '1') {
  // Приступ закрылся сам, без конца: «Когда прошёл приступ?»
  const a = seed({ ...novemberAttacks[8], date: '2026-11-25', start: '09:00', med: undefined });
  attacks.push(Object.assign(a, { ended_at: null, end_unknown: true, last_date: a.local_date, duration_bucket: null }));
}

/** Приёмы без приступа. */
let loose: { intake: Intake; tz: string }[] = [];
/** Приступы с ответом «Не помню» о конце. */
const dismissed = new Set<number>();

const diary = (): DiaryInput => ({
  attacks,
  loose,
  dismissed,
  medications,
  triggers,
  today: now().setZone(me.tz).toISODate()!,
  since: short ? '2026-11-16' : '2026-09-01',
  painFreeDays: mockPainFreeDays,
  dayFactors: mockDayFactors,
  trackCycle: me.track_cycle,
  cycleStarts,
});

function withUsage(list: Medication[]): Medication[] {
  const usage = medDaysThisMonth(diary());
  const last = new Map<number, string>();
  for (const i of [...attacks.flatMap((a) => a.intakes), ...loose.map((l) => l.intake)]) {
    if ((last.get(i.medication_id) ?? '') < i.taken_at) last.set(i.medication_id, i.taken_at);
  }
  return list.map((m) => ({ ...m, days_this_month: usage.get(m.id) ?? 0, last_taken_at: last.get(m.id) ?? null }));
}

function findAttack(attackId: number): Attack {
  const a = attacks.find((x) => x.id === attackId);
  if (!a) throw new ApiError(404, 'not found');
  return a;
}

function makeIntake(attackId: number | null, p: IntakeInput): Intake {
  const med = medications.find((m) => m.id === p.medication_id);
  if (!med) throw new ApiError(422, 'unknown medication');
  return {
    id: id(),
    attack_id: attackId,
    medication_id: med.id,
    medication_name: med.name,
    dose: med.dose,
    qty: p.qty ?? 1,
    taken_at: p.taken_at ?? now().toISO()!,
    relief: null,
  };
}

/** Поля конца приступа по чипу или явному времени (как journal.NewEnd на backend). */
function endOf(startedAt: string, bucket: DurationBucket | null, ended?: string | null) {
  const started = DateTime.fromISO(startedAt);
  const e: End = ended ? { at: DateTime.fromISO(ended), unknown: false } : endFor(bucket, started, now(), me.tz);
  return {
    ended_at: e.at?.toUTC().toISO() ?? null,
    end_unknown: e.unknown,
    last_date: lastDate(started, e, me.tz),
    duration_bucket: ended ? bucketFor(started, e.at!, bucket) : bucket,
  };
}

/** client_id → id приступа: повтор POST возвращает уже созданный, как backend. */
const byClientId = new Map<string, number>();

function createAttack(p: AttackInput): Attack {
  // ?offline=1 — нет сети: запись уходит в очередь на телефоне (скриншот «Нет сети»).
  if (params.get('offline') === '1') throw new TypeError('Failed to fetch');
  const known = p.client_id ? byClientId.get(p.client_id) : undefined;
  if (known != null) return findAttack(known);
  const started = p.started_at ?? now().toISO()!;
  const attackId = id();
  const a: Attack = {
    id: attackId,
    started_at: started,
    ...endOf(started, p.duration_bucket ?? 'ongoing', p.ended_at),
    local_date: DateTime.fromISO(started).setZone(me.tz).toISODate()!,
    tz: me.tz,
    intensity: p.intensity,
    readings: [{ at: started, intensity: p.intensity }],
    seen_at: started,
    zones: p.zones ?? [],
    side_pattern: p.side_pattern ?? null,
    radiates: p.radiates ?? [],
    character: p.character ?? [],
    symptoms: p.symptoms ?? [],
    impact: p.impact ?? null,
    aura_types: p.symptoms?.includes('aura') ? p.aura_types ?? [] : [],
    aura_duration: p.symptoms?.includes('aura') ? p.aura_duration ?? null : null,
    aura_timing: p.symptoms?.includes('aura') ? p.aura_timing ?? null : null,
    trigger_ids: p.trigger_ids ?? [],
    note: p.note ?? '',
    quiet_mode_used: p.quiet_mode_used ?? false,
    intakes: [],
  };
  a.intakes = (p.intakes ?? []).map((i) => makeIntake(attackId, i));
  // Идёт не больше одного приступа: прежний получает «конец неизвестен».
  if (isOngoing(a)) {
    for (const x of attacks.filter(isOngoing)) Object.assign(x, { end_unknown: true, duration_bucket: null, last_date: x.local_date });
  }
  attacks.push(a);
  if (p.client_id) byClientId.set(p.client_id, attackId);
  return a;
}

function addReading(a: Attack, p: ReadingInput): Attack {
  const at = p.at ? DateTime.fromISO(p.at) : now();
  a.readings = withReading(a.readings, at, p.intensity);
  a.intensity = peakOf(a.readings);
  a.seen_at = at.toUTC().toISO()!;
  return a;
}

function patchAttack(a: Attack, p: AttackPatch): Attack {
  if (p.intensity != null && p.intensity !== a.intensity) a.readings = withPeak(a.readings, a.intensity, p.intensity);
  if (p.end_dismissed) dismissed.add(a.id);
  const { end, end_dismissed: _, ended_at: endedAt, duration_bucket: bucket, ...rest } = p;
  Object.assign(a, Object.fromEntries(Object.entries(rest).filter(([, v]) => v !== undefined)));
  if (p.started_at) a.local_date = DateTime.fromISO(p.started_at).setZone(a.tz).toISODate()!;
  if (end) Object.assign(a, endOf(a.started_at, null, now().toISO()!));
  else if (endedAt !== undefined || (bucket !== undefined && bucket !== a.duration_bucket)) {
    Object.assign(a, endOf(a.started_at, bucket ?? a.duration_bucket, endedAt));
  } else if (p.started_at) Object.assign(a, endOf(a.started_at, a.duration_bucket, a.ended_at));
  if (!a.symptoms.includes('aura')) Object.assign(a, { aura_types: [], aura_duration: null, aura_timing: null });
  return a;
}

function patchReminders(p: ReminderPatch): ReminderSettings {
  if (p.daily_checkin) Object.assign(reminders.daily_checkin, p.daily_checkin);
  if (p.weekly_summary) reminders.weekly_summary = p.weekly_summary;
  if (p.med_followup) reminders.med_followup = p.med_followup;
  if (p.checkin_factors) reminders.checkin_factors = p.checkin_factors;
  return reminders;
}

function onboarding(p: OnboardingInput): Me {
  me.tz = p.tz;
  reminders.tz = p.tz;
  reminders.daily_checkin.local_time = p.checkin_time;
  me.write_access = p.write_access;
  for (const m of p.medications) medications.push(newMedication(m));
  me.onboarded = true;
  return me;
}

function newMedication(p: MedicationInput): Medication {
  return {
    id: id(),
    name: p.name,
    dose: p.dose ?? '',
    kind: p.kind,
    monthly_limit_days: p.monthly_limit_days ?? (p.kind === 'triptan' || p.kind === 'combination' ? 10 : p.kind === 'preventive' ? null : 15),
    archived: p.archived ?? false,
    days_this_month: 0,
    last_taken_at: null,
    reminder: p.kind === 'preventive' ? { enabled: false, local_time: '09:00' } : null,
  };
}

/** Напоминание профилактики: поле interval_days не пришло — режим прежний (как на backend). */
function putReminder(cur: Medication['reminder'], p: MedReminderInput): Medication['reminder'] {
  const interval = p.interval_days !== undefined ? p.interval_days : (cur?.interval_days ?? null);
  if (interval == null) return { enabled: p.enabled, local_time: p.local_time, interval_days: null, last_dose_on: null, next_dose_on: null };
  const last = p.last_dose_on ?? cur?.last_dose_on ?? now().setZone(me.tz).toISODate()!;
  return { enabled: p.enabled, local_time: p.local_time, interval_days: interval, last_dose_on: last, next_dose_on: nextDose(last, interval) };
}

/** «Было — стало» по неархивным курсам профилактики. */
function courses(): Course[] {
  const d = diary();
  const pain = painByDay(d.attacks, d.today);
  const first = d.attacks.reduce((m, a) => (a.local_date < m ? a.local_date : m), d.today);
  return medications
    .filter((m) => m.kind === 'preventive' && !m.archived && m.course_started_on)
    .flatMap((m) => {
      const c = computeCourse(pain, { started: m.course_started_on!, ended: m.course_ended_on ?? null }, d.today, first);
      return c ? [{
        medication_id: m.id, medication: `${m.name} ${m.dose}`.trim(), started_on: m.course_started_on!,
        ended_on: m.course_ended_on ?? null, ...c,
      }] : [];
    });
}

type Handler = MockHandler;

const routes: [string, RegExp, Handler][] = [
  ['GET', /^\/me$/, () => me],
  ['PATCH', /^\/me$/, (_, b) => Object.assign(me, b)],
  ['PUT', /^\/me\/timezone$/, (_, b) => {
    me.tz = (b as { tz: string }).tz;
    reminders.tz = me.tz;
  }],
  ['DELETE', /^\/me$/, () => {
    attacks = [];
    loose = [];
    medications = [];
    triggers = structuredClone(mockTriggers);
    me.onboarded = false;
    resetVisit();
  }],
  ['POST', /^\/onboarding$/, (_, b) => onboarding(b as OnboardingInput)],
  ['GET', /^\/medications$/, () => withUsage(medications)],
  ['POST', /^\/medications$/, (_, b) => {
    const m = newMedication(b as MedicationInput);
    medications.push(m);
    return m;
  }],
  ['PATCH', /^\/medications\/(\d+)$/, (m, b) => {
    const med = medications.find((x) => x.id === +m[1]);
    if (!med) throw new ApiError(404, 'not found');
    Object.assign(med, b);
    if (med.kind === 'preventive' && !med.reminder) med.reminder = { enabled: false, local_time: '09:00' };
    if (med.kind !== 'preventive') med.reminder = null;
    return withUsage([med])[0];
  }],
  ['PUT', /^\/medications\/(\d+)\/reminder$/, (m, b) => {
    const med = medications.find((x) => x.id === +m[1]);
    if (!med) throw new ApiError(404, 'not found');
    med.reminder = putReminder(med.reminder, b as MedReminderInput);
    return withUsage([med])[0];
  }],
  ['GET', /^\/triggers$/, () => {
    const freq = new Map<number, number>();
    for (const a of attacks) for (const t of a.trigger_ids) freq.set(t, (freq.get(t) ?? 0) + 1);
    return [...triggers].sort((a, b) => (freq.get(b.id) ?? 0) - (freq.get(a.id) ?? 0) || a.id - b.id);
  }],
  ['POST', /^\/triggers$/, (_, b) => {
    const title = (b as { title: string }).title.trim();
    const existing = triggers.find((x) => x.title.toLowerCase() === title.toLowerCase());
    if (existing) return existing;
    const tr: Trigger = { id: id(), code: null, title };
    triggers.push(tr);
    return tr;
  }],
  ['GET', /^\/today$/, () => computeToday(diary())],
  ['GET', /^\/calendar$/, (_, __, q) => computeCalendar(diary(), q.get('month')!)],
  ['GET', /^\/stats$/, (_, __, q) => ({ ...computeStats(diary(), q.get('period') as Period), courses: courses() })],
  ['POST', /^\/reports\/pdf$/, () => undefined],
  ['PUT', /^\/cycle\/starts\/(\d{4}-\d{2}-\d{2})$/, (m) => {
    if (m[1] > diary().today) throw new ApiError(422, 'date in the future');
    cycleStarts.add(m[1]);
  }],
  ['DELETE', /^\/cycle\/starts\/(\d{4}-\d{2}-\d{2})$/, (m) => {
    cycleStarts.delete(m[1]);
  }],
  ['PUT', /^\/days\/(\d{4}-\d{2}-\d{2})\/pain-free$/, (m) => {
    if (m[1] > diary().today) throw new ApiError(422, 'date in the future');
    if (attacks.some((a) => a.local_date === m[1])) throw new ApiError(409, 'day has an attack');
    mockPainFreeDays.add(m[1]);
  }],
  ['DELETE', /^\/days\/(\d{4}-\d{2}-\d{2})\/pain-free$/, (m) => {
    mockPainFreeDays.delete(m[1]);
  }],
  ['GET', /^\/attacks$/, (_, __, q) =>
    attacks.filter((a) => a.local_date >= q.get('from')! && a.local_date <= q.get('to')!)],
  ['POST', /^\/attacks$/, (_, b) => createAttack(b as AttackInput)],
  ['GET', /^\/attacks\/(\d+)$/, (m) => findAttack(+m[1])],
  ['PATCH', /^\/attacks\/(\d+)$/, (m, b) => patchAttack(findAttack(+m[1]), b as AttackPatch)],
  ['DELETE', /^\/attacks\/(\d+)$/, (m) => {
    attacks = attacks.filter((a) => a.id !== +m[1]);
  }],
  ['POST', /^\/attacks\/(\d+)\/intakes$/, (m, b) => {
    const a = findAttack(+m[1]);
    const i = makeIntake(a.id, b as IntakeInput);
    a.intakes.push(i);
    return i;
  }],
  ['POST', /^\/attacks\/(\d+)\/readings$/, (m, b) => addReading(findAttack(+m[1]), b as ReadingInput)],
  ['POST', /^\/intakes$/, (_, b) => {
    const intake = makeIntake(null, b as IntakeInput);
    loose.push({ intake, tz: me.tz });
    return intake;
  }],
  ['POST', /^\/attacks\/(\d+)\/rest$/, () => ({ fire_at: now().plus({ hours: 1 }).toISO() })],
  ['PATCH', /^\/intakes\/(\d+)$/, (m, b) => {
    for (const a of attacks) {
      const i = a.intakes.find((x) => x.id === +m[1]);
      if (i) return Object.assign(i, b);
    }
    throw new ApiError(404, 'not found');
  }],
  ['DELETE', /^\/intakes\/(\d+)$/, (m) => {
    for (const a of attacks) a.intakes = a.intakes.filter((x) => x.id !== +m[1]);
    loose = loose.filter((l) => l.intake.id !== +m[1]);
  }],
  ['GET', /^\/reminders$/, () => reminders],
  ['PATCH', /^\/reminders$/, (_, b) => patchReminders(b as ReminderPatch)],
  ...visitRoutes({ attacks: () => attacks, tz: () => me.tz }),
];

export async function mockRequest<T>(method: string, fullPath: string, body?: unknown): Promise<T> {
  if (params.get('fail') === '1') throw new ApiError(503, 'mock failure');
  const [path, qs] = fullPath.split('?');
  for (const [m, re, h] of routes) {
    const match = method === m ? path.match(re) : null;
    if (match) {
      const res = h(match, body, new URLSearchParams(qs ?? ''));
      return structuredClone(res) as T;
    }
  }
  throw new ApiError(404, `mock: no route ${method} ${path}`);
}
