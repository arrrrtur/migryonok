-- name: ListTriggers :many
-- Системные и свои триггеры: сначала частые у пользователя за 90 дней, затем фиксированный порядок.
SELECT t.id, t.code, t.title, t.sort, count(a.id)::int AS uses
FROM triggers t
LEFT JOIN attack_triggers at ON at.trigger_id = t.id
LEFT JOIN attacks a ON a.id = at.attack_id AND a.user_id = @user_id AND a.started_at >= @since
WHERE NOT t.archived AND (t.user_id IS NULL OR t.user_id = @user_id)
GROUP BY t.id
ORDER BY uses DESC, t.sort, t.id;

-- name: FindUserTrigger :one
SELECT * FROM triggers WHERE user_id = @user_id AND lower(title) = lower(@title);

-- name: CreateUserTrigger :one
INSERT INTO triggers (user_id, title) VALUES (@user_id, @title) RETURNING *;

-- name: UnarchiveTrigger :exec
UPDATE triggers SET archived = false WHERE id = @id AND user_id = @user_id;
