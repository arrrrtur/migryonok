// Подсчёты дневника по локальным датам. Источник правды — backend (internal/diary);
// эта копия логики нужна моковому режиму и покрыта тестами на тех же примерах.
import { DateTime } from 'luxon';
import type {
  Attack, CalendarMonth, CycleShare, DayPart, DoctorReport, Fill, InsightMonth, Insights, Intake, Medication, Period, PillWarning, Today, Trigger,
} from '../api/types';
import { isOngoing, spanDays } from './span';

export const TRIPTAN_LIMIT = 10;
export const ANALGESIC_LIMIT = 15;

/** Лекарства с порогом 10 дней: триптаны и комбинированные. */
const isStrict = (m: Medication) => m.kind === 'triptan' || m.kind === 'combination';
const isPainkiller = (m: Medication | undefined) => !!m && m.kind !== 'preventive';

export interface DiaryInput {
  attacks: Attack[];
  medications: Medication[];
  triggers: Trigger[];
  /** Локальная дата «сегодня» в зоне пользователя. */
  today: string;
  /** Дни, когда в чек-ине ответили «не болела». */
  painFreeDays?: Set<string>;
  /** Сон и стресс из вечернего чек-ина по датам. */
  dayFactors?: Map<string, { sleep_hours?: number; stress?: number }>;
  /** Дата регистрации: серия не длиннее срока ведения дневника. */
  since?: string;
  /** Отслеживание цикла и даты начала месячных. */
  trackCycle?: boolean;
  cycleStarts?: Set<string>;
  /** Приёмы без приступа и зона, в которой они записаны. */
  loose?: { intake: Intake; tz: string }[];
  /** Приступы, о конце которых ответили «Не помню». */
  dismissed?: Set<number>;
}

/** Все приёмы дневника с локальной датой: в приступах и без них. */
function intakesByDate(d: DiaryInput) {
  return [...d.attacks.flatMap((a) => a.intakes.map((intake) => ({ intake, tz: a.tz }))), ...(d.loose ?? [])]
    .map(({ intake, tz }) => ({ intake, date: DateTime.fromISO(intake.taken_at, { zone: 'utc' }).setZone(tz).toISODate()! }));
}

/** О приступах старше не спрашиваем, когда они прошли: этого уже не вспомнить. */
const UNFINISHED_DAYS = 14;

/** Окно «около начала месячных»: от −2 до +3 дней. */
export const CYCLE_DAYS_BEFORE = 2;
export const CYCLE_DAYS_AFTER = 3;

const shiftDate = (date: string, days: number) => DateTime.fromISO(date).plus({ days }).toISODate()!;

/** Сколько приступов [from, to] пришлось на окно −2…+3 от какой-либо отметки (как diary.CycleAttacks). */
export function cycleShare(attackDates: string[], starts: Iterable<string>, from: string, to: string): CycleShare {
  const list = [...starts];
  const spanFrom = shiftDate(from, -CYCLE_DAYS_AFTER);
  const spanTo = shiftDate(to, CYCLE_DAYS_BEFORE);
  const inWindow = (d: string) =>
    list.some((s) => d >= shiftDate(s, -CYCLE_DAYS_BEFORE) && d <= shiftDate(s, CYCLE_DAYS_AFTER));
  const inPeriod = attackDates.filter((d) => d >= from && d <= to);
  return {
    in_window: inPeriod.filter(inWindow).length,
    attacks: inPeriod.length,
    starts: list.filter((s) => s >= spanFrom && s <= spanTo).length,
  };
}

/** Максимальная сила боли по локальным датам: приступ занимает все свои дни до today. */
export function painByDay(attacks: Attack[], today: string): Map<string, number> {
  const m = new Map<string, number>();
  for (const a of attacks) {
    for (const day of spanDays(a, today)) m.set(day, Math.max(m.get(day) ?? 0, a.intensity));
  }
  return m;
}

/** Дни карты в [from, to]. */
const between = (pain: Map<string, number>, from: string, to: string) =>
  new Map([...pain].filter(([d]) => d >= from && d <= to));

/** Локальные даты с приёмом обезболивающих (по видам). */
export function pillDays(d: DiaryInput, from: string, to: string) {
  const byId = new Map(d.medications.map((m) => [m.id, m]));
  const all = new Set<string>();
  /** Дни с лекарствами, у которых порог 10 дней: триптаны и комбинированные. */
  const strict = new Set<string>();
  for (const { intake, date } of intakesByDate(d)) {
    if (date < from || date > to) continue;
    const med = byId.get(intake.medication_id);
    if (!isPainkiller(med)) continue;
    all.add(date);
    if (isStrict(med!)) strict.add(date);
  }
  return { all, strict };
}

