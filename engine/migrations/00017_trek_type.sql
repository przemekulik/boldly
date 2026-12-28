-- Trek types: what is the same each time a trek is offered (ADR 0022). A trek type is to a trek what a film is to one
-- screening of it: guests book the trek, and it points to its type for the name.

-- +goose Up
CREATE TABLE trek_type (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    destination_id uuid  NOT NULL REFERENCES destination (id),
    name           jsonb NOT NULL CHECK (coalesce(name->>'en', '') <> '') -- in several languages (ADR 0021)
);
-- One destination has no two types with the same English name (as for cabin classes, migration 00016).
CREATE UNIQUE INDEX trek_type_destination_id_english_name_key ON trek_type (destination_id, (name->>'en'));

-- The treks we have: one type for each different name at a destination, then every trek points to its type.
INSERT INTO trek_type (destination_id, name)
SELECT DISTINCT p.destination_id, jsonb_build_object('en', t.name)
FROM trek t
JOIN port_call p ON p.voyage_id = t.voyage_id AND p.seq = t.port_call_seq;

ALTER TABLE trek ADD COLUMN trek_type_id uuid REFERENCES trek_type (id);
UPDATE trek t SET trek_type_id = tt.id
FROM port_call p
JOIN trek_type tt ON tt.destination_id = p.destination_id
WHERE p.voyage_id = t.voyage_id AND p.seq = t.port_call_seq AND tt.name->>'en' = t.name;
ALTER TABLE trek ALTER COLUMN trek_type_id SET NOT NULL;

-- The name now lives in the type. Dropping the column also drops its rule, "no name twice at one port call"; the same
-- rule for types takes its place. That a trek's type belongs to the destination of its port call can't be checked here
-- (it takes three tables); a test checks the demo data.
ALTER TABLE trek DROP COLUMN name;
ALTER TABLE trek ADD CONSTRAINT trek_type_once_per_port_call UNIQUE (voyage_id, port_call_seq, trek_type_id);

GRANT SELECT ON trek_type TO boldly_engine;

-- +goose Down
ALTER TABLE trek ADD COLUMN name text CHECK (name <> '');
UPDATE trek t SET name = tt.name->>'en' FROM trek_type tt WHERE tt.id = t.trek_type_id; -- the translations are lost
ALTER TABLE trek ALTER COLUMN name SET NOT NULL;
ALTER TABLE trek DROP COLUMN trek_type_id; -- also drops trek_type_once_per_port_call
ALTER TABLE trek ADD CONSTRAINT trek_voyage_id_port_call_seq_name_key UNIQUE (voyage_id, port_call_seq, name);
DROP TABLE trek_type;
