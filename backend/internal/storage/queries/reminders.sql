-- name: LockDueReminders :many
-- Берёт напоминания, которые пора отправить. Вызывать внутри транзакции: SKIP LOCKED позволяет
-- запускать несколько воркеров без дублей. Заблокировавшим бота не пишем.
SELECT r.* FROM reminders r
JOIN users u ON u.id = r.user_id
WHERE r.enabled AND r.next_fire_at <= @now AND u.bot_blocked_at IS NULL
ORDER BY r.next_fire_at
LIMIT @batch_size
FOR UPDATE OF r SKIP LOCKED;

-- name: LogReminderSend :exec
-- Одно срабатывание — одна строка журнала.
INSERT INTO reminder_sends (reminder_id, user_id, fire_at) VALUES (@reminder_id, @user_id, @fire_at)
ON CONFLICT (reminder_id, fire_at) DO NOTHING;

-- name: PendingSends :many
SELECT s.id, s.fire_at, sqlc.embed(r) FROM reminder_sends s
JOIN reminders r ON r.id = s.reminder_id
WHERE s.status = 'pending'
ORDER BY s.fire_at, s.id
LIMIT @batch_size;

-- name: ClaimSend :execrows
-- Перед обращением к Bot API. 0 строк — срабатывание уже взял другой воркер.
UPDATE reminder_sends SET status = 'sending', attempts = attempts + 1, updated_at = now()
WHERE id = @id AND status = 'pending';

-- name: DropUserSends :exec
-- Пользователь заблокировал бота: остальные его сообщения из журнала не отправляются.
UPDATE reminder_sends SET status = 'blocked', updated_at = now() WHERE user_id = @user_id AND status = 'pending';

-- name: FinishSend :exec
UPDATE reminder_sends SET status = @status, updated_at = now() WHERE id = @id;

-- name: MarkReminderSent :exec
UPDATE reminders SET last_sent_at = @sent_at::timestamptz, updated_at = now() WHERE id = @id;

-- name: CleanupReminderSends :exec
DELETE FROM reminder_sends WHERE fire_at < @before AND status NOT IN ('pending');

-- name: CleanupOneShotReminders :exec
-- Сработавшие и отменённые разовые напоминания.
DELETE FROM reminders WHERE local_time IS NULL AND NOT enabled AND next_fire_at < @before;

-- name: AdvanceReminder :exec
-- Следующий запуск регулярного напоминания.
UPDATE reminders SET next_fire_at = @next_fire_at, updated_at = now() WHERE id = @id;

-- name: DisableReminder :exec
UPDATE reminders SET enabled = false, updated_at = now() WHERE id = @id;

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

-- name: MoveIntakeFollowup :execrows
-- Время приёма исправили: вопрос «помогло?», который ещё не задан, переносится.
UPDATE reminders SET next_fire_at = @next_fire_at, updated_at = now()
WHERE med_intake_id = @med_intake_id AND kind = 'med_followup' AND enabled;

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

-- name: MoveAttackCheck :execrows
-- Человек отметил, что болит: вопрос «Как голова?» отсчитывается от этой отметки.
UPDATE reminders SET next_fire_at = @next_fire_at, updated_at = now()
WHERE attack_id = @attack_id AND kind = 'attack_check' AND enabled;
