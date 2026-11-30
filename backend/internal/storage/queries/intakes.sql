-- name: CreateIntake :one
INSERT INTO med_intakes (user_id, medication_id, attack_id, taken_at, tz, local_date, dose, qty)
SELECT @user_id, m.id, sqlc.narg('attack_id'), @taken_at, @tz, @local_date, m.default_dose, @qty
FROM medications m WHERE m.id = @medication_id AND m.user_id = @user_id
RETURNING *;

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
UPDATE med_intakes SET qty = @qty, relief = sqlc.narg('relief') WHERE id = @id AND user_id = @user_id;

-- name: DeleteIntake :execrows
DELETE FROM med_intakes WHERE id = @id AND user_id = @user_id;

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
