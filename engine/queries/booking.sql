-- Booking queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: InsertBooking :one
-- Adds a booking. If the reference is already taken, adds nothing and returns no row, so the caller can try another
-- one: an error instead would make Postgres refuse everything else in the transaction.
INSERT INTO booking (reference, customer_id, voyage_id, hold_id, idempotency_key)
VALUES (sqlc.arg(reference), sqlc.arg(customer_id), sqlc.arg(voyage_id), sqlc.arg(hold_id), sqlc.arg(idempotency_key))
ON CONFLICT (reference) DO NOTHING
RETURNING id, reference, confirmed_at;
