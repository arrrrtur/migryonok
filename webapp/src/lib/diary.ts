// Подсчёты дневника по локальным датам. Источник правды — backend (internal/diary);
// эта копия логики нужна моковому режиму и покрыта тестами на тех же примерах.
import { DateTime } from 'luxon';
import type { Attack, CalendarMonth, CycleShare, Intake, Medication, Period, PillWarning, Stats, Today, Trigger } from '../api/types';
import { t } from '../i18n/ru';
import { isOngoing, spanDays } from './span';

export const TRIPTAN_LIMIT = 10;
export const ANALGESIC_LIMIT = 15;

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
    if (med!.kind === 'triptan' || med!.kind === 'combination') strict.add(date);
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
    return { date, max_intensity: pain.get(date) ?? null, had_pain: pain.has(date) };
  });

  const pills = pillDays(d, monthStart.toISODate()!, d.today);
  const limits = d.medications
    .filter((m) => !m.archived && isPainkiller(m) && m.monthly_limit_days)
    .map((m) => m.monthly_limit_days!);

  const sorted = [...d.attacks].sort((a, b) => b.started_at.localeCompare(a.started_at));
  const active = sorted.find(isOngoing) ?? null;
  return {
    streak,
    best_streak_month: best,
    week,
    pill_days: {
      count: pills.all.size,
      limit: limits.length ? Math.min(...limits) : TRIPTAN_LIMIT,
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
    },
  };
}

const round1 = (v: number) => Math.round(v * 10) / 10;

const PERIOD_MONTHS: Record<Period, number> = { '1m': 1, '3m': 3, '1y': 12 };

/** Окно периода: последние N месяцев до сегодня включительно. */
export function periodWindow(today: string, p: Period, back = 0) {
  const n = PERIOD_MONTHS[p];
  const end = DateTime.fromISO(today).minus({ months: n * back });
  const start = end.minus({ months: n }).plus({ days: 1 });
  return { from: start.toISODate()!, to: end.toISODate()! };
}

/** На меньшем сроке дневника «в среднем в месяц» не пересчитываем (как в backend). */
const MIN_AVERAGE_DAYS = 28;

/** Дни с болью в среднем на месяц: делим только на ту часть периода, когда дневник уже вёлся. */
export function averagePerMonth(days: number, w: { from: string; to: string }, first: string, months: number) {
  const length = (from: string) => DateTime.fromISO(w.to).diff(DateTime.fromISO(from), 'days').days + 1;
  const covered = Math.max(1, Math.round(length(first > w.from ? first : w.from)));
  const averaged = covered >= MIN_AVERAGE_DAYS;
  const perMonth = averaged ? round1(days / ((months * covered) / Math.round(length(w.from)))) : days;
  return { pain_days_per_month: perMonth, covered_days: covered, averaged };
}

export function computeStats(d: DiaryInput, period: Period): Stats {
  const months = PERIOD_MONTHS[period];
  const cur = periodWindow(d.today, period);
  const prev = periodWindow(d.today, period, 1);
  const pick = (w: { from: string; to: string }) =>
    d.attacks.filter((a) => a.local_date >= w.from && a.local_date <= w.to);
  const all = painByDay(d.attacks, d.today);
  const summary = (w: { from: string; to: string }) => {
    const v = [...between(all, w.from, w.to).values()];
    return {
      days: v.length,
      avg: v.length ? round1(v.reduce((s, x) => s + x, 0) / v.length) : null,
    };
  };
  const curA = pick(cur);
  const sc = summary(cur);
  const sp = summary(prev);
  const first = d.attacks.reduce((m, a) => (a.local_date < m ? a.local_date : m), d.since ?? d.today);
  const hasPrev = first <= prev.from;
  const avg = averagePerMonth(sc.days, cur, first, months);

  const unit = period === '1y' ? ('month' as const) : ('week' as const);
  const bars: Stats['bars'] = [];
  const end = DateTime.fromISO(cur.to);
  let s = DateTime.fromISO(cur.from).startOf(unit);
  for (; s <= end; s = s.plus(unit === 'week' ? { weeks: 1 } : { months: 1 })) {
    const e = s.endOf(unit);
    const sm = summary({ from: s.toISODate()!, to: e.toISODate()! });
    bars.push({
      start: s.toISODate()!,
      label: t.monthsShort[(unit === 'week' ? s.plus({ days: 3 }) : s).month - 1],
      pain_days: sm.days,
      avg_intensity: sm.avg,
    });
  }

  const tcount = new Map<number, number>();
  for (const a of curA) for (const id of a.trigger_ids) tcount.set(id, (tcount.get(id) ?? 0) + 1);
  const tname = new Map(d.triggers.map((x) => [x.id, x.title]));
  const top = [...tcount.entries()]
    .sort((a, b) => b[1] - a[1] || (tname.get(a[0]) ?? '').localeCompare(tname.get(b[0]) ?? '', 'ru'))
    .slice(0, 5)
    .map(([id, count]) => ({ title: tname.get(id) ?? '?', count }));

  const eff = new Map<string, { helped: number; partial: number; total: number }>();
  for (const a of curA) {
    for (const i of a.intakes) {
      if (!i.relief) continue;
      const name = `${i.medication_name} ${i.dose}`.trim();
      const e = eff.get(name) ?? { helped: 0, partial: 0, total: 0 };
      e.total++;
      if (i.relief === 'full') e.helped++;
      if (i.relief === 'partial') e.partial++;
      eff.set(name, e);
    }
  }

  return {
    period,
    from: cur.from,
    to: cur.to,
    chronic_hint: false,
    ...avg,
    pain_days_per_month_prev: hasPrev ? round1(sp.days / months) : null,
    avg_intensity: sc.avg,
    avg_intensity_prev: hasPrev ? sp.avg : null,
    bars,
    bar_unit: unit,
    top_triggers: top,
    effectiveness: [...eff.entries()]
      .sort((a, b) => b[1].total - a[1].total)
      .map(([medication, e]) => ({ medication, ...e })),
    ...(d.trackCycle
      ? { cycle: cycleShare(curA.map((a) => a.local_date), d.cycleStarts ?? [], cur.from, cur.to) }
      : {}),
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
