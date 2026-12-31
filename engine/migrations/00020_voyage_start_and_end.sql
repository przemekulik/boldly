-- Where a voyage starts and ends: two links to destinations, because a port of departure is a place like any other
-- (ADR 0022 rule 7).

-- +goose Up
ALTER TABLE voyage
    ADD COLUMN departs_from_id uuid REFERENCES destination (id),
    ADD COLUMN returns_to_id   uuid REFERENCES destination (id);

-- Voyages that exist already get Luna Dock, with its name as a stand-in for its description; task demo:reset brings
-- the real text. An empty database gets nothing here: a new voyage has to say where it starts and ends.
INSERT INTO destination (id, name, kind, gravity, atmosphere, description)
SELECT '00000002-0000-7000-8000-000000000006', 'Luna Dock', 'station', 0.17, 'oxygen', '{"en": "Luna Dock"}'
WHERE EXISTS (SELECT FROM voyage)
ON CONFLICT (id) DO NOTHING; -- it is there already when this migration was undone and runs again
UPDATE voyage SET departs_from_id = '00000002-0000-7000-8000-000000000006',
                  returns_to_id   = '00000002-0000-7000-8000-000000000006';

ALTER TABLE voyage
    ALTER COLUMN departs_from_id SET NOT NULL,
    ALTER COLUMN returns_to_id   SET NOT NULL;

-- +goose Down
-- Luna Dock stays: a port call may point to it by now.
ALTER TABLE voyage DROP COLUMN departs_from_id, DROP COLUMN returns_to_id;
