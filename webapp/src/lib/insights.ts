// Вывод экрана «Выводы» словами по цифрам с сервера.
import { DateTime } from 'luxon';
import type { Insights, InsightSpan } from '../api/types';
import { t } from '../i18n/ru';

const month = (date: string) => DateTime.fromISO(date).month - 1;
const lastDay = (date: string) => DateTime.fromISO(date).day;

/** «1–24 декабря с теми же числами ноября»; полные месяцы и разные числа называем прямо. */
function compared(cur: InsightSpan, prev: InsightSpan): string {
  const full = (s: InsightSpan) => DateTime.fromISO(s.to).hasSame(DateTime.fromISO(s.to).endOf('month'), 'day');
  const range = (s: InsightSpan) => `1–${lastDay(s.to)} ${t.monthsGen[month(s.to)]}`;
  if (full(cur) && full(prev)) {
    return t.insights.comparedMonths(t.monthsNom[month(cur.to)].toLowerCase(), t.monthsNom[month(prev.to)].toLowerCase());
  }
  return lastDay(cur.to) === lastDay(prev.to)
    ? t.insights.comparedSame(range(cur), t.monthsGen[month(prev.to)])
    : t.insights.comparedRanges(range(cur), range(prev));
}

export interface Conclusion {
  title: string;
  notes: string[];
}

/** Главная фраза. «Реже» и «чаще» — только если в обоих отрезках хватает заполненных дней. */
export function conclusion({ comparison: c, months }: Pick<Insights, 'comparison' | 'months'>): Conclusion {
  if (!c) {
    const m = months[months.length - 1];
    return { title: t.insights.only(m.pain_days, t.monthsIn[month(`${m.month}-01`)]), notes: [] };
  }
  const { cur, prev } = c;
  const notes = [compared(cur, prev)];
  if (!c.reliable) {
    const filled = (s: InsightSpan) => `${t.insights.ofDays(s.filled_days, s.days)} в ${t.monthsIn[month(s.to)]}`;
    return { title: t.insights.plain(cur.pain_days, prev.pain_days), notes: [...notes, t.insights.tooEmpty(filled(cur), filled(prev))] };
  }
  const say = cur.pain_days < prev.pain_days ? t.insights.less : cur.pain_days > prev.pain_days ? t.insights.more : t.insights.same;
  return { title: say(cur.pain_days, prev.pain_days), notes };
}
