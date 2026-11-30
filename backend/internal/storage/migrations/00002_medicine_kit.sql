-- +goose Up
-- Аптечка по макету: тип «НПВП» и лимит дней приёма в месяц у каждого лекарства.
ALTER TABLE medications DROP CONSTRAINT medications_class_check;
ALTER TABLE medications ADD CONSTRAINT medications_class_check
    CHECK (class IN ('analgesic', 'nsaid', 'triptan', 'preventive', 'other'));
ALTER TABLE medications ADD COLUMN monthly_limit_days smallint
    CHECK (monthly_limit_days IS NULL OR monthly_limit_days BETWEEN 1 AND 31);

UPDATE medications
SET monthly_limit_days = CASE class WHEN 'triptan' THEN 10 WHEN 'preventive' THEN NULL ELSE 15 END;

-- Итоги недели (вс 20:00) — регулярное напоминание, создаётся при онбординге.
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check
    CHECK (kind IN ('daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'custom'));

-- Не больше одного регулярного напоминания каждого вида (профилактика — одно на лекарство).
CREATE UNIQUE INDEX reminders_user_kind_idx ON reminders (user_id, kind)
    WHERE kind IN ('daily_checkin', 'weekly_summary');
CREATE UNIQUE INDEX reminders_user_med_idx ON reminders (user_id, medication_id)
    WHERE kind = 'preventive_med';

-- +goose Down
DROP INDEX reminders_user_med_idx;
DROP INDEX reminders_user_kind_idx;
DELETE FROM reminders WHERE kind = 'weekly_summary';
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check
    CHECK (kind IN ('daily_checkin', 'preventive_med', 'med_followup', 'custom'));
ALTER TABLE medications DROP COLUMN monthly_limit_days;
UPDATE medications SET class = 'analgesic' WHERE class = 'nsaid';
ALTER TABLE medications DROP CONSTRAINT medications_class_check;
ALTER TABLE medications ADD CONSTRAINT medications_class_check
    CHECK (class IN ('analgesic', 'triptan', 'preventive', 'other'));
