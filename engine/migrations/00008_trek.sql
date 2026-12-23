-- Treks: shore excursions during a port call, and the places left on each (ADR 0019).

-- +goose Up

-- Catalog: what is offered. A trek belongs to one port call; a port call can have many, or none. That it takes place
-- while the ship is in port can't be checked here (a CHECK sees only its own row); a test checks the demo data.
CREATE TABLE trek (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    voyage_id     uuid NOT NULL,
    port_call_seq int  NOT NULL,
    name          text NOT NULL CHECK (name <> ''),
    starts_at     timestamptz NOT NULL,
    ends_at       timestamptz NOT NULL,
    CHECK (ends_at > starts_at),
    -- A port call has no ID of its own: it is stop number seq of a voyage, so the two columns point to it together.
    FOREIGN KEY (voyage_id, port_call_seq) REFERENCES port_call (voyage_id, seq) ON DELETE CASCADE,
    UNIQUE (voyage_id, port_call_seq, name)
);

-- Inventory: one row per trek, counting places like cabin_inventory counts cabins (ADR 0012 rule 1). The CHECKs are
-- the last line of defence against selling more places than there are.
CREATE TABLE trek_inventory (
    trek_id  uuid PRIMARY KEY REFERENCES trek (id) ON DELETE CASCADE,
    capacity int NOT NULL CHECK (capacity >= 0),
    held     int NOT NULL DEFAULT 0 CHECK (held >= 0),
    booked   int NOT NULL DEFAULT 0 CHECK (booked >= 0),
    CHECK (held + booked <= capacity)
);

-- The engine sells places; it never changes what is offered, or how many places there are.
GRANT SELECT ON trek, trek_inventory TO boldly_engine;
GRANT UPDATE (held, booked) ON trek_inventory TO boldly_engine;

-- +goose Down
DROP TABLE trek_inventory;
DROP TABLE trek;
