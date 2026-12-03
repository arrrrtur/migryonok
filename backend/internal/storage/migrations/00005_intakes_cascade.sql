-- +goose Up
-- Приёмы лекарств из приступа удаляются вместе с приступом: иначе они остаются в счётчике
-- дней приёма и статистике, хотя пользователь удалил запись.
ALTER TABLE med_intakes DROP CONSTRAINT med_intakes_attack_id_fkey;
ALTER TABLE med_intakes ADD CONSTRAINT med_intakes_attack_id_fkey
    FOREIGN KEY (attack_id) REFERENCES attacks (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE med_intakes DROP CONSTRAINT med_intakes_attack_id_fkey;
ALTER TABLE med_intakes ADD CONSTRAINT med_intakes_attack_id_fkey
    FOREIGN KEY (attack_id) REFERENCES attacks (id) ON DELETE SET NULL;
