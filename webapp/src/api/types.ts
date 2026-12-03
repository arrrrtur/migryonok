// Контракт REST API /api/v1 (backend/internal/httpapi). Даты-моменты — ISO 8601 в UTC,
// локальные даты — YYYY-MM-DD в часовом поясе пользователя, время суток — HH:MM.

export interface Me {
  id: number;
  first_name: string;
  tz: string;
  onboarded: boolean;
  device_tz?: string;
  tz_mismatch: boolean;
  write_access: boolean;
}

export type MedKind = 'triptan' | 'nsaid' | 'analgesic' | 'other' | 'preventive';

export interface Medication {
  id: number;
  name: string;
  dose: string;
  kind: MedKind;
  /** Лимит дней в месяц; null — без лимита (профилактика). */
  monthly_limit_days: number | null;
  archived: boolean;
  /** Сколько разных дней в текущем месяце был приём. */
  days_this_month: number;
  /** Последний приём (для кнопки «Принял …» в тихом режиме). */
  last_taken_at: string | null;
  /** Ежедневное напоминание для профилактики. */
  reminder: { enabled: boolean; local_time: string } | null;
}

export interface MedicationInput {
  name: string;
  dose?: string;
  kind: MedKind;
  monthly_limit_days?: number | null;
  archived?: boolean;
}

export interface OnboardingInput {
  tz: string;
  checkin_time: string;
  write_access: boolean;
  medications: MedicationInput[];
}

export interface Trigger {
  id: number;
  title: string;
  /** Код системного триггера; null у своих. */
  code: string | null;
}

export type ZoneId =
  | 'crown' | 'fore_c' | 'fore_l' | 'fore_r' | 'bridge' | 'eye_l' | 'eye_r'
  | 'temple_l' | 'temple_r' | 'par_l' | 'par_r' | 'occ_l' | 'occ_r'
  | 'neck_l' | 'neck_r' | 'ear_l' | 'ear_r' | 'face_l' | 'face_r'
  | 'behind_ear_l' | 'behind_ear_r' | 'jaw_l' | 'jaw_r'
  | 'nape_l' | 'nape_r';

export interface Zone {
  id: ZoneId;
  /** 1 — болит, 2 — сильнее всего (эпицентр, не больше одной зоны). */
  level: 1 | 2;
}

export type DurationBucket = 'lt1h' | '1to4h' | '4to72h' | 'all_day' | 'ongoing';
export type SidePattern = 'always_same' | 'alternates' | 'switched';
export type Radiate = 'eye' | 'neck' | 'teeth';
export type Character = 'pulsating' | 'pressing' | 'squeezing' | 'stabbing' | 'dull';
export type Symptom = 'nausea' | 'photophobia' | 'phonophobia' | 'aura';
export type Relief = 'full' | 'partial' | 'none';

export interface Intake {
  id: number;
  attack_id: number | null;
  medication_id: number;
  medication_name: string;
  dose: string;
  qty: number;
  taken_at: string;
  relief: Relief | null;
}

export interface IntakeInput {
  medication_id: number;
  qty?: number;
  taken_at?: string;
}

export interface Attack {
  id: number;
  started_at: string;
  ended_at: string | null;
  local_date: string;
  tz: string;
  duration_bucket: DurationBucket | null;
  intensity: number;
  intensity_log: { at: string; intensity: number }[];
  zones: Zone[];
  side_pattern: SidePattern | null;
  radiates: Radiate[];
  character: Character[];
  symptoms: Symptom[];
  trigger_ids: number[];
  note: string;
  quiet_mode_used: boolean;
  intakes: Intake[];
}

export interface AttackInput {
  started_at?: string;
  ended_at?: string | null;
  duration_bucket?: DurationBucket | null;
  intensity: number;
  zones?: Zone[];
  side_pattern?: SidePattern | null;
  radiates?: Radiate[];
  character?: Character[];
  symptoms?: Symptom[];
  trigger_ids?: number[];
  note?: string;
  quiet_mode_used?: boolean;
  intakes?: IntakeInput[];
}

