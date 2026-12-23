-- The prices a guest was promised, fixed when the hold is placed (ADR 0020 rules 3 and 4).
--
-- The new columns have no default, because no value would be right for a hold made before prices existed: this fails on
-- a database that has holds. Until Boldly runs anywhere for real, the way out is task demo:reset.

-- +goose Up
ALTER TABLE hold ADD COLUMN currency text NOT NULL CHECK (currency IN ('CRD', 'EUR', 'USD'));

-- The price of one cabin, or one place, in the hold's currency and in hundredths (like fare). The total isn't stored,
-- so it can't disagree with the lines.
ALTER TABLE hold_cabin ADD COLUMN price bigint NOT NULL CHECK (price > 0);
ALTER TABLE hold_trek ADD COLUMN price bigint NOT NULL CHECK (price > 0);

-- +goose Down
ALTER TABLE hold_trek DROP COLUMN price;
ALTER TABLE hold_cabin DROP COLUMN price;
ALTER TABLE hold DROP COLUMN currency;
