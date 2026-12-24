-- +goose Up
-- Согласие на хранение данных о здоровье: версия показанного текста и время. NULL — ещё не спрашивали.
ALTER TABLE users
    ADD COLUMN consent_version smallint,
    ADD COLUMN consent_at      timestamptz,
    ADD CONSTRAINT users_consent_check CHECK ((consent_version IS NULL) = (consent_at IS NULL));

-- +goose Down
ALTER TABLE users DROP COLUMN consent_version, DROP COLUMN consent_at;
