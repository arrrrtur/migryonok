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
  /** Включено отслеживание цикла; по умолчанию выключено. */
  track_cycle: boolean;
  /** Согласия с текущим текстом о хранении данных ещё нет. */
  consent_needed: boolean;
}

export type MedKind = 'triptan' | 'combination' | 'nsaid' | 'analgesic' | 'other' | 'preventive';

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
  /** Напоминание для профилактики: каждый день или «раз в N дней». */
  reminder: MedReminder | null;
  /** Курс профилактики (YYYY-MM-DD); null — не указан / идёт. */
  course_started_on?: string | null;
  course_ended_on?: string | null;
}

export interface MedReminder {
  enabled: boolean;
  local_time: string;
  /** Режим «раз в N дней»; null — каждый день. */
  interval_days?: number | null;
  /** Последний и ближайший приём в режиме «раз в N дней». */
  last_dose_on?: string | null;
  next_dose_on?: string | null;
}

/** Тело PUT /medications/{id}/reminder. Без interval_days режим не меняется. */
export interface MedReminderInput {
  enabled: boolean;
  local_time: string;
  interval_days?: number | null;
  last_dose_on?: string;
}

export interface MedicationInput {
  name: string;
  dose?: string;
  kind: MedKind;
  monthly_limit_days?: number | null;
  archived?: boolean;
  course_started_on?: string | null;
  course_ended_on?: string | null;
}

export interface OnboardingInput {
  tz: string;
  checkin_time: string;
  write_access: boolean;
  medications: MedicationInput[];
  /** Версия текста, с которым согласился человек. */
  consent_version: number;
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
export type Symptom = 'nausea' | 'vomiting' | 'photophobia' | 'phonophobia' | 'worse_on_activity' | 'aura';
/** Как боль мешала делам: делал(а) всё, с трудом, не мог(ла). */
export type Impact = 'normal' | 'reduced' | 'bedridden';
export type AuraType = 'visual' | 'sensory' | 'speech';
export type AuraDuration = 'lt5m' | '5to60m' | 'gt60m';
/** Когда была аура относительно боли. */
export type AuraTiming = 'before' | 'during' | 'without';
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
  /** UUID приёма на клиенте: повтор запроса не создаёт второй приём. */
  client_id?: string;
}

/** Сила боли в момент at. */
export interface Reading {
  at: string;
  intensity: number;
}

export interface Attack {
  id: number;
  started_at: string;
  ended_at: string | null;
  /** Приступ не идёт, но точный конец неизвестен: ended_at показывать нельзя. */
  end_unknown: boolean;
  /** Последний день боли; null, пока приступ идёт. */
  last_date: string | null;
  local_date: string;
  tz: string;
  duration_bucket: DurationBucket | null;
  /** Максимум замеров. */
  intensity: number;
  /** Замеры боли по времени; первый — начало приступа. */
  readings: Reading[];
  /** Последняя отметка, что болит: начало, замер, приём, «Ещё болит» в чате. */
  seen_at: string;
  zones: Zone[];
  side_pattern: SidePattern | null;
  radiates: Radiate[];
  character: Character[];
  symptoms: Symptom[];
  impact: Impact | null;
  /** Подробности ауры; пусты, если аура не отмечена. */
  aura_types: AuraType[];
  aura_duration: AuraDuration | null;
  aura_timing: AuraTiming | null;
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
  impact?: Impact | null;
  aura_types?: AuraType[];
  aura_duration?: AuraDuration | null;
  aura_timing?: AuraTiming | null;
  trigger_ids?: number[];
  note?: string;
  quiet_mode_used?: boolean;
  /** UUID записи на клиенте: повтор с тем же client_id не создаёт второй приступ. */
  client_id?: string;
  intakes?: IntakeInput[];
}

export type AttackPatch = Partial<Omit<AttackInput, 'intakes'>> & {
  /** true — закончить приступ сейчас (ended_at = now). */
  end?: boolean;
  /** «Не помню» на вопрос, когда прошёл приступ: больше не спрашивать. */
  end_dismissed?: boolean;
};

export interface ReadingInput {
  intensity: number;
  /** По умолчанию сейчас. */
  at?: string;
  client_id: string;
}

/** Мягкое предупреждение о частоте обезболивающих. */
export interface PillWarning {
  kind: 'triptan' | 'analgesic';
  days: number;
  limit: number;
}

export interface Today {
  streak: number;
  best_streak_month: number;
  /** Пн–вс текущей недели. */
  week: { date: string; max_intensity: number | null; /** Была боль, в том числе без записанной силы. */ had_pain: boolean; /** Отмечено «не болела». */ pain_free?: boolean }[];
  /** warning — то же предупреждение, что в календаре за текущий месяц. */
  pill_days: { count: number; limit: number; warning?: PillWarning | null };
  last_attack: Attack | null;
  active_attack: Attack | null;
  /** Недавний приступ, который закрылся без конца: спросить, когда он прошёл. */
  unfinished_attack?: Attack | null;
  /** Прогноз давления; null — данных нет. */
  pressure: { from: number; to: number; when: string; matches: number; total: number } | null;
}

export interface CalendarDay {
  date: string;
  max_intensity: number | null;
  had_med: boolean;
  /** Был ответ «не болела» в чек-ине. */
  pain_free: boolean;
  /** В день была боль: приступ или ответ «болела» в чек-ине без приступа. */
  had_pain?: boolean;
  /** В этот день начались месячные (только при включённом отслеживании цикла). */
  cycle_start: boolean;
  attacks: Attack[];
  /** Сон прошлой ночью из вечернего чек-ина, часы (середина интервала: 5, 7 или 9). */
  sleep_hours?: number | null;
  /** Стресс из вечернего чек-ина: 1 — низкий, 2 — средний, 3 — высокий. */
  stress?: number | null;
}

