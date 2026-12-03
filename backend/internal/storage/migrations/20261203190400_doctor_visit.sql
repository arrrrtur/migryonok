-- +goose Up
-- Подготовка к приёму у врача: MIDAS, дата приёма, вопросы, ссылка для врача.
-- Только новые таблицы и новое значение вида напоминания: старые данные и API не меняются.

-- Результаты опросника MIDAS: 5 ответов (дни за 3 месяца) и балл — их сумма,
-- посчитанная в Go (diary.MIDASScore).
CREATE TABLE midas_results (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    answers    smallint[]  NOT NULL CHECK (cardinality(answers) = 5 AND 0 <= ALL (answers) AND 92 >= ALL (answers)),
    score      smallint    NOT NULL CHECK (score BETWEEN 0 AND 460),
    taken_at   timestamptz NOT NULL,
    tz         text        NOT NULL,
    local_date date        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX midas_results_user_idx ON midas_results (user_id, taken_at DESC);

-- Ближайший приём: одна строка на пользователя.
CREATE TABLE doctor_visits (
    user_id    bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    visit_at   timestamptz NOT NULL,
    tz         text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE visit_questions (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text       text        NOT NULL CHECK (char_length(text) BETWEEN 1 AND 300),
    done       boolean     NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX visit_questions_user_idx ON visit_questions (user_id, id);

-- Ссылка для врача. Токена в БД нет: он равен HMAC(серверный ключ, token_salt), а для поиска
-- хранится sha256 токена. Утечка одной базы не даёт открыть ни одну ссылку.
CREATE TABLE doctor_links (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_salt bytea       NOT NULL CHECK (length(token_salt) = 32),
    token_hash bytea       NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    period     text        NOT NULL CHECK (period IN ('1m', '3m', '1y')),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CHECK (expires_at > created_at)
);
CREATE INDEX doctor_links_user_idx ON doctor_links (user_id) WHERE revoked_at IS NULL;

-- Разовое напоминание за 3 дня до приёма: как rest_check, без времени «на часах».
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'visit_prep', 'custom'));
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check', 'visit_prep') OR local_time IS NOT NULL);

-- +goose Down
DELETE FROM reminders WHERE kind = 'visit_prep';
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check') OR local_time IS NOT NULL);
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'custom'));
DROP TABLE doctor_links;
DROP TABLE visit_questions;
DROP TABLE doctor_visits;
DROP TABLE midas_results;
