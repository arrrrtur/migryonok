-- +goose Up
-- Отслеживание цикла: включается в настройках, по умолчанию выключено.
ALTER TABLE users ADD COLUMN track_cycle boolean NOT NULL DEFAULT false;

-- Дни начала месячных — локальные даты пользователя, как local_date у приступов.
CREATE TABLE cycle_starts (
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    local_date date        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, local_date)
);

-- +goose Down
DROP TABLE cycle_starts;
ALTER TABLE users DROP COLUMN track_cycle;
