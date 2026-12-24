// Создано из структур backend/internal/httpapi: make api-types. Не править руками.

export interface Me {
  id: number;
  first_name: string;
  tz: string;
  onboarded: boolean;
  device_tz?: string;
  tz_mismatch: boolean;
  write_access: boolean;
  track_cycle: boolean;
  consent_needed: boolean;
}

export interface OnboardingInput {
  tz: string;
  checkin_time: string;
  write_access: boolean;
  medications: MedicationInput[];
  consent_version: number | null;
}

export interface Medication {
  id: number;
  name: string;
  dose: string;
  kind: string;
  monthly_limit_days: number | null;
  archived: boolean;
  days_this_month: number;
  last_taken_at: string | null;
  reminder: MedReminder | null;
  course_started_on: string | null;
  course_ended_on: string | null;
}

export interface MedReminder {
  enabled: boolean;
  local_time: string;
  interval_days: number | null;
  last_dose_on: string | null;
  next_dose_on: string | null;
}

export interface MedicationInput {
  name: string | null;
  dose: string | null;
  kind: string | null;
  monthly_limit_days: number | null;
  archived: boolean | null;
  course_started_on: string | null;
  course_ended_on: string | null;
}

export interface MedReminderInput {
  enabled: boolean;
  local_time: string;
  interval_days: number | null;
  last_dose_on: string | null;
}

export interface Trigger {
  id: number;
  title: string;
  code: string | null;
}

export interface Attack {
  id: number;
  started_at: string;
  ended_at: string | null;
  end_unknown: boolean;
  last_date: string | null;
  local_date: string;
  tz: string;
  duration_bucket: string | null;
  intensity: number;
  readings: Reading[];
  seen_at: string;
  zones: Zone[];
  side_pattern: string | null;
  radiates: string[];
  character: string[];
  symptoms: string[];
  impact: string | null;
  aura_types: string[];
  aura_duration: string | null;
  aura_timing: string | null;
  trigger_ids: number[];
  note: string;
  quiet_mode_used: boolean;
  intakes: Intake[];
}

export interface Reading {
  at: string;
  intensity: number;
}

export interface Zone {
  id: string;
  level: number;
}

export interface Intake {
  id: number;
  attack_id: number | null;
  medication_id: number;
  medication_name: string;
  dose: string;
  qty: number;
  taken_at: string;
  relief: string | null;
}

export interface AttackInput {
  started_at: string | null;
  ended_at: string | null;
  duration_bucket: string | null;
  intensity: number | null;
  zones: Zone[] | null;
  side_pattern: string | null;
  radiates: string[] | null;
  character: string[] | null;
  symptoms: string[] | null;
  impact: string | null;
  aura_types: string[] | null;
  aura_duration: string | null;
  aura_timing: string | null;
  trigger_ids: number[] | null;
  note: string | null;
  quiet_mode_used: boolean | null;
  intakes: IntakeInput[];
  client_id: string | null;
  end: boolean;
  end_dismissed: boolean | null;
}

export interface IntakeInput {
  medication_id: number;
  qty: number | null;
  taken_at: string | null;
  client_id: string | null;
}

export interface ReadingInput {
  intensity: number | null;
  at: string | null;
  client_id: string | null;
}

export interface Today {
  streak: number;
  best_streak_month: number;
  week: WeekDay[];
  pill_days: {
    count: number;
    limit: number;
    warning: PillWarning | null;
  };
  last_attack: Attack | null;
  active_attack: Attack | null;
  unfinished_attack: Attack | null;
  pressure: Record<string, never> | null;
}

export interface WeekDay {
  date: string;
  max_intensity: number | null;
  had_pain: boolean;
  pain_free: boolean;
}

export interface PillWarning {
  kind: string;
  days: number;
  limit: number;
}

export interface CalendarMonth {
  month: string;
  days: CalendarDay[];
  summary: MonthSummary;
}

export interface CalendarDay {
  date: string;
  max_intensity: number | null;
  had_med: boolean;
  pain_free: boolean;
  had_pain: boolean;
  cycle_start: boolean;
  attacks: Attack[];
  sleep_hours?: number;
  stress?: number;
}

