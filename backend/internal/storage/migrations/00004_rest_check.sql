-- +goose Up
-- «Лягу полежать, напомни через час» из тихого режима — разовое напоминание к приступу.
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'custom'));
ALTER TABLE reminders DROP CONSTRAINT reminders_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check') OR local_time IS NOT NULL);
ALTER TABLE reminders ADD CONSTRAINT reminders_rest_attack_check
    CHECK (kind <> 'rest_check' OR attack_id IS NOT NULL);

-- +goose Down
DELETE FROM reminders WHERE kind = 'rest_check';
ALTER TABLE reminders DROP CONSTRAINT reminders_rest_attack_check;
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_check CHECK (kind = 'med_followup' OR local_time IS NOT NULL);
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check
    CHECK (kind IN ('daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'custom'));
