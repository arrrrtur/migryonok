-- +goose Up
-- Как боль мешала делам, подробности ауры и два признака мигрени по ICHD-3 (рвота, хуже от движения).
-- Только добавление: старые записи и клиенты работают как раньше.
ALTER TABLE attacks
    ADD COLUMN impact text CHECK (impact IN ('normal', 'reduced', 'bedridden')),
    ADD COLUMN aura_types text[] NOT NULL DEFAULT '{}'
        CHECK (aura_types <@ ARRAY['visual', 'sensory', 'speech']),
    ADD COLUMN aura_duration text CHECK (aura_duration IN ('lt5m', '5to60m', 'gt60m')),
    ADD COLUMN aura_timing text CHECK (aura_timing IN ('before', 'during', 'without'));

ALTER TABLE attacks DROP CONSTRAINT attacks_symptoms_check;
ALTER TABLE attacks ADD CONSTRAINT attacks_symptoms_check CHECK (symptoms <@ ARRAY[
    'nausea', 'vomiting', 'photophobia', 'phonophobia', 'worse_on_activity', 'aura',
    'thunderclap', 'fever', 'weakness', 'speech']);

-- +goose Down
UPDATE attacks SET symptoms = array_remove(array_remove(symptoms, 'vomiting'), 'worse_on_activity')
WHERE symptoms && ARRAY['vomiting', 'worse_on_activity'];
ALTER TABLE attacks DROP CONSTRAINT attacks_symptoms_check;
ALTER TABLE attacks ADD CONSTRAINT attacks_symptoms_check CHECK (symptoms <@ ARRAY[
    'nausea', 'photophobia', 'phonophobia', 'aura', 'thunderclap', 'fever', 'weakness', 'speech']);
ALTER TABLE attacks DROP COLUMN impact, DROP COLUMN aura_types, DROP COLUMN aura_duration, DROP COLUMN aura_timing;
