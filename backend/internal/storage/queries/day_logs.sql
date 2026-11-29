-- name: DayLogs :many
SELECT local_date, had_headache FROM day_logs
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date;

-- name: UpsertDayLog :exec
INSERT INTO day_logs (user_id, local_date, had_headache)
VALUES (@user_id, @local_date, @had_headache)
ON CONFLICT (user_id, local_date) DO UPDATE
SET had_headache = EXCLUDED.had_headache, updated_at = now();
