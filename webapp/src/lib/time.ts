import { DateTime, Duration } from 'luxon';
import { t } from '../i18n/ru';

/** Момент «сейчас». В моковом режиме зафиксирован на дне из макета, чтобы скриншоты не плыли. */
let fixedNow: DateTime | null = null;

export function setFixedNow(iso: string | null) {
  fixedNow = iso ? DateTime.fromISO(iso, { setZone: true }) : null;
}

export const now = () => (fixedNow ?? DateTime.now()).toUTC();

/** Текущее время в зоне пользователя. */
export const nowIn = (tz: string) => now().setZone(tz);

/** Момент UTC (ISO) в зоне пользователя. */
export const inTz = (iso: string, tz: string) => DateTime.fromISO(iso, { zone: 'utc' }).setZone(tz);

/** Локальная дата YYYY-MM-DD момента в зоне tz. */
export const localDate = (iso: string, tz: string) => inTz(iso, tz).toISODate()!;

export const hhmm = (dt: DateTime) => dt.toFormat('HH:mm');

/** «2 ч 30 мин», «45 мин». */
export function formatDuration(ms: number): string {
  const d = Duration.fromMillis(Math.max(0, ms)).shiftTo('hours', 'minutes');
  const h = Math.floor(d.hours);
  const m = Math.floor(d.minutes);
  if (h === 0) return `${m} ${t.common.minutesShort}`;
  if (m === 0) return `${h} ${t.common.hoursShort}`;
  return `${h} ${t.common.hoursShort} ${m} ${t.common.minutesShort}`;
}

/** Смещение зоны в минутах на момент at. */
export const offsetMinutes = (tz: string, at = now()) => at.setZone(tz).offset;

/** «UTC+3», «UTC−5», «UTC+5:30». */
export function formatOffset(minutes: number): string {
  const sign = minutes < 0 ? '−' : '+';
  const a = Math.abs(minutes);
  const h = Math.floor(a / 60);
  const m = a % 60;
  return `UTC${sign}${h}${m ? ':' + String(m).padStart(2, '0') : ''}`;
}

/** «Москва (UTC+3)». Для неизвестных зон — последний сегмент IANA-имени. */
export function tzLabel(tz: string, at = now()): string {
  const name = t.tzNames[tz] ?? tz.split('/').pop()!.replace(/_/g, ' ');
  return `${name} (${formatOffset(offsetMinutes(tz, at))})`;
}

/** Список зон для выбора: русские названия + зона пользователя, по смещению. */
export function tzOptions(current: string, at = now()): { value: string; label: string }[] {
  const list = Object.keys(t.tzNames);
  if (!list.includes(current)) list.unshift(current);
  return list
    .map((tz) => ({ value: tz, label: tzLabel(tz, at), off: offsetMinutes(tz, at) }))
    .sort((a, b) => a.off - b.off || a.label.localeCompare(b.label, 'ru'))
    .map(({ value, label }) => ({ value, label }));
}

export interface UtcPreview {
  local: string;
  offset: string;
  utc: string;
  /** −1 — предыдущий день по UTC, +1 — следующий, 0 — тот же. */
  dayShift: -1 | 0 | 1;
}

/**
 * Живой расчёт «Придёт в 15:00 по вашему времени (UTC+3). Отправка в 12:00 UTC» для ближайшего
 * дня. Источник правды на сервере (reminders.NextFireAt); здесь только подсказка.
 */
export function utcPreview(localTime: string, tz: string, at = now()): UtcPreview {
  const [h, m] = localTime.split(':').map(Number);
  const local = at.setZone(tz).set({ hour: h, minute: m, second: 0, millisecond: 0 });
  const utc = local.toUTC();
  const dayShift = Math.sign(
    DateTime.fromISO(utc.toISODate()!).diff(DateTime.fromISO(local.toISODate()!), 'days').days,
  ) as -1 | 0 | 1;
  return {
    local: hhmm(local),
    offset: formatOffset(local.offset),
    utc: hhmm(utc),
    dayShift,
  };
}

/** «пт, 27 нояб.» */
export function shortDay(date: string): string {
  const d = DateTime.fromISO(date);
  return `${t.weekdaysShort[d.weekday - 1]}, ${d.day} ${t.monthsShort[d.month - 1]}.`;
}

/** «пт, 27 ноября» */
export function longDay(date: string): string {
  const d = DateTime.fromISO(date);
  return `${t.weekdaysShort[d.weekday - 1]}, ${d.day} ${t.monthsGen[d.month - 1]}`;
}

/** Понедельник недели, в которую попадает дата. */
export const weekStart = (date: DateTime) => date.startOf('week');

/** Момент UTC → значение поля datetime-local «на часах» в зоне tz. */
export const toLocalInput = (iso: string, tz: string) => inTz(iso, tz).toFormat("yyyy-MM-dd'T'HH:mm");

/** Значение поля datetime-local в зоне tz → момент UTC (ISO); null — поле пустое или неполное. */
export function fromLocalInput(value: string, tz: string): string | null {
  const dt = DateTime.fromISO(value, { zone: tz });
  return value && dt.isValid ? dt.toUTC().toISO({ suppressMilliseconds: true }) : null;
}

/** «10 декабря» */
export function dayMonth(date: string): string {
  const d = DateTime.fromISO(date);
  return `${d.day} ${t.monthsGen[d.month - 1]}`;
}
