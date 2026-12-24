-- name: CreateReading :execrows
INSERT INTO attack_readings (attack_id, at, local_date, intensity, client_id)
VALUES (@attack_id, @at, @local_date, @intensity, sqlc.narg('client_id'))
ON CONFLICT (attack_id, client_id) WHERE client_id IS NOT NULL DO NOTHING;

-- name: ReadingExists :one
SELECT EXISTS (SELECT 1 FROM attack_readings WHERE attack_id = @attack_id AND client_id = @client_id);

-- name: LastReadingBefore :one
SELECT * FROM attack_readings WHERE attack_id = @attack_id AND at <= @at ORDER BY at DESC, id DESC LIMIT 1;

-- name: ReplaceReading :exec
UPDATE attack_readings SET intensity = @intensity, client_id = coalesce(sqlc.narg('client_id'), client_id) WHERE id = @id;

-- name: MoveFirstReading :exec
-- Начало приступа исправили: первый замер двигается вместе с ним.
UPDATE attack_readings SET at = @new_start, local_date = @local_date WHERE attack_id = @attack_id AND at = @old_start;

-- name: SetPeak :exec
-- Силу поправили в форме: замеры с прежним максимумом получают новое значение, более сильные ограничиваются им.
UPDATE attack_readings
SET intensity = CASE WHEN intensity = @prev::smallint THEN @peak::smallint ELSE least(intensity, @peak::smallint) END
WHERE attack_id = @attack_id;

-- name: RefreshPeak :exec
-- Сила приступа — максимум замеров от начала до конца. Без замеров в этих границах не меняется.
UPDATE attacks a
SET intensity = coalesce((
    SELECT max(r.intensity) FROM attack_readings r
    WHERE r.attack_id = a.id AND r.at >= a.started_at AND (a.ended_at IS NULL OR a.end_unknown OR r.at <= a.ended_at)
), a.intensity)::smallint
WHERE a.id = @id;

-- name: ListReadings :many
-- Замеры в границах приступа: после конца они не показываются, но и не удаляются.
SELECT r.attack_id, r.at, r.intensity FROM attack_readings r JOIN attacks a ON a.id = r.attack_id
WHERE r.attack_id = ANY(@attack_ids::bigint[]) AND r.at >= a.started_at
  AND (a.ended_at IS NULL OR a.end_unknown OR r.at <= a.ended_at)
ORDER BY r.at, r.id;

-- name: LastReading :one
SELECT * FROM attack_readings WHERE attack_id = @attack_id ORDER BY at DESC, id DESC LIMIT 1;
