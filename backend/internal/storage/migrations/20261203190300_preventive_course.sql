-- +goose Up
-- Курс профилактики: даты начала и окончания (локальные, без времени) для «было — стало».
ALTER TABLE medications
    ADD COLUMN course_started_on date,
    ADD COLUMN course_ended_on date,
    ADD CONSTRAINT medications_course_check CHECK (
        course_ended_on IS NULL OR (course_started_on IS NOT NULL AND course_ended_on >= course_started_on));

-- Напоминание профилактики «раз в N дней» (уколы). interval_days IS NULL — прежний режим по days_mask.
-- Источник правды: local_time + tz + interval_days + due_on (дата ближайшего приёма);
-- last_dose_on — дата последнего приёма для текста и формы. next_fire_at по-прежнему кэш.
ALTER TABLE reminders
    ADD COLUMN interval_days smallint CHECK (interval_days BETWEEN 2 AND 366),
    ADD COLUMN last_dose_on date,
    ADD COLUMN due_on date,
    ADD CONSTRAINT reminders_interval_check CHECK ((interval_days IS NULL) = (due_on IS NULL));

-- +goose Down
ALTER TABLE reminders
    DROP CONSTRAINT reminders_interval_check,
    DROP COLUMN due_on,
    DROP COLUMN last_dose_on,
    DROP COLUMN interval_days;
ALTER TABLE medications
    DROP CONSTRAINT medications_course_check,
    DROP COLUMN course_ended_on,
    DROP COLUMN course_started_on;
