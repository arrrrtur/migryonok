-- +goose Up
-- Вечерний чек-ин: вопросы о сне и стрессе (можно выключить) и вопрос о пропущенных днях.
ALTER TABLE users
    ADD COLUMN notify_checkin_factors boolean NOT NULL DEFAULT true,
    -- последний день, о котором бот уже спрашивал «мы не виделись N дней»: дважды не спрашиваем
    ADD COLUMN missed_asked_through date;

-- +goose Down
ALTER TABLE users DROP COLUMN notify_checkin_factors, DROP COLUMN missed_asked_through;