export interface MonthSummary {
  pain_days: number;
  avg_intensity: number | null;
  med_days: number;
  warning: PillWarning | null;
  days?: number;
  filled_days?: number;
}

export interface Insights {
  comparison: Comparison | null;
  months: InsightMonth[];
  attacks: number;
  day_parts: DayParts;
  top_triggers: TriggerCount[];
  effectiveness: Effect[];
  chronic_hint: boolean;
  cycle?: CycleShare;
  courses: Course[];
}

export interface Comparison {
  cur: Span;
  prev: Span;
  reliable: boolean;
}

export interface Span {
  from: string;
  to: string;
  days: number;
  filled_days: number;
  pain_days: number;
}

export interface InsightMonth {
  month: string;
  days: number;
  filled_days: number;
  full: boolean;
  pain_days: number;
  med_days: number;
  attacks: number;
  avg_intensity: number | null;
  avg_duration_min: number | null;
}

export interface DayParts {
  morning: number;
  day: number;
  evening: number;
  night: number;
}

export interface TriggerCount {
  title: string;
  count: number;
}

export interface Effect {
  medication: string;
  helped: number;
  partial: number;
  total: number;
}

export interface CycleShare {
  in_window: number;
  attacks: number;
  starts: number;
}

export interface Course {
  medication_id: number;
  medication: string;
  started_on: string;
  ended_on: string | null;
  course_days: number;
  before_per_month: number | null;
  after_per_month: number;
  change_pct: number | null;
  bars: CourseBar[];
  months_to_review: number;
}

export interface CourseBar {
  start: string;
  label: string;
  pain_days: number;
  avg_intensity: number | null;
  on_course: boolean;
  partial: boolean;
}

export interface DoctorReport {
  period: string;
  from: string;
  to: string;
  days: number;
  filled_days: number;
  pain_days: number;
  pain_days_per_month: number | null;
  med_days: number;
  attacks_count: number;
  avg_intensity: number | null;
  calendar: ReportDay[];
  months: ReportMonth[];
  medicines: ReportMed[];
  top_triggers: TriggerCount[];
  prep: Prep;
  recent_attacks: Attack[];
}

export interface ReportDay {
  date: string;
  state: string;
  intensity: number | null;
}

export interface ReportMonth {
  month: string;
  pain_days: number;
  med_days: number;
}

export interface ReportMed {
  medication: string;
  days: number;
  intakes: number;
  helped: number;
  partial: number;
  answered: number;
}

export interface Prep {
  midas: PrepMidas | null;
  visit_at: string | null;
  questions: string[];
}

export interface PrepMidas {
  score: number;
  date: string;
}

export interface ReminderSettings {
  tz: string;
  daily_checkin: Daily;
  weekly_summary: Toggle;
  med_followup: Toggle;
  pressure: Toggle;
  checkin_factors: Toggle;
  next_checkin_at: string | null;
}

export interface Daily {
  enabled: boolean;
  local_time: string;
  days_mask: number;
}

export interface Toggle {
  enabled: boolean;
}

export interface ReminderPatch {
  daily_checkin: {
    enabled: boolean | null;
    local_time: string | null;
    days_mask: number | null;
  } | null;
  weekly_summary: Toggle | null;
  med_followup: Toggle | null;
  pressure: Toggle | null;
  checkin_factors: Toggle | null;
}

export interface MidasState {
  results: Midas[];
  due: boolean;
  hint: {
    pain_days: number;
    impact_days: number;
    from: string;
    to: string;
  };
}

export interface Midas {
  id: number;
  answers: number[];
  score: number;
  taken_at: string;
  local_date: string;
}

export interface VisitState {
  visit: VisitAt | null;
  reminder_at: string | null;
  questions: Question[];
}

export interface VisitAt {
  visit_at: string;
  tz: string;
}

export interface Question {
  id: number;
  text: string;
  done: boolean;
}

export interface DoctorLinkState {
  link: Link | null;
}

export interface Link {
  url: string;
  period: string;
  expires_at: string;
}

export interface ErrorReport {
  name: string;
  message: string;
  screen: string;
  version: string;
  stack: string[];
}
