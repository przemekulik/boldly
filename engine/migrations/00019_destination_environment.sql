-- What it is like at a destination, as values that programs can compare (ADR 0022 rule 5).

-- +goose Up
-- The defaults are only for rows that exist already: Earth-like stand-ins until task demo:reset brings the real values.
-- They are dropped right after, so that a new destination has to say what it is like.
ALTER TABLE destination
    ADD COLUMN gravity    double precision NOT NULL DEFAULT 1 CHECK (gravity >= 0 AND gravity < 10), -- 1 = Earth's
    ADD COLUMN atmosphere text NOT NULL DEFAULT 'oxygen'
        CHECK (atmosphere IN ('oxygen', 'thin_oxygen', 'dense_oxygen'));
ALTER TABLE destination
    ALTER COLUMN gravity DROP DEFAULT,
    ALTER COLUMN atmosphere DROP DEFAULT;

-- +goose Down
ALTER TABLE destination DROP COLUMN gravity, DROP COLUMN atmosphere;