/** С какого дня предупреждать: без триптанов — с 8 (не чаще 2 дней в неделю). */
const TRIPTAN_WARN_FROM = TRIPTAN_LIMIT - 3;
const ANALGESIC_WARN_FROM = 8;

/** Предупреждение о частоте обезболивающих: триптаны и комбинированные от 7 из 10, остальные от 8 (порог 15). */
export function pillWarning(days: number, triptanUsed: boolean): PillWarning | null {
  const limit = triptanUsed ? TRIPTAN_LIMIT : ANALGESIC_LIMIT;
  const kind = triptanUsed ? ('triptan' as const) : ('analgesic' as const);
  return days >= (triptanUsed ? TRIPTAN_WARN_FROM : ANALGESIC_WARN_FROM) ? { kind, days, limit } : null;
}

export function computeToday(d: DiaryInput): Today {
  const pain = painByDay(d.attacks, d.today);
  const today = DateTime.fromISO(d.today);
  const monthStart = today.startOf('month');
  // Серия — только отмеченные дни «без боли»: о дне без данных ничего не известно.
  const free = (day: DateTime) => !!d.painFreeDays?.has(day.toISODate()!) && !pain.has(day.toISODate()!);

  let streak = 0;
  // Сегодня ещё может не быть ответа — тогда считаем до вчера.
  let day = free(today) || pain.has(d.today) ? today : today.minus({ days: 1 });
  for (; free(day); day = day.minus({ days: 1 })) streak++;

  let best = 0;
  let run = 0;
  for (let x = monthStart; x <= today; x = x.plus({ days: 1 })) {
    run = free(x) ? run + 1 : 0;
    best = Math.max(best, run);
  }

  const ws = today.startOf('week');
  const week = Array.from({ length: 7 }, (_, i) => {
    const date = ws.plus({ days: i }).toISODate()!;
    return { date, max_intensity: pain.get(date) ?? null, had_pain: pain.has(date), pain_free: !pain.has(date) && !!d.painFreeDays?.has(date) };
  });

  const pills = pillDays(d, monthStart.toISODate()!, d.today);
  // Порог — по принятым в этом месяце лекарствам, пока приёмов нет — по аптечке (как на backend).
  const strictKit = d.medications.some((m) => !m.archived && isStrict(m));

  const sorted = [...d.attacks].sort((a, b) => b.started_at.localeCompare(a.started_at));
  const active = sorted.find(isOngoing) ?? null;
  return {
    streak,
    best_streak_month: best,
    week,
    pill_days: {
      count: pills.all.size,
      limit: (pills.all.size ? pills.strict.size > 0 : strictKit) ? TRIPTAN_LIMIT : ANALGESIC_LIMIT,
      warning: pillWarning(pills.all.size, pills.strict.size > 0),
    },
    last_attack: sorted[0] ?? null,
    active_attack: active,
    unfinished_attack: active
      ? null
      : sorted.find((a) => a.end_unknown && a.local_date >= shiftDate(d.today, -UNFINISHED_DAYS) && !d.dismissed?.has(a.id)) ?? null,
    pressure: null,
  };
}

export function computeCalendar(d: DiaryInput, month: string): CalendarMonth {
  const start = DateTime.fromISO(month + '-01');
  const end = start.endOf('month');
  const from = start.toISODate()!;
  const to = end.toISODate()!;
  const pain = between(painByDay(d.attacks, d.today), from, to);
  const pills = pillDays(d, from, to);

  const days = [];
  for (let day = start; day <= end; day = day.plus({ days: 1 })) {
    const date = day.toISODate()!;
    days.push({
      date,
      max_intensity: pain.get(date) ?? null,
      had_med: pills.all.has(date),
      pain_free: !pain.has(date) && !!d.painFreeDays?.has(date),
      had_pain: pain.has(date),
      cycle_start: !!d.trackCycle && !!d.cycleStarts?.has(date),
      attacks: d.attacks
        .filter((a) => spanDays(a, d.today).includes(date))
        .sort((a, b) => a.started_at.localeCompare(b.started_at)),
      ...d.dayFactors?.get(date),
    });
  }
  const values = [...pain.values()];
  return {
    month,
    days,
    summary: {
      pain_days: pain.size,
      avg_intensity: values.length ? round1(values.reduce((s, v) => s + v, 0) / values.length) : null,
      med_days: pills.all.size,
      warning: pillWarning(pills.all.size, pills.strict.size > 0),
      ...filled(d, from, to),
    },
  };
}

const round1 = (v: number) => Math.round(v * 10) / 10;

