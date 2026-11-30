-- name: ListMedications :many
SELECT * FROM medications WHERE user_id = @user_id ORDER BY archived, created_at, id;

-- name: GetMedication :one
SELECT * FROM medications WHERE id = @id AND user_id = @user_id;

-- name: CreateMedication :one
INSERT INTO medications (user_id, name, class, default_dose, monthly_limit_days)
VALUES (@user_id, @name, @class, @default_dose, sqlc.narg('monthly_limit_days'))
RETURNING *;

-- name: UpdateMedication :one
UPDATE medications
SET name = @name, class = @class, default_dose = @default_dose,
    monthly_limit_days = sqlc.narg('monthly_limit_days'), archived = @archived
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: MedicationDays :many
-- Число разных локальных дней приёма каждого лекарства в диапазоне дат.
SELECT medication_id, count(DISTINCT local_date)::int AS days
FROM med_intakes
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date
GROUP BY medication_id;

-- name: MedicationLastTaken :many
SELECT medication_id, max(taken_at)::timestamptz AS last_taken_at
FROM med_intakes WHERE user_id = @user_id
GROUP BY medication_id;
