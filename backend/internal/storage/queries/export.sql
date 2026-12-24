-- name: FirstEntryDate :one
-- Первый день, о котором дневник что-то знает: с него начинаются таблицы полной выгрузки.
SELECT coalesce(least(
    (SELECT min(a.local_date) FROM attacks a WHERE a.user_id = @user_id),
    (SELECT min(d.local_date) FROM day_logs d WHERE d.user_id = @user_id),
    (SELECT min(i.local_date) FROM med_intakes i WHERE i.user_id = @user_id)
), @today::date)::date;

-- name: ExportUser :one
-- Всё, что хранится о пользователе, строками таблиц. Новую таблицу с данными пользователя добавляем
-- сюда: полноту списка проверяет TestExportCoversEveryTable. Ключи ссылок врачу не выгружаются.
SELECT jsonb_build_object(
    'users', (SELECT jsonb_agg(to_jsonb(t)) FROM users t WHERE t.id = @user_id),
    'medications', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM medications t WHERE t.user_id = @user_id),
    'attacks', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM attacks t WHERE t.user_id = @user_id),
    'attack_readings', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM attack_readings t
                        JOIN attacks a ON a.id = t.attack_id WHERE a.user_id = @user_id),
    'attack_triggers', (SELECT jsonb_agg(to_jsonb(t) || jsonb_build_object('title', g.title) ORDER BY t.attack_id, t.trigger_id)
                        FROM attack_triggers t JOIN attacks a ON a.id = t.attack_id
                        JOIN triggers g ON g.id = t.trigger_id WHERE a.user_id = @user_id),
    'triggers', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM triggers t WHERE t.user_id = @user_id),
    'med_intakes', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM med_intakes t WHERE t.user_id = @user_id),
    'day_logs', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.local_date) FROM day_logs t WHERE t.user_id = @user_id),
    'cycle_starts', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.local_date) FROM cycle_starts t WHERE t.user_id = @user_id),
    'midas_results', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM midas_results t WHERE t.user_id = @user_id),
    'doctor_visits', (SELECT jsonb_agg(to_jsonb(t)) FROM doctor_visits t WHERE t.user_id = @user_id),
    'visit_questions', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM visit_questions t WHERE t.user_id = @user_id),
    'doctor_links', (SELECT jsonb_agg(to_jsonb(t) - 'token_salt' - 'token_hash' ORDER BY t.id)
                     FROM doctor_links t WHERE t.user_id = @user_id),
    'reminders', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM reminders t WHERE t.user_id = @user_id),
    'reminder_sends', (SELECT jsonb_agg(to_jsonb(t) ORDER BY t.id) FROM reminder_sends t WHERE t.user_id = @user_id)
)::jsonb;
