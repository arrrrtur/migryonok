// Замеры боли в приступе: линия, «Как сейчас?», варианты «Когда прошло?». Правила замеров те же,
// что на backend (internal/journal): моковый режим считает по ним сам.
import type { DateTime } from 'luxon';
import type { Attack, Reading } from '../api/types';
import { inTz, now } from './time';

/** Замер раньше этого срока после прошлого исправляет его, а не добавляет новый. */
const WINDOW_MINUTES = 5;
/** Столько часов без отметок — и главная спрашивает, идёт ли приступ. */
export const STALE_HOURS = 24;

/** Сила боли сейчас: последний замер. */
export const currentPain = (a: Pick<Attack, 'readings' | 'intensity'>) => a.readings.at(-1)?.intensity ?? a.intensity;

/** Сутки ничего не отмечали: возможно, приступ забыли закрыть. */
export const isStale = (a: Pick<Attack, 'seen_at'>) => now().diff(inTz(a.seen_at, 'utc')).as('hours') > STALE_HOURS;

export function withReading(list: Reading[], at: DateTime, intensity: number): Reading[] {
  const before = list.filter((r) => inTz(r.at, 'utc') <= at);
  const after = list.slice(before.length);
  const last = before.at(-1);
  if (last && at.diff(inTz(last.at, 'utc')).as('minutes') < WINDOW_MINUTES) {
    return [...before.slice(0, -1), { ...last, intensity }, ...after];
  }
  return [...before, { at: at.toUTC().toISO()!, intensity }, ...after];
}

export const peakOf = (list: Reading[]) => Math.max(...list.map((r) => r.intensity));

/** Сила из формы — новый максимум: прежние максимумы получают его, более сильные ограничиваются им. */
export const withPeak = (list: Reading[], prev: number, peak: number): Reading[] =>
  list.map((r) => ({ ...r, intensity: r.intensity === prev ? peak : Math.min(r.intensity, peak) }));

/** Последняя отметка в приступе: замер, приём или «Ещё болит». */
export function lastMark(a: Pick<Attack, 'started_at' | 'seen_at' | 'readings' | 'intakes'>, tz: string): DateTime {
  return [a.seen_at, ...a.readings.map((r) => r.at), ...a.intakes.map((i) => i.taken_at)]
    .map((iso) => inTz(iso, tz))
    .reduce((m, x) => (x > m ? x : m), inTz(a.started_at, tz));
}

/** «30 минут назад», «Час назад», «3 часа назад» — только те, что позже последнего замера. */
export function endPresets(a: Pick<Attack, 'started_at' | 'readings'>): { minutes: number; at: DateTime }[] {
  const from = inTz(a.readings.at(-1)?.at ?? a.started_at, 'utc');
  return [30, 60, 180]
    .map((minutes) => ({ minutes, at: now().minus({ minutes }) }))
    .filter((p) => p.at > from);
}

/** Сколько длится приступ, если точного конца не помнят: как в чипе «1–4 ч», до конца дня. */
const SAME_DAY_HOURS = 4;

/** Примерный конец забытого приступа: в день последней отметки и в полдень следующего дня. */
export function forgottenEnds(a: Pick<Attack, 'started_at' | 'seen_at' | 'readings' | 'intakes'>, tz: string) {
  const last = lastMark(a, tz);
  const plus = last.plus({ hours: SAME_DAY_HOURS });
  const midnight = last.startOf('day').plus({ days: 1 });
  const noon = midnight.set({ hour: 12 });
  return {
    sameDay: plus < midnight ? plus : midnight.minus({ minutes: 1 }) > last ? midnight.minus({ minutes: 1 }) : last,
    nextDay: noon < now() ? noon : null,
  };
}
