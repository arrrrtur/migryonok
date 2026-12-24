-- +goose Up
-- Виды напоминаний — строки таблицы: новый вид больше не переписывает CHECK.
CREATE TABLE reminder_kinds (kind text PRIMARY KEY);
INSERT INTO reminder_kinds (kind) VALUES
    ('daily_checkin'), ('preventive_med'), ('med_followup'), ('weekly_summary'),
    ('rest_check'), ('visit_prep'), ('attack_check'), ('custom');
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_fkey FOREIGN KEY (kind) REFERENCES reminder_kinds (kind);

-- Разовое напоминание — без дней недели и времени «на часах».
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
UPDATE reminders SET days_mask = 0 WHERE local_time IS NULL;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check CHECK (local_time IS NOT NULL OR days_mask = 0);

-- Журнал отправки: одно срабатывание напоминания — одна строка. Воркер сначала фиксирует её,
-- потом отправляет, поэтому перезапуск посреди пачки не присылает сообщение второй раз.
CREATE TABLE reminder_sends (
    id          bigserial PRIMARY KEY,
    reminder_id bigint      NOT NULL REFERENCES reminders (id) ON DELETE CASCADE,
    user_id     bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fire_at     timestamptz NOT NULL,
    -- pending — ждёт отправки, sending — отправляется (после остановки процесса исход неизвестен),
    -- sent, skipped — неактуально, blocked — бот заблокирован, failed — не удалось.
    status      text        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sending', 'sent', 'skipped', 'blocked', 'failed')),
    attempts    smallint    NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (reminder_id, fire_at)
);
CREATE INDEX reminder_sends_pending_idx ON reminder_sends (fire_at) WHERE status = 'pending';
CREATE INDEX reminder_sends_user_idx ON reminder_sends (user_id);

-- Пользователь заблокировал бота: напоминания не отправляются, но их настройки не меняются.
ALTER TABLE users ADD COLUMN bot_blocked_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN bot_blocked_at;
DROP TABLE reminder_sends;
ALTER TABLE reminders DROP CONSTRAINT reminders_local_time_check;
ALTER TABLE reminders ADD CONSTRAINT reminders_local_time_check
    CHECK (kind IN ('med_followup', 'rest_check', 'visit_prep', 'attack_check') OR local_time IS NOT NULL);
ALTER TABLE reminders DROP CONSTRAINT reminders_kind_fkey;
ALTER TABLE reminders ADD CONSTRAINT reminders_kind_check CHECK (kind IN (
    'daily_checkin', 'preventive_med', 'med_followup', 'weekly_summary', 'rest_check', 'visit_prep',
    'attack_check', 'custom'));
DROP TABLE reminder_kinds;
