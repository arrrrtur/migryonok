-- name: RevokeDoctorLinks :exec
-- Отзывает все действующие ссылки пользователя.
UPDATE doctor_links SET revoked_at = @now::timestamptz
WHERE user_id = @user_id AND revoked_at IS NULL;

-- name: CreateDoctorLink :one
INSERT INTO doctor_links (user_id, token_salt, token_hash, key_version, period, created_at, expires_at)
VALUES (@user_id, @token_salt, @token_hash, @key_version, @period, @created_at, @expires_at)
RETURNING *;

-- name: GetActiveDoctorLink :one
SELECT * FROM doctor_links
WHERE user_id = @user_id AND revoked_at IS NULL AND expires_at > @now
ORDER BY id DESC
LIMIT 1;

-- name: GetDoctorLinkByHash :one
-- Публичная страница врача: только действующая ссылка.
SELECT * FROM doctor_links
WHERE token_hash = @token_hash AND revoked_at IS NULL AND expires_at > @now;
