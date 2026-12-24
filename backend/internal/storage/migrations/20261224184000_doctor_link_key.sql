-- +goose Up
-- Версия ключа, на котором выпущена ссылка врачу: 1 — выведен из токена бота, 2 — из LINK_SECRET.
-- Ключ нужен, только чтобы показать адрес снова: открывается ссылка по хэшу токена.
ALTER TABLE doctor_links ADD COLUMN key_version smallint NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE doctor_links DROP COLUMN key_version;