export type AttackPatch = Partial<Omit<AttackInput, 'intakes'>> & {
  /** true — закончить приступ сейчас (ended_at = now). */
  end?: boolean;
};

export interface Today {
  streak: number;
  best_streak_month: number;
  /** Пн–вс текущей недели. */
  week: { date: string; max_intensity: number | null }[];
  pill_days: { count: number; limit: number };
  last_attack: Attack | null;
  active_attack: Attack | null;
  /** Прогноз давления; null — данных нет. */
  pressure: { from: number; to: number; when: string; matches: number; total: number } | null;
}

export interface CalendarDay {
  date: string;
  max_intensity: number | null;
  had_med: boolean;
  /** Был ответ «не болела» в чек-ине. */
  pain_free: boolean;
  attacks: Attack[];
}

export interface CalendarMonth {
  month: string;
  days: CalendarDay[];
  summary: {
    pain_days: number;
    avg_intensity: number | null;
    med_days: number;
    /** Самый строгий превышенный или близкий лимит; null — предупреждать не о чем. */
    warning: { kind: 'triptan' | 'analgesic'; days: number; limit: number } | null;
  };
}

export type Period = '1m' | '3m' | '1y';

export interface Stats {
  period: Period;
  from: string;
  to: string;
  pain_days_per_month: number;
  pain_days_per_month_prev: number | null;
  avg_intensity: number | null;
  avg_intensity_prev: number | null;
  /** По неделям (1m, 3m) или по месяцам (1y). */
  bars: { start: string; label: string; pain_days: number; avg_intensity: number | null }[];
  bar_unit: 'week' | 'month';
  top_triggers: { title: string; count: number }[];
  effectiveness: { medication: string; helped: number; total: number }[];
  /** 15+ дней с болью три месяца подряд: мягкая подсказка обсудить с врачом. */
  chronic_hint: boolean;
}

export interface DailyReminder {
  enabled: boolean;
  local_time: string;
  /** Бит 0 — понедельник … бит 6 — воскресенье. */
  days_mask: number;
}

export interface ReminderSettings {
  tz: string;
  daily_checkin: DailyReminder;
  weekly_summary: { enabled: boolean };
  med_followup: { enabled: boolean };
  pressure: { enabled: boolean };
  /** Следующая отправка чек-ина в UTC (для подсказки), null если выключен. */
  next_checkin_at: string | null;
}

export type ReminderPatch = Partial<{
  daily_checkin: Partial<DailyReminder>;
  weekly_summary: { enabled: boolean };
  med_followup: { enabled: boolean };
  pressure: { enabled: boolean };
}>;

export interface MidasResult {
  id: number;
  /** Ответы на 5 вопросов: дни за последние 3 месяца. */
  answers: number[];
  /** Сумма ответов, без трактовок. */
  score: number;
  taken_at: string;
  local_date: string;
}

export interface MidasState {
  /** История, новые первыми. */
  results: MidasResult[];
  /** Пора предложить опросник: результатов нет или последнему 90+ дней. */
  due: boolean;
  /** Подсказка из дневника за последние 3 месяца. */
  hint: { pain_days: number; from: string; to: string };
}

export interface VisitQuestion {
  id: number;
  text: string;
  done: boolean;
}

export interface VisitState {
  /** Ближайший приём; null — дата не указана. */
  visit: { visit_at: string; tz: string } | null;
  /** Когда бот напомнит собрать отчёт (UTC); null — напоминания нет. */
  reminder_at: string | null;
  questions: VisitQuestion[];
}

export interface DoctorLinkState {
  /** url — полный адрес или путь /d/<токен>, если сервер не знает свой адрес. */
  link: { url: string; expires_at: string } | null;
}
