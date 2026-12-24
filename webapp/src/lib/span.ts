// Конец приступа и дни боли. Источник правды — backend (internal/diary/span.go); копия нужна
// моковому режиму и покрыта тестами на тех же примерах.
import { DateTime } from 'luxon';
import type { Attack, DurationBucket } from '../api/types';

/** Дольше приступ не считается идущим: его забыли закрыть. */
export const ACTIVE_HOURS = 72;

export interface End {
  at: DateTime | null;
  unknown: boolean;
}

export const isOngoing = (a: Pick<Attack, 'ended_at' | 'end_unknown'>) => a.ended_at == null && !a.end_unknown;

/** Конец по чипу, когда время конца не указано. «4–72 ч» слишком широк: конец неизвестен. */
export function endFor(bucket: DurationBucket | null, started: DateTime, now: DateTime, tz: string): End {
  let at: DateTime;
  if (bucket === 'lt1h') at = started.plus({ hours: 1 });
  else if (bucket === '1to4h') at = started.plus({ hours: 4 });
  else if (bucket === 'all_day') at = started.setZone(tz).startOf('day').plus({ days: 1 });
  else return { at: null, unknown: bucket === '4to72h' };
  if (at > now) at = now;
  return { at: at < started ? started : at, unknown: false };
}

/** Чип по настоящей длительности; «Весь день» сохраняется, пока приступ не длиннее суток. */
export function bucketFor(started: DateTime, ended: DateTime, chosen: DurationBucket | null): DurationBucket {
  const h = ended.diff(started).as('hours');
  if (chosen === 'all_day' && h <= 24) return 'all_day';
  return h <= 1 ? 'lt1h' : h <= 4 ? '1to4h' : '4to72h';
}

/** Последняя локальная дата боли; null, пока приступ идёт. Конец в полночь — предыдущий день. */
export function lastDate(started: DateTime, e: End, tz: string): string | null {
  if (!e.at && !e.unknown) return null;
  const first = started.setZone(tz).toISODate()!;
  const last = e.at && !e.unknown ? e.at.minus(1).setZone(tz).toISODate()! : first;
  return last > first ? last : first;
}

/** Локальные даты приступа до today включительно; день начала входит всегда. */
export function spanDays(a: Pick<Attack, 'local_date' | 'last_date'>, today: string): string[] {
  const first = DateTime.fromISO(a.local_date);
  const limit = a.last_date ?? first.plus({ days: ACTIVE_HOURS / 24 }).toISODate()!;
  const last = limit > today ? today : limit;
  const out = [a.local_date];
  for (let d = first.plus({ days: 1 }); d.toISODate()! <= last; d = d.plus({ days: 1 })) out.push(d.toISODate()!);
  return out;
}
