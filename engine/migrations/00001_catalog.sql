-- Catalog: what Boldly sells. Terms follow docs/glossary.md.

-- +goose Up
CREATE TABLE starship (
    id       uuid PRIMARY KEY DEFAULT uuidv7(),
    name     text NOT NULL,
    registry text NOT NULL UNIQUE
);

CREATE TABLE destination (
    id   uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL UNIQUE,
    kind text NOT NULL CHECK (kind IN ('planet', 'moon', 'station'))
);

CREATE TABLE voyage (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    name        text NOT NULL,
    starship_id uuid NOT NULL REFERENCES starship (id),
    departs_at  timestamptz NOT NULL,
    returns_at  timestamptz NOT NULL,
    status      text NOT NULL DEFAULT 'scheduled'
                CHECK (status IN ('scheduled', 'delayed', 'cancelled', 'completed')),
    CHECK (returns_at > departs_at)
);

-- ListVoyages sorts by departure; this index serves that sort and its pagination.
CREATE INDEX voyage_departs_at_idx ON voyage (departs_at, id);

CREATE TABLE port_call (
    voyage_id      uuid NOT NULL REFERENCES voyage (id) ON DELETE CASCADE,
    seq            int  NOT NULL CHECK (seq > 0),
    destination_id uuid NOT NULL REFERENCES destination (id),
    arrives_at     timestamptz NOT NULL,
    departs_at     timestamptz NOT NULL,
    PRIMARY KEY (voyage_id, seq),
    CHECK (departs_at > arrives_at)
);

-- +goose Down
DROP TABLE port_call;
DROP TABLE voyage;
DROP TABLE destination;
DROP TABLE starship;
