-- name: CreateMidasResult :one
INSERT INTO midas_results (user_id, answers, score, taken_at, tz, local_date)
VALUES (@user_id, @answers, @score, @taken_at, @tz, @local_date)
RETURNING *;

-- name: ListMidasResults :many
-- История результатов, новые первыми.
SELECT * FROM midas_results
WHERE user_id = @user_id
ORDER BY taken_at DESC, id DESC
LIMIT @max_rows;
