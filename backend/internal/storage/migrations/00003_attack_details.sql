-- +goose Up
-- Запись приступа по макету: 19 зон с уровнем, сторона, иррадиация, характер (несколько),
-- длительность чипом, журнал силы из тихого режима.
ALTER TABLE attacks
    ADD COLUMN duration_bucket text CHECK (duration_bucket IN ('lt1h', '1to4h', '4to72h', 'all_day', 'ongoing')),
    ADD COLUMN zones jsonb NOT NULL DEFAULT '[]',          -- [{"id": "temple_l", "level": 2}]
    ADD COLUMN side_pattern text CHECK (side_pattern IN ('always_same', 'alternates', 'switched')),
    ADD COLUMN radiates text[] NOT NULL DEFAULT '{}'
        CHECK (radiates <@ ARRAY['eye', 'neck', 'teeth']),
    ADD COLUMN character text[] NOT NULL DEFAULT '{}'
        CHECK (character <@ ARRAY['pulsating', 'pressing', 'squeezing', 'stabbing', 'dull']),
    ADD COLUMN intensity_log jsonb NOT NULL DEFAULT '[]',  -- [{"at": "...Z", "intensity": 5}]
    ADD COLUMN quiet_mode_used boolean NOT NULL DEFAULT false;

UPDATE attacks SET character = ARRAY[quality] WHERE quality IN ('pulsating', 'pressing', 'stabbing');
ALTER TABLE attacks DROP COLUMN quality, DROP COLUMN locations;
ALTER TABLE attacks ADD CONSTRAINT attacks_symptoms_check CHECK (symptoms <@ ARRAY[
    'nausea', 'photophobia', 'phonophobia', 'aura', 'thunderclap', 'fever', 'weakness', 'speech']);
CREATE INDEX attacks_user_started_idx ON attacks (user_id, started_at DESC);

ALTER TABLE med_intakes ADD COLUMN qty smallint NOT NULL DEFAULT 1 CHECK (qty BETWEEN 1 AND 20);
CREATE INDEX med_intakes_attack_idx ON med_intakes (attack_id);

CREATE INDEX attack_triggers_trigger_idx ON attack_triggers (trigger_id);

-- Системные триггеры по макету, в фиксированном порядке.
ALTER TABLE triggers ADD COLUMN sort smallint NOT NULL DEFAULT 100;
UPDATE triggers SET title = 'Пропуск еды' WHERE code = 'hunger';
UPDATE triggers SET title = 'Кофе' WHERE code = 'caffeine';
UPDATE triggers SET title = 'Цикл' WHERE code = 'menstruation';
UPDATE triggers SET archived = true WHERE code = 'smell';
INSERT INTO triggers (code, title, emoji) VALUES ('stuffy', 'Духота', '🌫');
UPDATE triggers SET sort = CASE code
    WHEN 'sleep' THEN 1 WHEN 'stress' THEN 2 WHEN 'screen' THEN 3 WHEN 'hunger' THEN 4
    WHEN 'alcohol' THEN 5 WHEN 'caffeine' THEN 6 WHEN 'weather' THEN 7 WHEN 'menstruation' THEN 8
    WHEN 'stuffy' THEN 9 ELSE 99 END
WHERE user_id IS NULL;

-- Настройки уведомлений, у которых нет своей строки в reminders.
ALTER TABLE users
    ADD COLUMN notify_med_followup boolean NOT NULL DEFAULT true,
    ADD COLUMN notify_pressure boolean NOT NULL DEFAULT false;

-- Разовые напоминания без времени «на часах»: «помогло?» и «напомни через час».
ALTER TABLE reminders ADD COLUMN attack_id bigint REFERENCES attacks (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE reminders DROP COLUMN attack_id;
ALTER TABLE users DROP COLUMN notify_med_followup, DROP COLUMN notify_pressure;
DELETE FROM triggers WHERE code = 'stuffy';
UPDATE triggers SET archived = false WHERE code = 'smell';
UPDATE triggers SET title = 'Голод' WHERE code = 'hunger';
UPDATE triggers SET title = 'Кофеин' WHERE code = 'caffeine';
UPDATE triggers SET title = 'Менструация' WHERE code = 'menstruation';
ALTER TABLE triggers DROP COLUMN sort;
DROP INDEX attack_triggers_trigger_idx;
DROP INDEX med_intakes_attack_idx;
ALTER TABLE med_intakes DROP COLUMN qty;
DROP INDEX attacks_user_started_idx;
ALTER TABLE attacks DROP CONSTRAINT attacks_symptoms_check;
ALTER TABLE attacks
    ADD COLUMN locations text[] NOT NULL DEFAULT '{}',
    ADD COLUMN quality text CHECK (quality IN ('pulsating', 'pressing', 'stabbing', 'other'));
ALTER TABLE attacks
    DROP COLUMN duration_bucket, DROP COLUMN zones, DROP COLUMN side_pattern, DROP COLUMN radiates,
    DROP COLUMN character, DROP COLUMN intensity_log, DROP COLUMN quiet_mode_used;
