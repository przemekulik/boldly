-- A cabin class's name in several languages, like a voyage's (migration 00015, ADR 0021).

-- +goose Up
ALTER TABLE cabin_class DROP CONSTRAINT cabin_class_starship_id_name_key; -- 00002's UNIQUE (starship_id, name)
ALTER TABLE cabin_class ALTER COLUMN name TYPE jsonb USING jsonb_build_object('en', name);
ALTER TABLE cabin_class ADD CONSTRAINT cabin_class_name_in_english CHECK (coalesce(name->>'en', '') <> '');
-- A ship still can't have two classes with the same name. On the JSON itself the rule would compare all languages
-- together, so two Berths with different translations would pass; the English name decides instead. A rule on part of
-- a column has to be written as an index.
CREATE UNIQUE INDEX cabin_class_starship_id_english_name_key ON cabin_class (starship_id, (name->>'en'));

-- +goose Down
DROP INDEX cabin_class_starship_id_english_name_key;
ALTER TABLE cabin_class DROP CONSTRAINT cabin_class_name_in_english;
ALTER TABLE cabin_class ALTER COLUMN name TYPE text USING name->>'en'; -- the translations are lost
ALTER TABLE cabin_class ADD CONSTRAINT cabin_class_starship_id_name_key UNIQUE (starship_id, name);
