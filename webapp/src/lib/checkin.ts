// Ответы вечернего чек-ина о сне и стрессе. Пороги совпадают с backend (diary.SleepBucketOf).
import { t } from '../i18n/ru';

export type SleepBucket = 'lt6' | '6to8' | 'gt8';

export function sleepBucket(hours: number): SleepBucket {
  if (hours < 6) return 'lt6';
  if (hours > 8) return 'gt8';
  return '6to8';
}

/** «Сон: 6–8 ч · Стресс: низкий»; null, если в чек-ине на них не отвечали. */
export function dayFactorsText(d: { sleep_hours?: number | null; stress?: number | null }): string | null {
  const parts: string[] = [];
  if (d.sleep_hours != null) parts.push(`${t.checkin.sleep}: ${t.checkin.sleepBuckets[sleepBucket(d.sleep_hours)]}`);
  const stress = d.stress != null ? t.checkin.stressLevels[d.stress] : undefined;
  if (stress) parts.push(`${t.checkin.stress}: ${stress}`);
  return parts.length ? parts.join(' · ') : null;
}
