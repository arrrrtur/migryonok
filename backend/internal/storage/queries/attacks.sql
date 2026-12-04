-- name: CreateAttack :one
-- С client_id, который у пользователя уже есть, строка не вставляется и запрос возвращает
-- pgx.ErrNoRows: приступ уже создан прошлой попыткой (GetAttackByClientID).
INSERT INTO attacks (
    user_id, started_at, ended_at, tz, local_date, intensity, duration_bucket, zones, side_pattern,
    radiates, character, symptoms, note, intensity_log, quiet_mode_used, impact, aura_types, aura_duration,
    aura_timing, client_id
) VALUES (
    @user_id, @started_at, sqlc.narg('ended_at'), @tz, @local_date, @intensity, sqlc.narg('duration_bucket'),
    @zones, sqlc.narg('side_pattern'), @radiates, @character, @symptoms, @note, @intensity_log, @quiet_mode_used,
    sqlc.narg('impact'), @aura_types, sqlc.narg('aura_duration'), sqlc.narg('aura_timing'), sqlc.narg('client_id')
)
ON CONFLICT (user_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetAttackByClientID :one
SELECT * FROM attacks WHERE user_id = @user_id AND client_id = @client_id;

-- name: GetAttack :one
SELECT * FROM attacks WHERE id = @id AND user_id = @user_id;

-- name: UpdateAttack :one
-- Полная запись полей: слияние частичного PATCH делается в Go.
UPDATE attacks
SET started_at = @started_at, ended_at = sqlc.narg('ended_at'), local_date = @local_date,
    intensity = @intensity, duration_bucket = sqlc.narg('duration_bucket'), zones = @zones,
    side_pattern = sqlc.narg('side_pattern'), radiates = @radiates, character = @character,
    symptoms = @symptoms, note = @note, intensity_log = @intensity_log,
    quiet_mode_used = @quiet_mode_used, impact = sqlc.narg('impact'), aura_types = @aura_types,
    aura_duration = sqlc.narg('aura_duration'), aura_timing = sqlc.narg('aura_timing'), updated_at = now()
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: DeleteAttack :execrows
-- Связи с триггерами и приёмы лекарств из приступа удаляются каскадом.
DELETE FROM attacks WHERE id = @id AND user_id = @user_id;

-- name: ListAttacksByDates :many
SELECT * FROM attacks
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date
ORDER BY started_at;

-- name: LastAttack :one
SELECT * FROM attacks WHERE user_id = @user_id ORDER BY started_at DESC LIMIT 1;

-- name: ListAttackTriggers :many
SELECT attack_id, trigger_id FROM attack_triggers WHERE attack_id = ANY(@attack_ids::bigint[]);

-- name: ClearAttackTriggers :exec
DELETE FROM attack_triggers WHERE attack_id = @attack_id;

-- name: AddAttackTriggers :exec
-- Только системные триггеры и свои триггеры пользователя.
INSERT INTO attack_triggers (attack_id, trigger_id)
SELECT @attack_id, t.id FROM triggers t
WHERE t.id = ANY(@trigger_ids::bigint[]) AND (t.user_id IS NULL OR t.user_id = @user_id::bigint)
ON CONFLICT DO NOTHING;

-- name: EndAttackIfOngoing :execrows
-- Закрывает приступ из чата бота («Прошло»); уже закрытый не трогает.
UPDATE attacks SET ended_at = @ended_at, updated_at = now()
WHERE id = @id AND user_id = @user_id AND ended_at IS NULL;

-- name: ActiveAttack :one
-- Идущий приступ для главной: не закрыт и начат не раньше @since (72 ч назад).
SELECT * FROM attacks
WHERE user_id = @user_id AND ended_at IS NULL AND started_at >= @since
ORDER BY started_at DESC LIMIT 1;

-- name: PainDays :many
-- Даты и сила приступов за период: для серий, недели и итогов.
SELECT local_date, intensity FROM attacks
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date;

-- name: StatAttacks :many
-- Приступы периода с названиями триггеров: для статистики и отчёта.
SELECT a.id, a.local_date, a.intensity,
       coalesce(array_agg(t.title ORDER BY t.sort, t.title) FILTER (WHERE t.id IS NOT NULL), '{}')::text[] AS triggers
FROM attacks a
LEFT JOIN attack_triggers at ON at.attack_id = a.id
LEFT JOIN triggers t ON t.id = at.trigger_id
WHERE a.user_id = @user_id AND a.local_date BETWEEN @from_date AND @to_date
GROUP BY a.id
ORDER BY a.started_at;

-- name: FirstAttackDate :one
SELECT coalesce(min(local_date), current_date)::date FROM attacks WHERE user_id = @user_id;

-- name: CountImpactDays :one
-- Дни, когда боль мешала делам («с трудом» или «не мог(ла)»): подсказка в опроснике MIDAS.
SELECT count(DISTINCT local_date)::bigint FROM attacks
WHERE user_id = @user_id AND local_date BETWEEN @from_date AND @to_date
  AND impact IN ('reduced', 'bedridden');

-- name: AttackByStart :one
-- Приступ из чата бота с этим началом: повторное нажатие силы не создаёт второй.
SELECT * FROM attacks
WHERE user_id = @user_id AND started_at = @started_at
ORDER BY id LIMIT 1;
