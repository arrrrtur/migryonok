-- +goose Up
-- Все моменты времени храним в timestamptz (UTC). Рядом с событием сохраняем
-- tz и local_date на момент записи: календарь и «дни с болью» считаются по
-- локальной дате пользователя, а не по UTC.

CREATE TABLE users (
    id           bigint PRIMARY KEY,               -- Telegram user id
    first_name   text        NOT NULL DEFAULT '',
    username     text,
    locale       text        NOT NULL DEFAULT 'ru',
    tz           text        NOT NULL DEFAULT 'UTC', -- IANA, например Europe/Moscow
    onboarded    boolean     NOT NULL DEFAULT false,
    write_access boolean     NOT NULL DEFAULT false, -- может ли бот писать пользователю
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE attacks (
    id         bigserial PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    started_at timestamptz NOT NULL,
    ended_at   timestamptz,                         -- NULL = приступ идёт
    tz         text        NOT NULL,
    local_date date        NOT NULL,                -- дата начала по часам пользователя
    intensity  smallint    NOT NULL CHECK (intensity BETWEEN 0 AND 10),
    locations  text[]      NOT NULL DEFAULT '{}',
    quality    text CHECK (quality IN ('pulsating', 'pressing', 'stabbing', 'other')),
    symptoms   text[]      NOT NULL DEFAULT '{}',
    note       text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);
CREATE INDEX attacks_user_date_idx ON attacks (user_id, local_date);

-- Одна строка на день, включая дни без боли: без них статистика врёт.
CREATE TABLE day_logs (
    user_id      bigint   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    local_date   date     NOT NULL,
    had_headache boolean  NOT NULL,
    sleep_hours  numeric(3, 1),
    stress       smallint CHECK (stress BETWEEN 0 AND 3),
    factors      text[]   NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, local_date)
);

-- «Аптечка» пользователя.
CREATE TABLE medications (
    id           bigserial PRIMARY KEY,
    user_id      bigint  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text    NOT NULL,
    class        text    NOT NULL CHECK (class IN ('analgesic', 'triptan', 'preventive', 'other')),
    default_dose text    NOT NULL DEFAULT '',
    archived     boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX medications_user_idx ON medications (user_id);

CREATE TABLE med_intakes (
    id            bigserial PRIMARY KEY,
    user_id       bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    medication_id bigint      NOT NULL REFERENCES medications (id) ON DELETE CASCADE,
    attack_id     bigint      REFERENCES attacks (id) ON DELETE SET NULL,
    taken_at      timestamptz NOT NULL,
    tz            text        NOT NULL,
    local_date    date        NOT NULL,
    dose          text        NOT NULL DEFAULT '',
    relief        text CHECK (relief IN ('none', 'partial', 'full')), -- спрашиваем через 2 ч
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX med_intakes_user_date_idx ON med_intakes (user_id, local_date);

-- Системные триггеры (user_id IS NULL) и свои триггеры пользователя.
CREATE TABLE triggers (
    id         bigserial PRIMARY KEY,
    user_id    bigint REFERENCES users (id) ON DELETE CASCADE,
    code       text,                                -- только у системных
    title      text    NOT NULL,
    emoji      text    NOT NULL DEFAULT '',
    archived   boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((user_id IS NULL) = (code IS NOT NULL))
);
CREATE UNIQUE INDEX triggers_system_code_idx ON triggers (code) WHERE user_id IS NULL;
CREATE UNIQUE INDEX triggers_user_title_idx ON triggers (user_id, lower(title)) WHERE user_id IS NOT NULL;

CREATE TABLE attack_triggers (
    attack_id  bigint NOT NULL REFERENCES attacks (id) ON DELETE CASCADE,
    trigger_id bigint NOT NULL REFERENCES triggers (id) ON DELETE CASCADE,
    PRIMARY KEY (attack_id, trigger_id)
);

-- Напоминания. Источник правды: local_time + days_mask + tz.
-- next_fire_at (UTC) — вычисляемый кэш для планировщика.
CREATE TABLE reminders (
    id            bigserial PRIMARY KEY,
    user_id       bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind          text        NOT NULL CHECK (kind IN ('daily_checkin', 'preventive_med', 'med_followup', 'custom')),
    local_time    time,                             -- NULL только у разовых (med_followup)
    days_mask     smallint    NOT NULL DEFAULT 127 CHECK (days_mask BETWEEN 0 AND 127), -- бит 0 = пн
    tz            text        NOT NULL,
    medication_id bigint      REFERENCES medications (id) ON DELETE CASCADE,
    med_intake_id bigint      REFERENCES med_intakes (id) ON DELETE CASCADE,
    next_fire_at  timestamptz NOT NULL,
    last_sent_at  timestamptz,
    enabled       boolean     NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (kind = 'med_followup' OR local_time IS NOT NULL),
    CHECK (kind <> 'med_followup' OR med_intake_id IS NOT NULL)
);
CREATE INDEX reminders_due_idx ON reminders (next_fire_at) WHERE enabled;

INSERT INTO triggers (code, title, emoji) VALUES
    ('sleep',        'Недосып',      '😴'),
    ('stress',       'Стресс',       '😣'),
    ('hunger',       'Голод',        '🍽'),
    ('alcohol',      'Алкоголь',     '🍷'),
    ('caffeine',     'Кофеин',       '☕'),
    ('weather',      'Погода',       '🌦'),
    ('screen',       'Экран',        '💻'),
    ('menstruation', 'Менструация',  '🩸'),
    ('smell',        'Запахи',       '👃');

-- +goose Down
DROP TABLE reminders;
DROP TABLE attack_triggers;
DROP TABLE triggers;
DROP TABLE med_intakes;
DROP TABLE medications;
DROP TABLE day_logs;
DROP TABLE attacks;
DROP TABLE users;
