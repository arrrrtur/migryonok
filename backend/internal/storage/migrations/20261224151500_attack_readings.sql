-- +goose Up
-- Замеры боли в приступе. attacks.intensity — максимум замеров от начала до конца приступа, его
-- пересчитывает пакет journal. intensity_log больше не пишется: колонка нужна версии 0.7.0.
CREATE TABLE attack_readings (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attack_id  bigint      NOT NULL REFERENCES attacks ON DELETE CASCADE,
    at         timestamptz NOT NULL,
    local_date date        NOT NULL,
    intensity  smallint    NOT NULL CHECK (intensity BETWEEN 0 AND 10),
    client_id  uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attack_readings_attack_at_idx ON attack_readings (attack_id, at);
CREATE UNIQUE INDEX attack_readings_client_id_idx ON attack_readings (attack_id, client_id) WHERE client_id IS NOT NULL;

-- Журнал силы хранил новые значения. С какой силы приступ начался, у таких строк неизвестно.
-- Имя зоны, которого Postgres не знает, трактуем как UTC (как и Go).
INSERT INTO attack_readings (attack_id, at, local_date, intensity)
SELECT a.id, p.at, (p.at AT TIME ZONE coalesce(z.name, 'UTC'))::date, p.intensity
FROM attacks a
CROSS JOIN LATERAL jsonb_to_recordset(a.intensity_log) AS p(at timestamptz, intensity smallint)
LEFT JOIN pg_timezone_names z ON z.name = a.tz
WHERE p.intensity BETWEEN 0 AND 10;

INSERT INTO attack_readings (attack_id, at, local_date, intensity)
SELECT a.id, a.started_at, a.local_date, a.intensity FROM attacks a
WHERE NOT EXISTS (SELECT 1 FROM attack_readings r WHERE r.attack_id = a.id);

UPDATE attacks a SET intensity = m.peak
FROM (SELECT r.attack_id, max(r.intensity) AS peak
      FROM attack_readings r JOIN attacks x ON x.id = r.attack_id
      WHERE r.at >= x.started_at AND (x.ended_at IS NULL OR x.end_unknown OR r.at <= x.ended_at)
      GROUP BY r.attack_id) m
WHERE m.attack_id = a.id AND m.peak > a.intensity;

-- seen_at — последняя отметка, что болит (начало, замер, приём, «Ещё болит»): от неё считаются 72 часа.
-- NULL — отмечено только начало. end_dismissed — на вопрос о конце ответили «Не помню».
ALTER TABLE attacks
    ADD COLUMN seen_at timestamptz,
    ADD COLUMN end_dismissed boolean NOT NULL DEFAULT false;

UPDATE attacks a SET seen_at = m.at
FROM (SELECT attack_id, max(at) AS at FROM (
          SELECT attack_id, at FROM attack_readings
          UNION ALL SELECT attack_id, taken_at FROM med_intakes WHERE attack_id IS NOT NULL) e
      GROUP BY attack_id) m
WHERE m.attack_id = a.id AND a.ended_at IS NULL AND NOT a.end_unknown AND m.at > a.started_at;

-- Идёт не больше одного приступа. Лишних после 0.7.0 быть не должно, но индекс не создался бы.
UPDATE attacks a
SET end_unknown = true, duration_bucket = NULL,
    last_date = greatest(a.local_date, (SELECT max(i.local_date) FROM med_intakes i WHERE i.attack_id = a.id))
WHERE a.ended_at IS NULL AND NOT a.end_unknown
  AND EXISTS (SELECT 1 FROM attacks b
              WHERE b.user_id = a.user_id AND b.ended_at IS NULL AND NOT b.end_unknown
                AND (b.started_at, b.id) > (a.started_at, a.id));
CREATE UNIQUE INDEX attacks_one_ongoing_idx ON attacks (user_id) WHERE ended_at IS NULL AND NOT end_unknown;

-- Предел идущего приступа — трое суток после последней отметки. seen_at берём в UTC с запасом в день:
-- до сегодняшнего дня по часам пользователя период обрезает Go (diary.SpanDays).
-- +goose StatementBegin
CREATE OR REPLACE VIEW attack_spans AS
SELECT id AS attack_id, user_id, local_date AS first_date,
       (CASE WHEN ended_at IS NULL AND NOT end_unknown
             THEN greatest(local_date + 3, (seen_at AT TIME ZONE 'UTC')::date + 4)
             ELSE greatest(local_date, last_date) END)::date AS last_date
FROM attacks;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE VIEW attack_spans AS
SELECT id AS attack_id, user_id, local_date AS first_date,
       (CASE WHEN ended_at IS NULL AND NOT end_unknown THEN local_date + 3
             ELSE greatest(local_date, last_date) END)::date AS last_date
FROM attacks;
-- +goose StatementEnd
DROP INDEX attacks_one_ongoing_idx;
ALTER TABLE attacks DROP COLUMN seen_at, DROP COLUMN end_dismissed;
DROP TABLE attack_readings;
