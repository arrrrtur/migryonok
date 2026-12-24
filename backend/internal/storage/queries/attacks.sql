-- name: CreateAttack :one
-- С client_id, который у пользователя уже есть, строка не вставляется и запрос возвращает
-- pgx.ErrNoRows: приступ уже создан прошлой попыткой (GetAttackByClientID).
INSERT INTO attacks (
    user_id, started_at, ended_at, tz, local_date, intensity, duration_bucket, zones, side_pattern,
    radiates, character, symptoms, note, quiet_mode_used, impact, aura_types, aura_duration,
    aura_timing, client_id, end_unknown, last_date
) VALUES (
    @user_id, @started_at, sqlc.narg('ended_at'), @tz, @local_date, @intensity, sqlc.narg('duration_bucket'),
    @zones, sqlc.narg('side_pattern'), @radiates, @character, @symptoms, @note, @quiet_mode_used,
    sqlc.narg('impact'), @aura_types, sqlc.narg('aura_duration'), sqlc.narg('aura_timing'), sqlc.narg('client_id'),
    @end_unknown, sqlc.narg('last_date')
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
    symptoms = @symptoms, note = @note,
    quiet_mode_used = @quiet_mode_used, impact = sqlc.narg('impact'), aura_types = @aura_types,
    aura_duration = sqlc.narg('aura_duration'), aura_timing = sqlc.narg('aura_timing'),
    end_unknown = @end_unknown, last_date = sqlc.narg('last_date'), end_dismissed = @end_dismissed, updated_at = now()
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: DeleteAttack :execrows
-- Связи с триггерами и приёмы лекарств из приступа удаляются каскадом.
DELETE FROM attacks WHERE id = @id AND user_id = @user_id;

-- name: ListAttacksByDates :many
-- Приступы, хотя бы один день которых попадает в период, с последним днём боли.
SELECT sqlc.embed(a), s.last_date AS span_end FROM attacks a
JOIN attack_spans s ON s.attack_id = a.id
WHERE a.user_id = @user_id AND s.first_date <= @to_date AND s.last_date >= @from_date::date
ORDER BY a.started_at;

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
-- Закрывает идущий приступ; уже закрытый не трогает.
UPDATE attacks SET ended_at = @ended_at, duration_bucket = @duration_bucket, last_date = @last_date, updated_at = now()
WHERE id = @id AND user_id = @user_id AND ended_at IS NULL AND NOT end_unknown;

-- name: ActiveAttack :one
-- Идущий приступ для главной: последняя отметка не раньше @since (72 ч назад).
SELECT * FROM attacks
WHERE user_id = @user_id AND ended_at IS NULL AND NOT end_unknown AND coalesce(seen_at, started_at) >= @since::timestamptz
ORDER BY started_at DESC LIMIT 1;

-- name: HasOtherOngoing :one
SELECT EXISTS (
    SELECT 1 FROM attacks
    WHERE user_id = @user_id AND id <> @id AND ended_at IS NULL AND NOT end_unknown
);

-- name: HasLaterOngoing :one
-- Идёт приступ, который начался позже @started_at: запись из очереди без сети его не вытесняет.
SELECT EXISTS (
    SELECT 1 FROM attacks
    WHERE user_id = @user_id AND ended_at IS NULL AND NOT end_unknown AND started_at > @started_at
);

-- name: ReleaseOngoing :exec
-- Новый приступ вытесняет идущий: когда тот закончился, неизвестно. Днями боли остаются день начала
-- и дни до последнего замера или приёма лекарства в нём.
UPDATE attacks a
SET end_unknown = true, duration_bucket = NULL, updated_at = now(),
    last_date = greatest(a.local_date, (SELECT max(i.local_date) FROM med_intakes i WHERE i.attack_id = a.id),
                         (SELECT max(r.local_date) FROM attack_readings r WHERE r.attack_id = a.id))
WHERE a.user_id = @user_id AND a.ended_at IS NULL AND NOT a.end_unknown;

-- name: ExpireOngoing :execrows
-- Приступ, в котором ничего не отмечали с момента раньше @before (72 ч назад), забыли закрыть.
UPDATE attacks a
SET end_unknown = true, duration_bucket = NULL, updated_at = now(),
    last_date = greatest(a.local_date, (SELECT max(i.local_date) FROM med_intakes i WHERE i.attack_id = a.id),
                         (SELECT max(r.local_date) FROM attack_readings r WHERE r.attack_id = a.id))
WHERE a.ended_at IS NULL AND NOT a.end_unknown AND coalesce(a.seen_at, a.started_at) < @before::timestamptz;

-- name: RefreshUnknownSpan :exec
-- Приёмы или замеры приступа с неизвестным концом изменились: пересчитать последний день боли.
UPDATE attacks a
SET last_date = greatest(a.local_date, (SELECT max(i.local_date) FROM med_intakes i WHERE i.attack_id = a.id),
                         (SELECT max(r.local_date) FROM attack_readings r WHERE r.attack_id = a.id))
WHERE a.id = @id AND a.end_unknown;

-- name: PainDays :many
-- Дни приступов [first_date, last_date] и сила: для серий, недели и итогов.
SELECT s.first_date, s.last_date, a.intensity FROM attacks a
JOIN attack_spans s ON s.attack_id = a.id
WHERE a.user_id = @user_id AND s.first_date <= @to_date AND s.last_date >= @from_date::date;

-- name: StatAttacks :many
-- Приступы периода с названиями триггеров, часом начала по часам пользователя и длительностью (null —
-- идёт или конец неизвестен): для статистики и отчёта.
SELECT a.id, s.first_date, s.last_date, a.intensity,
       extract(hour FROM a.started_at AT TIME ZONE a.tz)::int AS start_hour,
       a.started_at, a.ended_at,
       coalesce(array_agg(t.title ORDER BY t.sort, t.title) FILTER (WHERE t.id IS NOT NULL), '{}')::text[] AS triggers
FROM attacks a
JOIN attack_spans s ON s.attack_id = a.id
LEFT JOIN attack_triggers at ON at.attack_id = a.id
LEFT JOIN triggers t ON t.id = at.trigger_id
WHERE a.user_id = @user_id AND s.first_date <= @to_date AND s.last_date >= @from_date::date
GROUP BY a.id, s.first_date, s.last_date
ORDER BY a.started_at;

-- name: FirstAttackDate :one
-- Самая ранняя запись дневника: приступ или отметка дня.
SELECT coalesce(least(
    (SELECT min(a.local_date) FROM attacks a WHERE a.user_id = @user_id),
    (SELECT min(d.local_date) FROM day_logs d WHERE d.user_id = @user_id)
), current_date)::date;

-- name: ImpactSpans :many
-- Дни приступов, когда боль мешала делам («с трудом» или «не мог(ла)»): подсказка в опроснике MIDAS.
SELECT s.first_date, s.last_date FROM attacks a
JOIN attack_spans s ON s.attack_id = a.id
WHERE a.user_id = @user_id AND s.first_date <= @to_date AND s.last_date >= @from_date::date
  AND a.impact IN ('reduced', 'bedridden');

-- name: AttackByStart :one
-- Приступ из чата бота с этим началом: повторное нажатие силы не создаёт второй.
SELECT * FROM attacks
WHERE user_id = @user_id AND started_at = @started_at
ORDER BY id LIMIT 1;

-- name: UnfinishedAttack :one
-- Последний приступ, который закрылся без конца сам (забыли или вытеснил новый): главная спросит, когда
-- он прошёл. Если пользователь выбрал чип «4–72 ч», конец он не указал сознательно.
SELECT * FROM attacks
WHERE user_id = @user_id AND end_unknown AND NOT end_dismissed AND duration_bucket IS NULL AND started_at >= @since
ORDER BY started_at DESC LIMIT 1;

-- name: TouchAttack :exec
-- Отметка, что приступ ещё идёт: от неё считаются 72 часа.
UPDATE attacks SET seen_at = greatest(coalesce(seen_at, started_at), @at::timestamptz)
WHERE id = @id AND ended_at IS NULL AND NOT end_unknown;

-- name: SetAttackCard :one
-- Запоминает сообщение с карточкой приступа и возвращает прежнее: у него пора убрать кнопки.
UPDATE attacks a SET card_message_id = @message_id::bigint
FROM (SELECT o.id, o.card_message_id FROM attacks o WHERE o.id = @id FOR UPDATE) old
WHERE a.id = old.id
RETURNING old.card_message_id;
