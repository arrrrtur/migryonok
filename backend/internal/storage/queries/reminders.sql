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
INSERT INTO reminders (user_id, kind, local_time, days_mask, tz, medication_id, med_intake_id, next_fire_at)
VALUES (@user_id, @kind, @local_time, @days_mask, @tz, sqlc.narg('medication_id'), sqlc.narg('med_intake_id'), @next_fire_at)
RETURNING *;

-- name: RetimeReminder :exec
-- Смена таймзоны или времени: пересчитанный next_fire_at приходит из Go.
UPDATE reminders
SET tz = @tz, next_fire_at = @next_fire_at, updated_at = now()
WHERE id = @id;
