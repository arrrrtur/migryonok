-- name: CreateIntake :one
-- С client_id, который у пользователя уже есть, строка не вставляется: pgx.ErrNoRows, приём —
-- GetIntakeByClientID. Тот же ответ, если лекарства нет в аптечке.
INSERT INTO med_intakes (user_id, medication_id, attack_id, taken_at, tz, local_date, dose, qty, client_id)
SELECT @user_id, m.id, sqlc.narg('attack_id'), @taken_at, @tz, @local_date, m.default_dose, @qty, sqlc.narg('client_id')
FROM medications m WHERE m.id = @medication_id AND m.user_id = @user_id
ON CONFLICT (user_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetIntakeByClientID :one
SELECT * FROM med_intakes WHERE user_id = @user_id AND client_id = @client_id;

-- name: RecentSameIntake :one
-- Приём того же лекарства в том же приступе, записанный за последнюю минуту: повторное нажатие кнопки в чате.
SELECT * FROM med_intakes
WHERE user_id = @user_id AND medication_id = @medication_id AND attack_id IS NOT DISTINCT FROM sqlc.narg('attack_id')
  AND local_date = @local_date AND created_at >= now() - interval '1 minute'
ORDER BY id DESC LIMIT 1;

-- name: ListIntakesByAttacks :many
SELECT i.*, m.name AS medication_name, m.class AS medication_kind
FROM med_intakes i JOIN medications m ON m.id = i.medication_id
WHERE i.attack_id = ANY(@attack_ids::bigint[])
ORDER BY i.taken_at;

-- name: GetIntake :one
SELECT i.*, m.name AS medication_name, m.class AS medication_kind
FROM med_intakes i JOIN medications m ON m.id = i.medication_id
WHERE i.id = @id AND i.user_id = @user_id;

-- name: UpdateIntake :exec
UPDATE med_intakes
SET qty = @qty, relief = sqlc.narg('relief'), taken_at = @taken_at, local_date = @local_date
WHERE id = @id AND user_id = @user_id;

-- name: SetIntakeRelief :execrows
UPDATE med_intakes SET relief = @relief WHERE id = @id AND user_id = @user_id;

-- name: DeleteIntake :one
DELETE FROM med_intakes WHERE id = @id AND user_id = @user_id RETURNING attack_id;

-- name: LastIntake :one
-- Последний приём обезболивающего: для кнопки «Принял …» в тихом режиме.
SELECT i.*, m.name AS medication_name, m.class AS medication_kind
FROM med_intakes i JOIN medications m ON m.id = i.medication_id
WHERE i.user_id = @user_id AND m.class <> 'preventive' AND NOT m.archived
ORDER BY i.taken_at DESC LIMIT 1;

-- name: IntakeDays :many
SELECT i.local_date, m.class AS kind
FROM med_intakes i JOIN medications m ON m.id = i.medication_id
WHERE i.user_id = @user_id AND i.local_date BETWEEN @from_date AND @to_date;

-- name: StatIntakes :many
SELECT i.local_date, m.name, i.dose, i.relief, m.class AS kind
FROM med_intakes i JOIN medications m ON m.id = i.medication_id
WHERE i.user_id = @user_id AND i.local_date BETWEEN @from_date AND @to_date;

-- name: ReportIntakes :many
-- Приёмы периода с названием лекарства и началом приступа: для таблицы врачу.
SELECT i.taken_at, i.tz, i.local_date, m.name, i.dose, i.qty, m.class AS kind, i.relief, a.started_at AS attack_started_at
FROM med_intakes i
JOIN medications m ON m.id = i.medication_id
LEFT JOIN attacks a ON a.id = i.attack_id
WHERE i.user_id = @user_id AND i.local_date BETWEEN @from_date AND @to_date
ORDER BY i.taken_at, i.id;
