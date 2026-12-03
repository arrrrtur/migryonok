-- name: LockDueReminders :many
-- Берёт напоминания, которые пора отправить. Вызывать внутри транзакции:
-- SKIP LOCKED позволяет запускать несколько воркеров без дублей.
SELECT * FROM reminders
WHERE enabled AND next_fire_at <= @now
ORDER BY next_fire_at
LIMIT @batch_size
FOR UPDATE SKIP LOCKED;

-- name: AdvanceReminder :exec
-- После отправки (или пропуска из-за опоздания) записывает следующий запуск.
UPDATE reminders
SET next_fire_at = @next_fire_at,
    last_sent_at = COALESCE(sqlc.narg('last_sent_at'), last_sent_at),
    updated_at   = now()
WHERE id = @id;

-- name: DisableReminder :exec
UPDATE reminders SET enabled = false, updated_at = now() WHERE id = @id;

-- name: DisableUserReminders :exec
-- Пользователь заблокировал бота (403): выключаем все напоминания.
UPDATE reminders SET enabled = false, updated_at = now() WHERE user_id = @user_id;

-- name: ListUserRecurringReminders :many
SELECT * FROM reminders
WHERE user_id = @user_id AND kind <> 'med_followup'
ORDER BY id;

-- name: CreateReminder :one
INSERT INTO reminders (user_id, kind, local_time, days_mask, tz, medication_id, med_intake_id, next_fire_at,
                       interval_days, last_dose_on, due_on)
VALUES (@user_id, @kind, @local_time, @days_mask, @tz, sqlc.narg('medication_id'), sqlc.narg('med_intake_id'), @next_fire_at,
        sqlc.narg('interval_days'), sqlc.narg('last_dose_on'), sqlc.narg('due_on'))
RETURNING *;

-- name: RetimeReminder :exec
-- Смена таймзоны или времени: пересчитанный next_fire_at приходит из Go.
UPDATE reminders
SET tz = @tz, next_fire_at = @next_fire_at, updated_at = now()
WHERE id = @id;

-- name: GetUserReminder :one
SELECT * FROM reminders WHERE user_id = @user_id AND kind = @kind ORDER BY id LIMIT 1;

-- name: GetMedicationReminder :one
SELECT * FROM reminders
WHERE user_id = @user_id AND kind = 'preventive_med' AND medication_id = @medication_id;

-- name: LockMedicationReminder :one
-- Ответ на напоминание об уколе: блокируем строку до конца транзакции.
SELECT * FROM reminders
WHERE user_id = @user_id AND kind = 'preventive_med' AND medication_id = @medication_id
FOR UPDATE;

-- name: SetReminderDose :exec
-- Отмечен приём или перенос «раз в N дней»: новые даты и next_fire_at из reminders.NextFor.
UPDATE reminders
SET last_dose_on = sqlc.narg('last_dose_on'), due_on = @due_on, next_fire_at = @next_fire_at, updated_at = now()
WHERE id = @id;

-- name: ListMedicationReminders :many
SELECT * FROM reminders WHERE user_id = @user_id AND kind = 'preventive_med';

-- name: UpdateReminderSchedule :one
-- Новое время, маска или вкл/выкл: next_fire_at пересчитан в Go через reminders.NextFireAt.
UPDATE reminders
SET local_time = @local_time, days_mask = @days_mask, tz = @tz, next_fire_at = @next_fire_at,
    enabled = @enabled, interval_days = sqlc.narg('interval_days'), last_dose_on = sqlc.narg('last_dose_on'),
    due_on = sqlc.narg('due_on'), updated_at = now()
WHERE id = @id
RETURNING *;

-- name: CreateOneShotReminder :one
-- Разовое напоминание («помогло?», «напомни через час»): local_time не нужен.
INSERT INTO reminders (user_id, kind, days_mask, tz, med_intake_id, attack_id, next_fire_at)
VALUES (@user_id, @kind, 0, @tz, sqlc.narg('med_intake_id'), sqlc.narg('attack_id'), @next_fire_at)
RETURNING *;

-- name: DisableIntakeFollowup :exec
UPDATE reminders SET enabled = false, updated_at = now()
WHERE med_intake_id = @med_intake_id AND kind = 'med_followup';

-- name: DisableUserRemindersOfKind :exec
-- Например, выключить напоминание перед приёмом при смене или удалении даты.
UPDATE reminders SET enabled = false, updated_at = now()
WHERE user_id = @user_id AND kind = @kind AND enabled;

-- name: GetEnabledUserReminder :one
SELECT * FROM reminders
WHERE user_id = @user_id AND kind = @kind AND enabled
ORDER BY id DESC
LIMIT 1;
