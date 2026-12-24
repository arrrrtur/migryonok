-- name: DayLogs :many
SELECT local_date, had_headache, sleep_hours, stress FROM day_logs
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date;

-- name: UpsertDayLog :exec
INSERT INTO day_logs (user_id, local_date, had_headache)
VALUES (@user_id, @local_date, @had_headache)
ON CONFLICT (user_id, local_date) DO UPDATE
SET had_headache = EXCLUDED.had_headache, updated_at = now();

-- name: KnownDays :many
-- Дни, о которых что-то известно: приступ или ответ чек-ина. Для вопроса о пропущенных днях.
SELECT d::date AS local_date
FROM attack_spans s,
     generate_series(greatest(s.first_date, @from_date::date), least(s.last_date, @to_date::date), interval '1 day') AS d
WHERE s.user_id = @user_id::bigint AND s.first_date <= @to_date::date AND s.last_date >= @from_date::date
UNION
SELECT l.local_date FROM day_logs l
WHERE l.user_id = @user_id::bigint AND l.local_date BETWEEN @from_date::date AND @to_date::date;

-- name: FillPainFreeDays :execrows
-- «Все дни без боли»: одной командой и только за дни без данных — то, что пользователь
-- успел отметить сам (приступ или ответ), не перезаписывается.
INSERT INTO day_logs (user_id, local_date, had_headache)
SELECT @user_id::bigint, d::date, false
FROM generate_series(@from_date::date, @to_date::date, interval '1 day') AS d
WHERE NOT EXISTS (
    SELECT 1 FROM attack_spans s WHERE s.user_id = @user_id::bigint AND d::date BETWEEN s.first_date AND s.last_date)
ON CONFLICT (user_id, local_date) DO NOTHING;

-- name: SetDayLogSleep :execrows
UPDATE day_logs SET sleep_hours = @sleep_hours::float8, updated_at = now()
WHERE user_id = @user_id AND local_date = @local_date;

-- name: SetDayLogStress :execrows
UPDATE day_logs SET stress = @stress::smallint, updated_at = now()
WHERE user_id = @user_id AND local_date = @local_date;

-- name: MarkPainFree :execrows
-- «Не болело» из календаря: день без приступа становится днём без боли, в том числе поверх
-- ответа «болела». Сон и стресс дня сохраняются. 0 строк — в этот день есть приступ.
INSERT INTO day_logs (user_id, local_date, had_headache)
SELECT @user_id::bigint, @local_date::date, false
WHERE NOT EXISTS (
    SELECT 1 FROM attack_spans s
    WHERE s.user_id = @user_id::bigint AND @local_date::date BETWEEN s.first_date AND s.last_date
)
ON CONFLICT (user_id, local_date) DO UPDATE
SET had_headache = false, updated_at = now();

-- name: UnmarkPainFree :exec
-- «Снять отметку»: день снова без данных. Ответ «болела» не трогаем.
DELETE FROM day_logs
WHERE user_id = @user_id AND local_date = @local_date AND NOT had_headache;

-- name: AnswerCheckin :exec
-- Ответ на вечерний вопрос в чате. Время первого ответа не меняется, когда ответ исправляют.
INSERT INTO day_logs (user_id, local_date, had_headache, answered_at)
VALUES (@user_id, @local_date, @had_headache, @answered_at::timestamptz)
ON CONFLICT (user_id, local_date) DO UPDATE
SET had_headache = EXCLUDED.had_headache, updated_at = now(),
    answered_at = coalesce(day_logs.answered_at, EXCLUDED.answered_at);

-- name: CheckinAnswers :many
-- Последние ответы на вечерний вопрос: день вопроса и момент ответа.
SELECT local_date, answered_at::timestamptz AS answered_at FROM day_logs
WHERE user_id = @user_id AND answered_at IS NOT NULL
ORDER BY local_date DESC LIMIT 14;
