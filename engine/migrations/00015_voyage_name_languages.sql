-- A voyage's name in several languages (ADR 0021): {"en": "…", "pl": "…"}. The names so far become the English text.

-- +goose Up
ALTER TABLE voyage ALTER COLUMN name TYPE jsonb USING jsonb_build_object('en', name);
-- English must be there and not empty: it is shown when a translation is missing. ->>'en' reads the English text, or
-- NULL if there is none. A CHECK lets NULL pass, so coalesce turns it into '', which doesn't.
ALTER TABLE voyage ADD CONSTRAINT voyage_name_in_english CHECK (coalesce(name->>'en', '') <> '');

-- +goose Down
ALTER TABLE voyage DROP CONSTRAINT voyage_name_in_english;
ALTER TABLE voyage ALTER COLUMN name TYPE text USING name->>'en'; -- the translations are lost
