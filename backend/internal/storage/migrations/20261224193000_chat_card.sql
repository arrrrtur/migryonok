-- +goose Up
-- Карточка приступа в чате: у последней есть кнопки, у прежних их убираем.
ALTER TABLE attacks ADD COLUMN card_message_id bigint;
-- Когда на вечерний вопрос ответили в чате: по этому времени предлагаем перенести вопрос.
ALTER TABLE day_logs ADD COLUMN answered_at timestamptz;
ALTER TABLE users ADD COLUMN checkin_time_offered_on date;

-- +goose Down
ALTER TABLE users DROP COLUMN checkin_time_offered_on;
ALTER TABLE day_logs DROP COLUMN answered_at;
ALTER TABLE attacks DROP COLUMN card_message_id;
