-- What a booking costs: the currency and prices of the hold it was made from (ADR 0020 rule 3).
--
-- Every booking has a hold with prices, so bookings that already exist get theirs from it. That takes three steps: add
-- the columns empty, fill them, then forbid empty ones.

-- +goose Up
ALTER TABLE booking ADD COLUMN currency text CHECK (currency IN ('CRD', 'EUR', 'USD'));

-- The price of one cabin, or one place, in the booking's currency and in hundredths, as in hold_cabin and hold_trek.
ALTER TABLE booking_cabin ADD COLUMN price bigint CHECK (price > 0);
ALTER TABLE booking_trek ADD COLUMN price bigint CHECK (price > 0);

UPDATE booking b SET currency = h.currency FROM hold h WHERE h.id = b.hold_id;
UPDATE booking_cabin bc SET price = hc.price
FROM booking b JOIN hold_cabin hc ON hc.hold_id = b.hold_id
WHERE b.id = bc.booking_id AND hc.cabin_class_id = bc.cabin_class_id;
UPDATE booking_trek bt SET price = ht.price
FROM booking b JOIN hold_trek ht ON ht.hold_id = b.hold_id
WHERE b.id = bt.booking_id AND ht.trek_id = bt.trek_id;

ALTER TABLE booking ALTER COLUMN currency SET NOT NULL;
ALTER TABLE booking_cabin ALTER COLUMN price SET NOT NULL;
ALTER TABLE booking_trek ALTER COLUMN price SET NOT NULL;

-- +goose Down
ALTER TABLE booking_trek DROP COLUMN price;
ALTER TABLE booking_cabin DROP COLUMN price;
ALTER TABLE booking DROP COLUMN currency;
