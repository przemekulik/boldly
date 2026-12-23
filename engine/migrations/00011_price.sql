-- Prices: what Boldly asks today for a cabin and for a place on a trek (ADR 0020). What a guest was promised is kept
-- with their hold and booking, so changing a price here never changes those.
--
-- Every price is set in all three currencies, one row each. That none is missing can't be checked here (a CHECK sees
-- only its own row); a test checks the demo data.

-- +goose Up

-- The price of one cabin, however many guests sleep in it (glossary: fare).
CREATE TABLE fare (
    voyage_id      uuid   NOT NULL REFERENCES voyage (id) ON DELETE CASCADE,
    cabin_class_id uuid   NOT NULL REFERENCES cabin_class (id),
    currency       text   NOT NULL CHECK (currency IN ('CRD', 'EUR', 'USD')),
    -- In hundredths, for credits too: 120000 is 1,200.00.
    amount         bigint NOT NULL CHECK (amount > 0),
    PRIMARY KEY (voyage_id, cabin_class_id, currency)
);

-- The price of one place on a trek.
CREATE TABLE trek_price (
    trek_id  uuid   NOT NULL REFERENCES trek (id) ON DELETE CASCADE,
    currency text   NOT NULL CHECK (currency IN ('CRD', 'EUR', 'USD')),
    amount   bigint NOT NULL CHECK (amount > 0), -- in hundredths, like fare
    PRIMARY KEY (trek_id, currency)
);

-- The engine sells at these prices; it never sets them.
GRANT SELECT ON fare, trek_price TO boldly_engine;

-- +goose Down
DROP TABLE trek_price;
DROP TABLE fare;
