// «Было — стало» для курса профилактики и даты режима «раз в N дней». Источник правды —
// backend (internal/diary/course.go, internal/reminders/dose.go); эта копия нужна моковому
// режиму и форме лекарства и покрыта тестами на тех же примерах.
import { DateTime } from 'luxon';
import type { Course } from '../api/types';
import { t } from '../i18n/ru';

const BASELINE_MONTHS = 3;
const REVIEW_MONTHS = 3;
const DAYS_PER_MONTH = 30;

/** Быстрые значения интервала уколов: анти-CGRP 28–30 дней, ботокс 12 недель, 3 месяца. */
export const INTERVAL_PRESETS = [28, 30, 84, 90] as const;
export const MIN_INTERVAL = 2;
export const MAX_INTERVAL = 366;

const d = (s: string) => DateTime.fromISO(s, { zone: 'utc' });
const iso = (x: DateTime) => x.toISODate()!;
/** Сдвиг на n месяцев с прижатием к концу месяца (31 марта − 1 = 28 февраля), как в Go. */
const addMonths = (s: string, n: number) => iso(d(s).plus({ months: n }));
const daysIn = (from: string, to: string) => Math.round(d(to).diff(d(from), 'days').days) + 1;
const round1 = (v: number) => Math.round(v * 10) / 10;
const addDays = (s: string, n: number) => iso(d(s).plus({ days: n }));

/** Дата следующего приёма через interval дней после last. */
export const nextDose = (last: string, interval: number) => addDays(last, interval);

function painIn(pain: Map<string, number>, from: string, to: string) {
  let days = 0;
  let sum = 0;
  let n = 0;
  for (const [day, v] of pain) {
    if (day < from || day > to) continue;
    days++;
    if (v >= 0) {
      sum += v;
      n++;
    }
  }
  return { days, avg: n ? round1(sum / n) : null };
}

/**
 * Карточка «было — стало». pain — максимальная сила по локальным датам, first — начало дневника.
 * null, если на курсе ещё не прошёл месяц.
 */
export function computeCourse(
  pain: Map<string, number>,
  c: { started: string; ended: string | null },
  today: string,
  first: string,
): Omit<Course, 'medication_id' | 'medication' | 'started_on' | 'ended_on'> | null {
  const end = c.ended && c.ended < today ? c.ended : today;
  if (end < addDays(addMonths(c.started, 1), -1)) return null;

  const afterLen = daysIn(c.started, end);
  const after = (painIn(pain, c.started, end).days * DAYS_PER_MONTH) / afterLen;

  let before: number | null = null;
  let change: number | null = null;
  const baseFrom = [addMonths(c.started, -BASELINE_MONTHS), first].sort().at(-1)!;
  if (baseFrom <= addMonths(c.started, -1)) {
    const baseTo = addDays(c.started, -1);
    const b = (painIn(pain, baseFrom, baseTo).days * DAYS_PER_MONTH) / daysIn(baseFrom, baseTo);
    before = round1(b);
    if (b > 0) change = Math.round(((after - b) / b) * 100);
  }

  const bars: Course['bars'] = [];
  for (let k = -BASELINE_MONTHS; ; k++) {
    const from = addMonths(c.started, k);
    if (from > end) break;
    let to = addDays(addMonths(c.started, k + 1), -1);
    if (to < first) continue;
    const partial = to > end;
    if (partial) to = end;
    const p = painIn(pain, from, to);
    bars.push({
      start: from, label: t.monthsShort[d(from).month - 1], pain_days: p.days, avg_intensity: p.avg,
      on_course: k >= 0, partial,
    });
  }

  let toReview = 0;
  const review = addMonths(c.started, REVIEW_MONTHS);
  if (!c.ended && today < review) toReview = Math.max(1, Math.round((daysIn(today, review) - 1) / DAYS_PER_MONTH));

  return {
    course_days: afterLen,
    before_per_month: before,
    after_per_month: round1(after),
    change_pct: change,
    bars,
    months_to_review: toReview,
  };
}
