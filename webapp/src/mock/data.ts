// Моковые данные из макета docs/design/mockups.html: 10 приступов в ноябре 2026
// (3, 4, 9, 12, 16, 17, 21, 24, 27, 28) с силой 6, 3, 7, 4, 8, 5, 3, 6, 7, 4,
// аптечка и несколько приступов в сентябре–октябре для экрана «Динамика».
import type { Character, DurationBucket, Medication, Relief, Trigger, ZoneId } from '../api/types';

export const MOCK_TZ = 'Europe/Moscow';
/** «Сегодня» в моковом режиме: 29 ноября 2026, 18:40 по Москве, как на макете. */
export const MOCK_NOW = '2026-11-29T18:40:00+03:00';

export const mockMedications: Medication[] = [
  { id: 1, name: 'Суматриптан', dose: '50 мг', kind: 'triptan', monthly_limit_days: 10, archived: false, days_this_month: 0, last_taken_at: null, reminder: null },
  { id: 2, name: 'Ибупрофен', dose: '400 мг', kind: 'nsaid', monthly_limit_days: 15, archived: false, days_this_month: 0, last_taken_at: null, reminder: null },
  { id: 3, name: 'Парацетамол', dose: '500 мг', kind: 'analgesic', monthly_limit_days: 15, archived: false, days_this_month: 0, last_taken_at: null, reminder: null },
  { id: 4, name: 'Магний B6', dose: '1 таб.', kind: 'preventive', monthly_limit_days: null, archived: false, days_this_month: 0, last_taken_at: null, reminder: { enabled: true, local_time: '09:00' } },
  // Укол раз в 28 дней с курсом с 1 октября: карточка «было — стало» в «Динамике».
  {
    id: 5, name: 'Эренумаб', dose: '140 мг', kind: 'preventive', monthly_limit_days: null, archived: false,
    days_this_month: 0, last_taken_at: null, course_started_on: '2026-10-01', course_ended_on: null,
    reminder: { enabled: true, local_time: '10:00', interval_days: 28, last_dose_on: '2026-11-12', next_dose_on: '2026-12-10' },
  },
];

export const mockTriggers: Trigger[] = [
  { id: 1, code: 'sleep', title: 'Недосып' },
  { id: 2, code: 'stress', title: 'Стресс' },
  { id: 3, code: 'screen', title: 'Экран' },
  { id: 4, code: 'hunger', title: 'Пропуск еды' },
  { id: 5, code: 'alcohol', title: 'Алкоголь' },
  { id: 6, code: 'caffeine', title: 'Кофе' },
  { id: 7, code: 'weather', title: 'Погода' },
  { id: 8, code: 'menstruation', title: 'Цикл' },
  { id: 9, code: 'stuffy', title: 'Духота' },
];

export interface SeedAttack {
  date: string;
  start: string;
  minutes: number;
  bucket: DurationBucket;
  intensity: number;
  zones: [ZoneId, 1 | 2][];
  character: Character[];
  triggers: number[];
  med?: { id: number; at: string; relief: Relief | null };
  note?: string;
}

const temples: [ZoneId, 1 | 2][] = [['temple_l', 2], ['temple_r', 1]];
const forehead: [ZoneId, 1 | 2][] = [['fore_c', 2]];
const occiput: [ZoneId, 1 | 2][] = [['occ_l', 1], ['occ_r', 2]];

