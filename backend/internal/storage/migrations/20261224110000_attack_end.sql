-- +goose Up
-- Конец приступа и дни боли. Приступ идёт, пока ended_at IS NULL AND NOT end_unknown.
-- end_unknown — точный конец неизвестен: приступ вытеснен новым, открыт больше 72 часов или
-- пользователь выбрал «4–72 ч» без конца. last_date — последняя локальная дата боли, считает Go
-- (diary.LastDate); NULL, пока приступ идёт. Старая версия приложения работает с этой схемой.
ALTER TABLE attacks
    ADD COLUMN end_unknown boolean NOT NULL DEFAULT false,
    ADD COLUMN last_date date;

-- Чип «4–72 ч» писал верхнюю границу: это не конец. ended_at не удаляем.
UPDATE attacks SET end_unknown = true
WHERE duration_bucket = '4to72h' AND ended_at = started_at + interval '72 hours';

-- Из нескольких открытых идёт только последний и только если он моложе 72 часов.
UPDATE attacks a SET end_unknown = true, duration_bucket = NULL
WHERE a.ended_at IS NULL
  AND (a.started_at < now() - interval '72 hours'
       OR EXISTS (SELECT 1 FROM attacks b
                  WHERE b.user_id = a.user_id AND b.ended_at IS NULL
                    AND (b.started_at, b.id) > (a.started_at, a.id)));

-- Закрытые кнопкой «Закончился», ботом и тихим режимом хранили чип «Идёт сейчас».
UPDATE attacks
SET duration_bucket = CASE
        WHEN ended_at - started_at <= interval '1 hour' THEN 'lt1h'
        WHEN ended_at - started_at <= interval '4 hours' THEN '1to4h'
        ELSE '4to72h' END
WHERE ended_at IS NOT NULL AND (duration_bucket IS NULL OR duration_bucket = 'ongoing');

-- Последний день боли. Имя зоны, которого Postgres не знает, трактуем как UTC (как и Go).
-- «Весь день» с концом ровно через сутки — один день. Конец в полночь — предыдущий день.
UPDATE attacks a
SET last_date = greatest(a.local_date, CASE
        WHEN a.end_unknown THEN (SELECT max(i.local_date) FROM med_intakes i WHERE i.attack_id = a.id)
        WHEN a.duration_bucket = 'all_day' AND a.ended_at = a.started_at + interval '24 hours' THEN a.local_date
        ELSE ((a.ended_at - interval '1 microsecond') AT TIME ZONE coalesce(z.name, 'UTC'))::date END)
FROM attacks x LEFT JOIN pg_timezone_names z ON z.name = x.tz
WHERE x.id = a.id AND (a.ended_at IS NOT NULL OR a.end_unknown);

-- Дни приступа [first_date, last_date] — одно место для всех запросов по дням. У идущего приступа
-- last_date — предел в 72 часа, до сегодняшнего дня его обрезает Go (diary.SpanDays).
-- +goose StatementBegin
CREATE VIEW attack_spans AS
SELECT id AS attack_id, user_id, local_date AS first_date,
       (CASE WHEN ended_at IS NULL AND NOT end_unknown THEN local_date + 3
             ELSE greatest(local_date, last_date) END)::date AS last_date
FROM attacks;
-- +goose StatementEnd

-- +goose Down
DROP VIEW attack_spans;
ALTER TABLE attacks DROP COLUMN end_unknown, DROP COLUMN last_date;
