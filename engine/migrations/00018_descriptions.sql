-- A description of everything a guest chooses between, and of the ship (ADR 0022), in several languages (ADR 0021).
-- That it is at most 300 characters is a rule for our texts, not for the database: a test checks the demo data.

-- +goose Up
ALTER TABLE starship ADD COLUMN description jsonb;
ALTER TABLE destination ADD COLUMN description jsonb;
ALTER TABLE voyage ADD COLUMN description jsonb;
ALTER TABLE cabin_class ADD COLUMN description jsonb;
ALTER TABLE trek_type ADD COLUMN description jsonb;

-- Rows that exist already get their name as a stand-in, so that the column can be required; task demo:reset brings the
-- real texts.
UPDATE starship SET description = jsonb_build_object('en', name);
UPDATE destination SET description = jsonb_build_object('en', name);
UPDATE voyage SET description = name;
UPDATE cabin_class SET description = name;
UPDATE trek_type SET description = name;

-- English must be there and not empty, as for names (migration 00015).
ALTER TABLE starship ALTER COLUMN description SET NOT NULL,
    ADD CONSTRAINT starship_description_in_english CHECK (coalesce(description->>'en', '') <> '');
ALTER TABLE destination ALTER COLUMN description SET NOT NULL,
    ADD CONSTRAINT destination_description_in_english CHECK (coalesce(description->>'en', '') <> '');
ALTER TABLE voyage ALTER COLUMN description SET NOT NULL,
    ADD CONSTRAINT voyage_description_in_english CHECK (coalesce(description->>'en', '') <> '');
ALTER TABLE cabin_class ALTER COLUMN description SET NOT NULL,
    ADD CONSTRAINT cabin_class_description_in_english CHECK (coalesce(description->>'en', '') <> '');
ALTER TABLE trek_type ALTER COLUMN description SET NOT NULL,
    ADD CONSTRAINT trek_type_description_in_english CHECK (coalesce(description->>'en', '') <> '');

-- +goose Down
ALTER TABLE starship DROP COLUMN description;
ALTER TABLE destination DROP COLUMN description;
ALTER TABLE voyage DROP COLUMN description;
ALTER TABLE cabin_class DROP COLUMN description;
ALTER TABLE trek_type DROP COLUMN description;
