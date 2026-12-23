-- Bookings: confirmed purchases, each made by confirming a hold (glossary: booking; personal data, ADR 0007).
-- How a hold is confirmed: ADR 0017.

-- +goose Up

CREATE TABLE booking (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    -- The short ID guests read out or type: BLD- and 5 characters, without I, L, O and U (ADR 0017 rule 4).
    reference       text NOT NULL UNIQUE CHECK (reference ~ '^BLD-[0-9A-HJKMNP-TV-Z]{5}$'),
    customer_id     uuid NOT NULL REFERENCES customer (id),
    voyage_id       uuid NOT NULL REFERENCES voyage (id),
    -- The hold it came from. UNIQUE: one hold can never become two bookings, whatever the code does.
    hold_id         uuid NOT NULL UNIQUE REFERENCES hold (id),
    -- Made by the client, sent again on every retry of the same action (ADR 0012 rule 3).
    idempotency_key text NOT NULL CHECK (idempotency_key <> '' AND length(idempotency_key) <= 255),
    confirmed_at    timestamptz NOT NULL DEFAULT now(),
    -- One key, one booking, per customer: a retry finds the booking its first try made.
    UNIQUE (customer_id, idempotency_key)
);

-- One line per cabin class booked. A copy of the hold's lines: the hold belongs to inventory, and a booking must be
-- readable without it.
CREATE TABLE booking_cabin (
    booking_id     uuid NOT NULL REFERENCES booking (id),
    cabin_class_id uuid NOT NULL REFERENCES cabin_class (id),
    cabins         int  NOT NULL CHECK (cabins >= 1),
    PRIMARY KEY (booking_id, cabin_class_id)
);

-- The people on board; the customer may or may not be one of them (glossary: traveller).
CREATE TABLE traveller (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    booking_id  uuid NOT NULL REFERENCES booking (id),
    seq         int  NOT NULL CHECK (seq > 0), -- the order the customer gave them in: 1 = first
    given_name  text NOT NULL CHECK (given_name <> ''),
    -- Optional, for single-name peoples. "No family name" is always NULL, never '' (as in customer).
    family_name text CHECK (family_name <> ''),
    UNIQUE (booking_id, seq)
);

-- No UPDATE, no DELETE: nothing changes a booking yet.
GRANT SELECT, INSERT ON booking, booking_cabin, traveller TO boldly_engine;

-- +goose Down
DROP TABLE traveller;
DROP TABLE booking_cabin;
DROP TABLE booking;
