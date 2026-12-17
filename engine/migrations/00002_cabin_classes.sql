-- Cabin classes (catalog) and the cabins left per voyage and cabin class (inventory). Terms follow
-- docs/glossary.md; how the counters are used: ADR 0012.

-- +goose Up

-- Catalog: a category of quarters on a starship, e.g. Berth or Flag Suite. We count cabins, not individual
-- cabins with numbers (glossary).
CREATE TABLE cabin_class (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    starship_id      uuid NOT NULL REFERENCES starship (id),
    seq              int  NOT NULL CHECK (seq > 0),            -- display order on its ship: 1 = simplest
    name             text NOT NULL,
    guests_per_cabin int  NOT NULL CHECK (guests_per_cabin > 0),
    cabin_count      int  NOT NULL CHECK (cabin_count > 0),    -- cabins of this class on the ship
    UNIQUE (starship_id, seq),
    UNIQUE (starship_id, name)
);

-- Inventory: one row per voyage and cabin class of its starship, counting cabins (ADR 0012 rule 1).
-- capacity starts as the class's cabin_count, copied when the voyage gets its rows, so one voyage can sell fewer
-- cabins without changing the ship. held and booked are changed only together with the holds and bookings they
-- count. The CHECKs are the last line of defence: whatever the code does, Postgres refuses a row that sells more
-- cabins than exist.
CREATE TABLE cabin_inventory (
    voyage_id      uuid NOT NULL REFERENCES voyage (id) ON DELETE CASCADE,
    cabin_class_id uuid NOT NULL REFERENCES cabin_class (id),
    capacity       int  NOT NULL CHECK (capacity >= 0),
    held           int  NOT NULL DEFAULT 0 CHECK (held >= 0),
    booked         int  NOT NULL DEFAULT 0 CHECK (booked >= 0),
    PRIMARY KEY (voyage_id, cabin_class_id),
    CHECK (held + booked <= capacity)
);

-- +goose Down
DROP TABLE cabin_inventory;
DROP TABLE cabin_class;
