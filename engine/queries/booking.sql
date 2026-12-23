-- Booking queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: InsertBooking :one
-- Adds a booking. If the reference is already taken, adds nothing and returns no row, so the caller can try another
-- one: an error instead would make Postgres refuse everything else in the transaction.
INSERT INTO booking (reference, customer_id, voyage_id, hold_id, idempotency_key, currency)
VALUES (sqlc.arg(reference), sqlc.arg(customer_id), sqlc.arg(voyage_id), sqlc.arg(hold_id), sqlc.arg(idempotency_key),
    sqlc.arg(currency))
ON CONFLICT (reference) DO NOTHING
RETURNING *;

-- name: InsertBookingCabin :exec
INSERT INTO booking_cabin (booking_id, cabin_class_id, cabins, price)
VALUES (sqlc.arg(booking_id), sqlc.arg(cabin_class_id), sqlc.arg(cabins), sqlc.arg(price));

-- name: InsertBookingTrek :exec
INSERT INTO booking_trek (booking_id, trek_id, places, price)
VALUES (sqlc.arg(booking_id), sqlc.arg(trek_id), sqlc.arg(places), sqlc.arg(price));

-- name: InsertTraveller :exec
-- An empty family name means none, which the table stores as NULL.
INSERT INTO traveller (booking_id, seq, given_name, family_name)
VALUES (sqlc.arg(booking_id), sqlc.arg(seq), sqlc.arg(given_name), nullif(sqlc.arg(family_name)::text, ''));

-- name: CountBookingGuestRoom :one
-- How many guests the booking's cabins have room for, over all its cabin classes.
SELECT coalesce(sum(b.cabins * c.guests_per_cabin), 0)::bigint
FROM booking_cabin b
JOIN cabin_class c ON c.id = b.cabin_class_id
WHERE b.booking_id = sqlc.arg(booking_id);

-- name: GetBookingByHold :one
-- The booking a hold became, to compare it with a retry.
SELECT * FROM booking WHERE hold_id = sqlc.arg(hold_id);

-- name: GetBooking :one
-- The customer's booking. No row if it doesn't exist or belongs to another customer.
SELECT * FROM booking WHERE reference = sqlc.arg(reference) AND customer_id = sqlc.arg(customer_id);

-- name: LockBooking :one
-- Like GetBooking, but locked until the transaction ends: of two requests to cancel it, the second waits here and
-- then reads what the first one saved.
SELECT * FROM booking
WHERE reference = sqlc.arg(reference) AND customer_id = sqlc.arg(customer_id)
FOR UPDATE;

-- name: MarkBookingCancelled :one
-- Returns the booking as it is now, or no row if it was already cancelled.
UPDATE booking SET status = 'cancelled', cancelled_at = now()
WHERE id = sqlc.arg(id) AND status = 'confirmed'
RETURNING *;

-- name: ListBookingCabins :many
-- One row per cabin class, in class ID order.
SELECT cabin_class_id, cabins, price FROM booking_cabin
WHERE booking_id = sqlc.arg(booking_id) ORDER BY cabin_class_id;

-- name: ListBookingTreks :many
-- One row per trek, in trek ID order.
SELECT trek_id, places, price FROM booking_trek WHERE booking_id = sqlc.arg(booking_id) ORDER BY trek_id;

-- name: ListTravellers :many
-- In the order the customer gave them. No family name comes back as ''.
SELECT given_name, coalesce(family_name, '')::text AS family_name FROM traveller
WHERE booking_id = sqlc.arg(booking_id) ORDER BY seq;