/** Начало дневника: регистрация или самая ранняя запись. */
const firstDay = (d: DiaryInput) =>
  d.attacks.reduce((m, a) => (a.local_date < m ? a.local_date : m), d.since ?? d.today);

/** Заполненные дни [from, to] с начала дневника по сегодня; сегодня без записи — ещё не пропуск. */
export function filled(d: DiaryInput, from: string, to: string): Fill {
  const pain = painByDay(d.attacks, d.today);
  const first = firstDay(d);
  const out = { days: 0, filled_days: 0 };
  for (let day = first > from ? first : from; day <= to && day <= d.today; day = shiftDate(day, 1)) {
    const known = pain.has(day) || !!d.painFreeDays?.has(day);
    if (known) out.filled_days++;
    if (known || day !== d.today) out.days++;
  }
  return out;
}

/** До этого числа сравниваются два последних полных месяца. */
const COMPARE_FROM_DAY = 7;

function comparison(d: DiaryInput): Insights['comparison'] {
  const pain = painByDay(d.attacks, d.today);
  const today = DateTime.fromISO(d.today);
  const early = today.day < COMPARE_FROM_DAY;
  const curTo = early ? today.minus({ months: 1 }).endOf('month') : today;
  const prevTo = early ? curTo.minus({ months: 1 }).endOf('month') : today.minus({ months: 1 });
  const span = (end: DateTime) => {
    const [from, to] = [end.startOf('month').toISODate()!, end.toISODate()!];
    return { from, to, pain_days: between(pain, from, to).size, ...filled(d, from, to) };
  };
  const [cur, prev] = [span(curTo), span(prevTo)];
  if (firstDay(d) > prev.from) return null;
  const enough = (f: Fill) => f.days > 0 && f.filled_days * 3 >= f.days * 2;
  return { cur, prev, reliable: enough(cur) && enough(prev) };
}

function insightMonth(d: DiaryInput, start: DateTime): InsightMonth {
  const [from, to] = [start.toISODate()!, start.endOf('month').toISODate()!];
  const values = [...between(painByDay(d.attacks, d.today), from, to).values()];
  const attacks = d.attacks.filter((a) => a.local_date >= from && a.local_date <= to);
  const known = attacks.flatMap((a) =>
    (a.ended_at ? [DateTime.fromISO(a.ended_at).diff(DateTime.fromISO(a.started_at), 'minutes').minutes] : []));
  return {
    month: start.toFormat('yyyy-MM'), ...filled(d, from, to), full: firstDay(d) <= from && to <= d.today,
    pain_days: values.length, med_days: pillDays(d, from, to).all.size, attacks: attacks.length,
    avg_intensity: values.length ? round1(values.reduce((s, v) => s + v, 0) / values.length) : null,
    avg_duration_min: known.length ? Math.round(known.reduce((s, v) => s + v, 0) / known.length) : null,
  };
}

const dayPart = (hour: number): DayPart =>
  hour >= 5 && hour < 12 ? 'morning' : hour >= 12 && hour < 17 ? 'day' : hour >= 17 && hour < 23 ? 'evening' : 'night';

/** Экран «Выводы», как diary.ComputeInsights на backend. */
const REPORT_MONTHS = { '1m': 1, '3m': 3, '1y': 12 } as const;
/** Среднее на месяц показываем, только если дневник вёлся дольше месяца. */
const AVERAGE_FROM_DAYS = 32;

/** Отчёт врачу без подготовки к приёму: она хранится отдельно. */
export function computeReport(d: DiaryInput, period: Period): Omit<DoctorReport, 'prep'> {
  const today = DateTime.fromISO(d.today);
  const start = today.minus({ months: REPORT_MONTHS[period] }).plus({ days: 1 });
  const from = [start.toISODate()!, firstDay(d)].sort().at(-1)!;
  const to = d.today;
  const pain = between(painByDay(d.attacks, d.today), from, to);
  const values = [...pain.values()];
  const attacks = d.attacks.filter((a) => spanDays(a, d.today).some((x) => x >= from && x <= to))
    .sort((a, b) => b.started_at.localeCompare(a.started_at));

  const calendar: DoctorReport['calendar'] = [];
  const months: DoctorReport['months'] = [];
  for (let day = from; day <= to; day = shiftDate(day, 1)) {
    const state = pain.has(day) ? 'pain' : d.painFreeDays?.has(day) ? 'free' : 'none';
    calendar.push({ date: day, state, intensity: pain.get(day) ?? null });
    const month = day.slice(0, 7);
    if (months.at(-1)?.month !== month) {
      const ends = `${month}-31` < to ? `${month}-31` : to;
      months.push({ month, pain_days: between(pain, day, ends).size, med_days: pillDays(d, day, ends).all.size });
    }
  }

  const covered = calendar.length;
  const share = covered / (today.diff(start, 'days').days + 1);
  return {
    period, from, to, ...filled(d, from, to),
    pain_days: pain.size, attacks_count: attacks.length, med_days: pillDays(d, from, to).all.size,
    pain_days_per_month: covered >= AVERAGE_FROM_DAYS ? round1(pain.size / (REPORT_MONTHS[period] * share)) : null,
    avg_intensity: values.length ? round1(values.reduce((s, v) => s + v, 0) / values.length) : null,
    calendar, months, medicines: reportMeds(d, from, to), top_triggers: topTriggers(d, attacks),
    recent_attacks: attacks.slice(0, 5),
  };
}

