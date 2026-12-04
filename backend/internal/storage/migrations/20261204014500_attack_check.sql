-- +goose Up
-- «Прошло 2 часа. Как голова?» после записи приступа в чате бота — разовое напоминание к приступу.
-- Только расширяем ограничения: старые виды напоминаний и данные не меняются.
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'visit_prep',
    'attack_check', 'custom'));
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check', 'visit_prep', 'attack_check') OR local_time IS NOT NULL);
ALTER TABLE reminders ADD CONSTRAINT reminders_attack_check_attack
    CHECK (kind <> 'attack_check' OR attack_id IS NOT NULL);

-- +goose Down
DELETE FROM reminders WHERE kind = 'attack_check';
ALTER TABLE reminders DROP CONSTRAINT reminders_attack_check_attack;
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check', 'visit_prep') OR local_time IS NOT NULL);
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'visit_prep', 'custom'));
