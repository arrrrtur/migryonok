-- +goose Up
-- Комбинированные анальгетики: порог лекарственного абузуса 10 дней в месяц, а не 15 (ICHD-3).
ALTER TABLE medications DROP CONSTRAINT medications_class_check;
ALTER TABLE medications ADD CONSTRAINT medications_class_check
    CHECK (class IN ('analgesic', 'combination', 'nsaid', 'triptan', 'preventive', 'other'));

-- Цитрамон из онбординга. Лимит, отличный от прежних 15 по умолчанию, поставил человек: его не трогаем.
UPDATE medications
SET class = 'combination', monthly_limit_days = CASE monthly_limit_days WHEN 15 THEN 10 ELSE monthly_limit_days END
WHERE class = 'analgesic' AND lower(btrim(name)) = 'цитрамон';

-- Ключ от повторов: двойное нажатие «Принял» и повтор запроса не создают второй приём.
ALTER TABLE med_intakes ADD COLUMN client_id uuid;
CREATE UNIQUE INDEX med_intakes_user_client_idx ON med_intakes (user_id, client_id) WHERE client_id IS NOT NULL;

-- +goose Down
DROP INDEX med_intakes_user_client_idx;
ALTER TABLE med_intakes DROP COLUMN client_id;
UPDATE medications SET class = 'analgesic' WHERE class = 'combination';
ALTER TABLE medications DROP CONSTRAINT medications_class_check;
ALTER TABLE medications ADD CONSTRAINT medications_class_check
    CHECK (class IN ('analgesic', 'nsaid', 'triptan', 'preventive', 'other'));