function reportMeds(d: DiaryInput, from: string, to: string): DoctorReport['medicines'] {
  const kinds = new Map(d.medications.map((m) => [m.id, m]));
  const by = new Map<string, { m: DoctorReport['medicines'][number]; dates: Set<string> }>();
  for (const { intake: i, date } of intakesByDate(d)) {
    if (date < from || date > to || !isPainkiller(kinds.get(i.medication_id))) continue;
    const medication = `${i.medication_name} ${i.dose}`.trim();
    const row = by.get(medication)
      ?? { m: { medication, days: 0, intakes: 0, helped: 0, partial: 0, answered: 0 }, dates: new Set<string>() };
    const { m } = row;
    m.intakes++;
    m.days = row.dates.add(date).size;
    if (i.relief) m.answered++;
    if (i.relief === 'full') m.helped++;
    if (i.relief === 'partial') m.partial++;
    by.set(medication, row);
  }
  return [...by.values()].map((x) => x.m).sort((a, b) => b.intakes - a.intakes);
}

function topTriggers(d: DiaryInput, attacks: Attack[]) {
  const count = new Map<number, number>();
  for (const a of attacks) for (const id of a.trigger_ids) count.set(id, (count.get(id) ?? 0) + 1);
  const name = new Map(d.triggers.map((x) => [x.id, x.title]));
  return [...count.entries()]
    .sort((a, b) => b[1] - a[1] || (name.get(a[0]) ?? '').localeCompare(name.get(b[0]) ?? '', 'ru'))
    .slice(0, 5)
    .map(([id, n]) => ({ title: name.get(id) ?? '?', count: n }));
}

export function computeInsights(d: DiaryInput): Insights {
  const today = DateTime.fromISO(d.today);
  const from = today.minus({ months: 3 }).plus({ days: 1 }).toISODate()!;
  const recent = d.attacks.filter((a) => a.local_date >= from && a.local_date <= d.today);

  const months = Array.from({ length: 12 }, (_, i) => today.startOf('month').minus({ months: 11 - i }))
    .filter((m) => m.endOf('month').toISODate()! >= firstDay(d)).map((m) => insightMonth(d, m));

  const day_parts = { morning: 0, day: 0, evening: 0, night: 0 };
  for (const a of recent) day_parts[dayPart(DateTime.fromISO(a.started_at, { zone: a.tz }).hour)]++;

  const eff = new Map<string, { helped: number; partial: number; total: number }>();
  for (const i of recent.flatMap((a) => a.intakes)) {
    if (!i.relief) continue;
    const name = `${i.medication_name} ${i.dose}`.trim();
    const e = eff.get(name) ?? { helped: 0, partial: 0, total: 0 };
    e.total++;
    if (i.relief === 'full') e.helped++;
    if (i.relief === 'partial') e.partial++;
    eff.set(name, e);
  }

  return {
    comparison: comparison(d),
    months,
    attacks: recent.length,
    day_parts,
    top_triggers: topTriggers(d, recent),
    effectiveness: [...eff.entries()].sort((a, b) => b[1].total - a[1].total).map(([medication, e]) => ({ medication, ...e })),
    chronic_hint: false,
    ...(d.trackCycle ? { cycle: cycleShare(recent.map((a) => a.local_date), d.cycleStarts ?? [], from, d.today) } : {}),
  };
}

/** Число дней приёма каждого лекарства в текущем месяце. */
export function medDaysThisMonth(d: DiaryInput): Map<number, number> {
  const monthStart = DateTime.fromISO(d.today).startOf('month').toISODate()!;
  const sets = new Map<number, Set<string>>();
  for (const { intake, date } of intakesByDate(d)) {
    if (date < monthStart || date > d.today) continue;
    if (!sets.has(intake.medication_id)) sets.set(intake.medication_id, new Set());
    sets.get(intake.medication_id)!.add(date);
  }
  return new Map([...sets].map(([k, v]) => [k, v.size]));
}
