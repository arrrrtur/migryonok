-- name: CycleStarts :many
-- Дни начала месячных в [from_date, to_date] по возрастанию.
SELECT local_date FROM cycle_starts
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date
ORDER BY local_date;

-- name: AddCycleStart :exec
-- Повторная отметка того же дня ничего не меняет.
INSERT INTO cycle_starts (user_id, local_date) VALUES (@user_id, @local_date)
ON CONFLICT (user_id, local_date) DO NOTHING;

-- name: DeleteCycleStart :exec
DELETE FROM cycle_starts WHERE user_id = @user_id AND local_date = @local_date;
