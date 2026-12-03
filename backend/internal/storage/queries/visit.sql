-- name: GetDoctorVisit :one
SELECT * FROM doctor_visits WHERE user_id = @user_id;

-- name: UpsertDoctorVisit :one
INSERT INTO doctor_visits (user_id, visit_at, tz)
VALUES (@user_id, @visit_at, @tz)
ON CONFLICT (user_id) DO UPDATE
SET visit_at = EXCLUDED.visit_at, tz = EXCLUDED.tz, updated_at = now()
RETURNING *;

-- name: DeleteDoctorVisit :exec
DELETE FROM doctor_visits WHERE user_id = @user_id;

-- name: ListVisitQuestions :many
SELECT * FROM visit_questions WHERE user_id = @user_id ORDER BY id;

-- name: ListOpenVisitQuestions :many
-- Вопросы, которые ещё не заданы: попадают в отчёт.
SELECT * FROM visit_questions WHERE user_id = @user_id AND NOT done ORDER BY id;

-- name: CreateVisitQuestion :one
-- Не больше @max_count вопросов: при превышении строка не вставляется (pgx.ErrNoRows).
INSERT INTO visit_questions (user_id, text)
SELECT @user_id, @text
WHERE (SELECT count(*) FROM visit_questions WHERE user_id = @user_id) < @max_count::bigint
RETURNING *;

-- name: SetVisitQuestionDone :one
UPDATE visit_questions SET done = @done
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: DeleteVisitQuestion :execrows
DELETE FROM visit_questions WHERE id = @id AND user_id = @user_id;

-- name: DeleteDoneVisitQuestions :exec
DELETE FROM visit_questions WHERE user_id = @user_id AND done;
