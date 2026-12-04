-- +goose Up
-- Идемпотентное создание приступа: клиент присылает свой UUID записи, повтор с тем же client_id
-- (запись из очереди без сети, потерянный ответ) не создаёт второй приступ.
-- Столбец необязательный: старые клиенты и старые записи без него.
ALTER TABLE attacks ADD COLUMN client_id uuid;
CREATE UNIQUE INDEX attacks_user_client_idx ON attacks (user_id, client_id) WHERE client_id IS NOT NULL;

-- +goose Down
DROP INDEX attacks_user_client_idx;
ALTER TABLE attacks DROP COLUMN client_id;
