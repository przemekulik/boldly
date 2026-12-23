-- Bookings can be cancelled; a cancelled one is kept (ADR 0018).

-- +goose Up

ALTER TABLE booking
    ADD COLUMN status       text NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'cancelled')),
    ADD COLUMN cancelled_at timestamptz, -- NULL until it is cancelled
    -- Both true or both false: a cancelled booking always has its time, a confirmed one never does.
    ADD CONSTRAINT booking_cancelled_has_time CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL));

-- Only the two columns cancelling changes: the engine can never change whose booking it is, or its reference.
GRANT UPDATE (status, cancelled_at) ON booking TO boldly_engine;

-- +goose Down
REVOKE UPDATE (status, cancelled_at) ON booking FROM boldly_engine;
ALTER TABLE booking
    DROP COLUMN status,
    DROP COLUMN cancelled_at;
