-- Holds: a temporary claim on cabins with an expiry time (glossary: inventory; personal data, ADR 0007).
-- How a hold is placed: ADR 0012.

-- +goose Up

CREATE TABLE hold (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    customer_id     uuid NOT NULL REFERENCES customer (id),
    voyage_id       uuid NOT NULL REFERENCES voyage (id),
    -- Made by the client, sent again on every retry of the same action (ADR 0012 rule 3).
    idempotency_key text NOT NULL CHECK (idempotency_key <> '' AND length(idempotency_key) <= 255),
    -- active: claims its cabins; released: expired or given up; confirmed: became a booking. A hold is never
    -- deleted, so its history stays.
    status          text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'released', 'confirmed')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    CHECK (expires_at > created_at),
    -- One key, one hold, per customer: a retry finds the hold its first try made.
    UNIQUE (customer_id, idempotency_key)
);

-- One line per cabin class the hold claims; the primary key makes the same class twice impossible.
CREATE TABLE hold_cabin (
    hold_id        uuid NOT NULL REFERENCES hold (id),
    cabin_class_id uuid NOT NULL REFERENCES cabin_class (id),
    cabins         int  NOT NULL CHECK (cabins >= 1),
    PRIMARY KEY (hold_id, cabin_class_id)
);

-- No DELETE: holds change status, they are never removed.
GRANT SELECT, INSERT, UPDATE ON hold, hold_cabin TO boldly_engine;

-- +goose Down
DROP TABLE hold_cabin;
DROP TABLE hold;
