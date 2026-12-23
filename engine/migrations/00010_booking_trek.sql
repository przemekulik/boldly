-- Trek places in a booking (ADR 0019 rule 4), next to its cabins in booking_cabin.

-- +goose Up

-- One line per trek booked: how many places, not who uses them. A copy of the hold's lines, for the same reason as
-- booking_cabin, and so that a trek can be added to a booking later (#24).
CREATE TABLE booking_trek (
    booking_id uuid NOT NULL REFERENCES booking (id),
    trek_id    uuid NOT NULL REFERENCES trek (id),
    places     int  NOT NULL CHECK (places >= 1),
    PRIMARY KEY (booking_id, trek_id)
);

-- Lines are written with the booking and never changed or removed after; a cancelled booking keeps them.
GRANT SELECT, INSERT ON booking_trek TO boldly_engine;

-- +goose Down
DROP TABLE booking_trek;