export interface CalendarMonth {
  month: string;
  days: CalendarDay[];
  summary: {
    pain_days: number;
    avg_intensity: number | null;
    med_days: number;
    /** Самый строгий превышенный или близкий лимит; null — предупреждать не о чем. */
    warning: PillWarning | null;
  } & Partial<Fill>;
}

export type Period = '1m' | '3m' | '1y';

/** Отчёт врачу: те же числа, что в PDF и на странице по ссылке. */
export interface DoctorReport extends Fill {
  period: Period;
  /** Начало периода, но не раньше начала дневника. */
  from: string;
  to: string;
  pain_days: number;
  /** В среднем на месяц; null — дневник вёлся не дольше месяца. */
  pain_days_per_month: number | null;
  med_days: number;
  attacks_count: number;
  avg_intensity: number | null;
  /** По порядку от from до to. */
  calendar: { date: string; state: 'pain' | 'free' | 'none'; intensity: number | null }[];
  months: { month: string; pain_days: number; med_days: number }[];
  /** Обезболивающие без профилактики; answered — на сколько приёмов есть ответ «помогло?». */
  medicines: { medication: string; days: number; intakes: number; helped: number; partial: number; answered: number }[];
  top_triggers: { title: string; count: number }[];
  prep: { midas: { score: number; date: string } | null; visit_at: string | null; questions: string[] | null };
  /** Последние приступы периода, новые первыми. */
  recent_attacks: Attack[];
}

/** Сколько дней дневника заполнено: известно, была ли боль. */
export interface Fill {
  days: number;
  filled_days: number;
}

/** Итоги календарного месяца; у текущего и первого — только часть месяца в дневнике. */
export interface InsightMonth extends Fill {
  month: string;
  full: boolean;
  pain_days: number;
  med_days: number;
  attacks: number;
  avg_intensity: number | null;
  /** По приступам с известным концом, минуты. */
  avg_duration_min: number | null;
}

export interface InsightSpan extends Fill {
  from: string;
  to: string;
  pain_days: number;
}

/** Время начала приступа: утро 5–12, день 12–17, вечер 17–23, ночь 23–5. */
export type DayPart = 'morning' | 'day' | 'evening' | 'night';

/** Экран «Выводы». Приступы, триггеры, эффект лекарств и цикл — за последние 3 месяца. */
export interface Insights {
  /** Одинаковые числа двух соседних месяцев; null — сравнивать не с чем. */
  comparison: {
    cur: InsightSpan;
    prev: InsightSpan;
    /** В обоих отрезках заполнено не меньше двух третей дней. */
    reliable: boolean;
  } | null;
  /** До 12 месяцев по порядку, последний — текущий. */
  months: InsightMonth[];
  attacks: number;
  day_parts: { [K in DayPart]: number };
  top_triggers: { title: string; count: number }[];
  effectiveness: { medication: string; helped: number; partial: number; total: number }[];
  /** 15+ дней с болью три месяца подряд: мягкая подсказка обсудить с врачом. */
  chronic_hint: boolean;
  /** «Было — стало» по курсам профилактики. */
  courses?: Course[];
  /** Приступы около начала месячных; нет поля — отслеживание цикла выключено. */
  cycle?: CycleShare;
}

/** Сколько приступов периода пришлось на окно −2…+3 дня от начала месячных. */
export interface CycleShare {
  in_window: number;
  attacks: number;
  /** Отметки, чьё окно задевает период; 0 — просим отметить начало месячных. */
  starts: number;
}

export interface Course {
  medication_id: number;
  medication: string;
  started_on: string;
  ended_on: string | null;
  course_days: number;
  /** Дней с болью в месяц до курса; null — дневник до курса вёлся меньше месяца. */
  before_per_month: number | null;
  after_per_month: number;
  /** Изменение, %: отрицательное — дней с болью меньше. */
  change_pct: number | null;
  bars: { start: string; label: string; pain_days: number; avg_intensity: number | null; on_course: boolean; partial: boolean }[];
  /** Примерно месяцев до 3 месяцев курса; 0 — уже прошло. */
  months_to_review: number;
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
  /** Вопросы о сне и стрессе после «Не болела» в вечернем чек-ине. */
  checkin_factors: { enabled: boolean };
  /** Следующая отправка чек-ина в UTC (для подсказки), null если выключен. */
  next_checkin_at: string | null;
}

export type ReminderPatch = Partial<{
  daily_checkin: Partial<DailyReminder>;
  weekly_summary: { enabled: boolean };
  med_followup: { enabled: boolean };
  checkin_factors: { enabled: boolean };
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
  hint: {
    pain_days: number;
    /** Из них дней, когда боль мешала делам («с трудом» или «не мог(ла)» в записи). */
    impact_days: number;
    from: string;
    to: string;
  };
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
  /**
   * url — полный адрес или путь /d/<токен>, если сервер не знает свой адрес. Пустой — ключ сервера
   * сменился: ссылка работает, но показать её снова нельзя.
   */
  link: { url: string; period: Period; expires_at: string } | null;
}

/** Ошибка приложения без данных дневника: имя, очищенное сообщение, экран и места в коде. */
export interface ErrorReport {
  name: string;
  message: string;
  screen: string;
  version: string;
  stack: string[];
}
