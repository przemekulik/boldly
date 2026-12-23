-- The engine's database user may change only a hold's status, as with bookings (migration 00007). 00005 let it change
-- everything in a hold, but a hold's cabins, prices and times are fixed once it is placed.

-- +goose Up
REVOKE UPDATE ON hold, hold_cabin FROM boldly_engine;
GRANT UPDATE (status) ON hold TO boldly_engine;

-- +goose Down
REVOKE UPDATE (status) ON hold FROM boldly_engine;
GRANT UPDATE ON hold, hold_cabin TO boldly_engine;