export const novemberAttacks: SeedAttack[] = [
  { date: '2026-11-03', start: '14:00', minutes: 180, bucket: '1to4h', intensity: 6, zones: occiput, character: ['pressing'], triggers: [2], med: { id: 2, at: '14:20', relief: 'full' } },
  { date: '2026-11-04', start: '10:30', minutes: 60, bucket: 'lt1h', intensity: 3, zones: forehead, character: ['dull'], triggers: [1] },
  { date: '2026-11-09', start: '09:00', minutes: 360, bucket: '4to72h', intensity: 7, zones: temples, character: ['pulsating'], triggers: [7], med: { id: 1, at: '09:30', relief: 'full' } },
  { date: '2026-11-12', start: '13:00', minutes: 120, bucket: '1to4h', intensity: 4, zones: forehead, character: ['pressing'], triggers: [4], med: { id: 2, at: '13:15', relief: 'full' } },
  { date: '2026-11-16', start: '08:00', minutes: 540, bucket: '4to72h', intensity: 8, zones: [['temple_l', 2], ['eye_l', 1]], character: ['pulsating'], triggers: [1, 5], med: { id: 1, at: '08:40', relief: 'full' } },
  { date: '2026-11-17', start: '19:00', minutes: 120, bucket: '1to4h', intensity: 5, zones: occiput, character: ['dull'], triggers: [1] },
  { date: '2026-11-21', start: '16:00', minutes: 60, bucket: 'lt1h', intensity: 3, zones: forehead, character: ['squeezing'], triggers: [3] },
  { date: '2026-11-24', start: '11:00', minutes: 240, bucket: '1to4h', intensity: 6, zones: temples, character: ['pulsating'], triggers: [2], med: { id: 2, at: '11:30', relief: 'partial' } },
  { date: '2026-11-27', start: '16:10', minutes: 320, bucket: '4to72h', intensity: 7, zones: [['temple_l', 2], ['fore_l', 1], ['eye_l', 1]], character: ['pulsating'], triggers: [1, 3], med: { id: 1, at: '16:30', relief: 'full' }, note: 'Сидел до трёх ночи над проектом' },
  { date: '2026-11-28', start: '12:00', minutes: 120, bucket: '1to4h', intensity: 4, zones: forehead, character: ['pressing'], triggers: [7], med: { id: 3, at: '12:20', relief: 'none' } },
];

/** Приступы июля–августа (до курса эренумаба): чаще, чем осенью. До 25-го, чтобы не попасть в окно «3 месяца». */
export function summerAttacks(): SeedAttack[] {
  const days: Record<string, number[]> = {
    '2026-07': [1, 2, 4, 6, 7, 9, 11, 13, 14, 16, 18, 20, 22, 24],
    '2026-08': [1, 2, 3, 5, 7, 8, 10, 12, 13, 15, 17, 19, 21, 23, 25],
  };
  return Object.entries(days).flatMap(([month, list]) =>
    list.map((d, i) => ({
      date: `${month}-${String(d).padStart(2, '0')}`,
      start: '14:00',
      minutes: 180,
      bucket: '1to4h' as const,
      intensity: 5 + (i % 3),
      zones: i % 2 ? temples : forehead,
      character: ['pulsating' as const],
      triggers: [1 + (i % 3)],
    })),
  );
}

/** Приступы сентября–октября: детерминированный набор для графиков динамики. */
export function earlierAttacks(): SeedAttack[] {
  const out: SeedAttack[] = [];
  const days = [2, 3, 6, 9, 10, 13, 15, 17, 20, 22, 24, 27, 29];
  const levels = [6, 5, 7, 4, 6, 8, 5, 6, 7, 4, 6, 5, 7];
  const trig = [[1], [2], [3, 1], [7], [2], [1, 5], [4], [2, 3], [1], [7], [2], [3], [1, 2]];
  for (const [mi, month] of ['2026-09', '2026-10'].entries()) {
    days.forEach((d, i) => {
      if ((d + mi) % 5 === 0) return;
      const intensity = Math.max(2, levels[i] - mi);
      const withMed = intensity >= 6;
      out.push({
        date: `${month}-${String(d).padStart(2, '0')}`,
        start: '15:00',
        minutes: 60 * (1 + (i % 4)),
        bucket: i % 4 === 0 ? 'lt1h' : '1to4h',
        intensity,
        zones: i % 2 ? temples : forehead,
        character: [i % 2 ? 'pulsating' : 'pressing'],
        triggers: trig[i],
        med: withMed ? { id: i % 3 === 0 ? 1 : 2, at: '15:30', relief: i % 5 === 0 ? 'partial' : 'full' } : undefined,
      });
    });
  }
  return out;
}

/** Ответы вечернего чек-ина «Не болела» со сном и стрессом (часы — середина интервала, стресс 1–3). */
export const mockDayFactors = new Map<string, { sleep_hours?: number; stress?: number }>([
  ['2026-11-25', { sleep_hours: 7, stress: 2 }],
  ['2026-11-26', { sleep_hours: 5, stress: 3 }],
  ['2026-11-29', { sleep_hours: 7, stress: 1 }],
]);
/** Дни «без боли» из чек-ина; остальные прошедшие дни без приступов — «нет записи». */
export const mockPainFreeDays = new Set([
  ...Array.from({ length: 31 }, (_, i) => `2026-10-${String(i + 1).padStart(2, '0')}`),
  '2026-11-01', '2026-11-02', '2026-11-05', '2026-11-06', '2026-11-10', '2026-11-11', '2026-11-13',
  '2026-11-18', '2026-11-19', '2026-11-20', '2026-11-22', '2026-11-23', ...mockDayFactors.keys(),
]);
