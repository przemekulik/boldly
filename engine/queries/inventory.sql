-- Inventory queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: ListVoyageAvailability :many
-- Cabins left per cabin class of one voyage, in the ship's order. Only the result leaves the database: held and
-- booked stay inside the engine.
SELECT i.cabin_class_id, (i.capacity - i.held - i.booked)::int AS cabins_left
FROM cabin_inventory i
JOIN cabin_class c ON c.id = i.cabin_class_id
WHERE i.voyage_id = sqlc.arg(voyage_id)
ORDER BY c.seq;

-- name: VoyageExists :one
-- Tells "no such voyage" apart from "a voyage without cabin classes" when ListVoyageAvailability finds no rows.
SELECT EXISTS (SELECT 1 FROM voyage WHERE id = sqlc.arg(id));

-- Placing a hold (ADR 0012). PlaceHold runs these in one transaction, in this order.

-- name: GetVoyageForHold :one
-- Whether the voyage can still be held: its status and when it leaves.
SELECT status, departs_at FROM voyage WHERE id = sqlc.arg(id);

-- name: CountVoyageCabinClasses :one
-- How many of the given cabin classes this voyage has. Fewer than asked for: some class isn't on its ship.
SELECT count(*)::int FROM cabin_inventory
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = ANY (sqlc.arg(cabin_class_ids)::uuid[]);

-- name: InsertHold :one
-- Adds the hold, expiring ttl_seconds from now. If this customer already used the key, adds nothing and returns no
-- row: the key belongs to an earlier action. When that earlier action is still in another transaction, Postgres
-- waits for it to finish before deciding, so two tries at once can't both get in.
INSERT INTO hold (customer_id, voyage_id, idempotency_key, expires_at)
VALUES (sqlc.arg(customer_id), sqlc.arg(voyage_id), sqlc.arg(idempotency_key),
        now() + make_interval(secs => sqlc.arg(ttl_seconds)::float8))
ON CONFLICT (customer_id, idempotency_key) DO NOTHING
RETURNING id, expires_at;

-- name: GetHoldByKey :one
-- The hold an earlier try with this key made, to compare it with a retry.
SELECT id, voyage_id, expires_at FROM hold
WHERE customer_id = sqlc.arg(customer_id) AND idempotency_key = sqlc.arg(idempotency_key);

-- name: ListHoldCabins :many
-- The cabins a hold claims, one row per cabin class.
SELECT cabin_class_id, cabins FROM hold_cabin WHERE hold_id = sqlc.arg(hold_id) ORDER BY cabin_class_id;

-- name: ClaimCabins :execrows
-- Holds n more cabins of one class, only if that many are left. Returns 1 if it did, 0 if there wasn't room.
-- Check and change are one statement: Postgres locks the row while changing it, so a second request for the same
-- row waits and then checks again with the new numbers.
UPDATE cabin_inventory SET held = held + sqlc.arg(n)::int
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = sqlc.arg(cabin_class_id)
  AND capacity - held - booked >= sqlc.arg(n)::int;

-- name: InsertHoldCabin :exec
INSERT INTO hold_cabin (hold_id, cabin_class_id, cabins)
VALUES (sqlc.arg(hold_id), sqlc.arg(cabin_class_id), sqlc.arg(cabins));
