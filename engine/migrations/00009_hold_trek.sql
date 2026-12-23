-- Trek places in a hold (ADR 0019 rule 3), next to its cabins in hold_cabin.

-- +goose Up

-- One line per trek the hold claims places on; the primary key makes the same trek twice impossible. That the trek is
-- on the hold's voyage, and that the places fit the cabins, is checked when the hold is placed.
CREATE TABLE hold_trek (
    hold_id uuid NOT NULL REFERENCES hold (id),
    trek_id uuid NOT NULL REFERENCES trek (id),
    places  int  NOT NULL CHECK (places >= 1),
    PRIMARY KEY (hold_id, trek_id)
);

-- Lines are written with the hold and never changed or removed after.
GRANT SELECT, INSERT ON hold_trek TO boldly_engine;

-- +goose Down
DROP TABLE hold_trek;
