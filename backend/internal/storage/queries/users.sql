-- name: UpsertUser :one
-- Вызывается при каждом открытии Mini App: обновляет профиль из initData.
-- Таймзону здесь не трогаем: её смена идёт через подтверждение пользователя.
INSERT INTO users (id, first_name, username, locale, tz)
VALUES (@id, @first_name, sqlc.narg('username'), @locale, @tz)
ON CONFLICT (id) DO UPDATE
SET first_name = EXCLUDED.first_name,
    username   = EXCLUDED.username,
    locale     = EXCLUDED.locale,
    updated_at = now()
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: SetUserTimezone :exec
UPDATE users SET tz = @tz, updated_at = now() WHERE id = @id;

-- name: SetUserWriteAccess :exec
UPDATE users
SET write_access = @write_access, updated_at = now(),
    bot_blocked_at = CASE WHEN @write_access THEN NULL ELSE bot_blocked_at END
WHERE id = @id;

-- name: SetUserOnboarded :exec
UPDATE users SET onboarded = true, updated_at = now() WHERE id = @id;

-- name: DeleteUser :exec
-- Каскадно удаляет приступы, приёмы, аптечку, свои триггеры, дневные записи и напоминания.
DELETE FROM users WHERE id = @id;

-- name: SetUserNotify :exec
UPDATE users SET notify_med_followup = @notify_med_followup, notify_pressure = @notify_pressure, updated_at = now()
WHERE id = @id;

-- name: SetUserCheckinFactors :exec
UPDATE users SET notify_checkin_factors = @notify_checkin_factors, updated_at = now() WHERE id = @id;

-- name: SetUserMissedAskedThrough :exec
UPDATE users SET missed_asked_through = @missed_asked_through::date, updated_at = now() WHERE id = @id;

-- name: SetUserTrackCycle :exec
UPDATE users SET track_cycle = @track_cycle, updated_at = now() WHERE id = @id;

-- name: LockUser :exec
-- Последовательные ответы одного пользователя из чата: двойное нажатие не создаёт дублей.
SELECT id FROM users WHERE id = @id FOR UPDATE;

-- name: SetBotBlocked :exec
UPDATE users SET bot_blocked_at = @blocked_at::timestamptz, updated_at = now() WHERE id = @id;

-- name: ClearBotBlocked :execrows
-- Пользователь вернулся в чат: бот снова может писать.
UPDATE users SET bot_blocked_at = NULL, write_access = true, updated_at = now()
WHERE id = @id AND bot_blocked_at IS NOT NULL;

-- name: SetUserConsent :exec
-- Согласие со старым текстом не заменяет согласия с новым.
UPDATE users SET consent_version = @version::smallint, consent_at = @at::timestamptz, updated_at = now()
WHERE id = @id AND coalesce(consent_version, 0) < @version::smallint;

-- name: SetCheckinTimeOffered :exec
UPDATE users SET checkin_time_offered_on = @offered_on::date, updated_at = now() WHERE id = @id;
