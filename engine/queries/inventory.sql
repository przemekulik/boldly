-- Inventory queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: ListVoyageAvailability :many
-- Cabins left per cabin class of one voyage, in the ship's order. Only the result leaves the database: held and
-- booked stay inside the engine.
SELECT i.cabin_class_id, (i.capacity - i.held - i.booked)::int AS cabins_left
FROM cabin_inventory i
JOIN cabin_class c ON c.id = i.cabin_class_id
WHERE i.voyage_id = sqlc.arg(voyage_id)
ORDER BY c.seq;

-- name: ListTrekAvailability :many
-- Places left per trek of one voyage, in the order the catalog lists them (ListTreks).
SELECT i.trek_id, (i.capacity - i.held - i.booked)::int AS places_left
FROM trek_inventory i
JOIN trek t ON t.id = i.trek_id
WHERE t.voyage_id = sqlc.arg(voyage_id)
ORDER BY t.port_call_seq, t.starts_at, t.id;

-- name: VoyageExists :one
-- Tells "no such voyage" apart from "a voyage without cabin classes" when ListVoyageAvailability finds no rows.
SELECT EXISTS (SELECT 1 FROM voyage WHERE id = sqlc.arg(id));

-- Placing a hold (ADR 0012). PlaceHold runs these in one transaction, in this order.

-- name: GetVoyageForHold :one
-- Whether the voyage can still be held, booked or cancelled: its status and when it leaves.
SELECT status, departs_at FROM voyage WHERE id = sqlc.arg(id);

-- name: CountVoyageCabinClasses :one
-- How many of the given cabin classes this voyage has. Fewer than asked for: some class isn't on its ship.
SELECT count(*)::int FROM cabin_inventory
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = ANY (sqlc.arg(cabin_class_ids)::uuid[]);

-- name: CountVoyageTreks :one
-- How many of the given treks this voyage has. Fewer than asked for: some trek belongs to another voyage, or to none.
SELECT count(*)::int FROM trek_inventory i
JOIN trek t ON t.id = i.trek_id
WHERE t.voyage_id = sqlc.arg(voyage_id) AND t.id = ANY (sqlc.arg(trek_ids)::uuid[]);

-- name: InsertHold :one
-- Adds the hold, expiring ttl_seconds from now. If this customer already used the key, adds nothing and returns no
-- row: the key belongs to an earlier action. When that earlier action is still in another transaction, Postgres
-- waits for it to finish before deciding, so two tries at once can't both get in.
INSERT INTO hold (customer_id, voyage_id, idempotency_key, currency, expires_at)
VALUES (sqlc.arg(customer_id), sqlc.arg(voyage_id), sqlc.arg(idempotency_key), sqlc.arg(currency),
        now() + make_interval(secs => sqlc.arg(ttl_seconds)::float8))
ON CONFLICT (customer_id, idempotency_key) DO NOTHING
RETURNING id, expires_at;

-- name: GetHoldByKey :one
-- The hold an earlier try with this key made, to compare it with a retry.
SELECT id, voyage_id, status, currency, expires_at, (expires_at <= now())::bool AS expired FROM hold
WHERE customer_id = sqlc.arg(customer_id) AND idempotency_key = sqlc.arg(idempotency_key);

-- name: GetHold :one
-- One hold of one customer. Another customer's hold gives no row, like one that doesn't exist. expired says whether its
-- time is up, which the status shows only after the hold-expiry loop released it.
SELECT id, voyage_id, status, currency, expires_at, (expires_at <= now())::bool AS expired FROM hold
WHERE id = sqlc.arg(id) AND customer_id = sqlc.arg(customer_id);

-- name: ListHoldCabins :many
-- The cabins a hold claims, one row per cabin class.
SELECT cabin_class_id, cabins, price FROM hold_cabin WHERE hold_id = sqlc.arg(hold_id) ORDER BY cabin_class_id;

-- name: ClaimCabins :execrows
-- Holds n more cabins of one class, only if that many are left. Returns 1 if it did, 0 if there wasn't room.
-- Check and change are one statement: Postgres locks the row while changing it, so a second request for the same
-- row waits and then checks again with the new numbers.
UPDATE cabin_inventory SET held = held + sqlc.arg(n)::int
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = sqlc.arg(cabin_class_id)
  AND capacity - held - booked >= sqlc.arg(n)::int;

-- name: InsertHoldCabin :exec
-- price is the price of one cabin.
INSERT INTO hold_cabin (hold_id, cabin_class_id, cabins, price)
VALUES (sqlc.arg(hold_id), sqlc.arg(cabin_class_id), sqlc.arg(cabins), sqlc.arg(price));

-- name: CountHoldGuestRoom :one
-- How many guests the hold's cabins have room for: the most places it may claim on one trek (ADR 0019 rule 5).
SELECT coalesce(sum(h.cabins * c.guests_per_cabin), 0)::bigint AS guests
FROM hold_cabin h
JOIN cabin_class c ON c.id = h.cabin_class_id
WHERE h.hold_id = sqlc.arg(hold_id);

-- name: ClaimTrekPlaces :execrows
-- Holds n more places on one trek, only if that many are left. Returns 1 if it did, 0 if there wasn't room; one
-- statement for the same reason as ClaimCabins.
UPDATE trek_inventory SET held = held + sqlc.arg(n)::int
WHERE trek_id = sqlc.arg(trek_id) AND capacity - held - booked >= sqlc.arg(n)::int;

-- name: InsertHoldTrek :exec
-- price is the price of one place.
INSERT INTO hold_trek (hold_id, trek_id, places, price)
VALUES (sqlc.arg(hold_id), sqlc.arg(trek_id), sqlc.arg(places), sqlc.arg(price));

-- name: ListHoldTreks :many
-- The trek places a hold claims, one row per trek.
SELECT trek_id, places, price FROM hold_trek WHERE hold_id = sqlc.arg(hold_id) ORDER BY trek_id;

-- Releasing expired holds (ADR 0012 rule 2). The hold-expiry loop runs these in one transaction per hold, in this
-- order, with ListHoldCabins and ListHoldTreks after the first.

-- name: LockExpiredHold :one
-- One active hold whose time is up, the longest-expired first, locked until the transaction ends. A hold another
-- transaction has locked (a second engine copy releasing it, or a customer confirming it) is skipped, not waited
-- for. The holds in skip are left out too: the ones that already failed in this round. No row: nothing left to
-- release. (coalesce: Go's nil slice arrives as NULL, and comparing with NULL would leave out every hold.)
SELECT id, customer_id, voyage_id FROM hold
WHERE status = 'active' AND expires_at <= now()
  AND id <> ALL (coalesce(sqlc.arg(skip)::uuid[], '{}'))
ORDER BY expires_at
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: ReleaseCabins :execrows
-- Gives n held cabins of one class back. Returns 1, or 0 if the counter row is missing. The table's CHECK refuses
-- going below 0 held.
UPDATE cabin_inventory SET held = held - sqlc.arg(n)::int
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = sqlc.arg(cabin_class_id);

-- name: ReleaseTrekPlaces :execrows
-- Gives n held places on one trek back. Returns 1, or 0 if the counter row is missing. The table's CHECK refuses
-- going below 0 held.
UPDATE trek_inventory SET held = held - sqlc.arg(n)::int
WHERE trek_id = sqlc.arg(trek_id);

-- name: ReleaseHold :execrows
-- Marks an active hold released. Returns 1, or 0 if it was no longer active.
UPDATE hold SET status = 'released'
WHERE id = sqlc.arg(id) AND status = 'active';

-- Confirming a hold (ADR 0017). inventory.ConfirmHold runs these in the booking module's transaction, in this order,
-- with GetVoyageForHold, ListHoldCabins and ListHoldTreks after the first.

-- name: LockHold :one
-- One hold of one customer, locked until the transaction ends. Another customer's hold gives no row, like one that
-- doesn't exist. If another transaction has the row locked (the hold-expiry loop, or a second confirm), this waits
-- for it and gives the row as that transaction left it.
SELECT voyage_id, currency, status, (expires_at <= now())::bool AS expired FROM hold
WHERE id = sqlc.arg(id) AND customer_id = sqlc.arg(customer_id)
FOR UPDATE;

-- name: BookHeldCabins :execrows
-- Moves n cabins of one class from held to booked; the cabins left stay the same. Returns 1, or 0 if the counter row
-- is missing.
UPDATE cabin_inventory SET held = held - sqlc.arg(n)::int, booked = booked + sqlc.arg(n)::int
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = sqlc.arg(cabin_class_id);

-- name: BookHeldTrekPlaces :execrows
-- Moves n places on one trek from held to booked, like BookHeldCabins.
UPDATE trek_inventory SET held = held - sqlc.arg(n)::int, booked = booked + sqlc.arg(n)::int
WHERE trek_id = sqlc.arg(trek_id);

-- name: MarkHoldConfirmed :execrows
-- Marks an active hold confirmed. Returns 1, or 0 if it was no longer active.
UPDATE hold SET status = 'confirmed'
WHERE id = sqlc.arg(id) AND status = 'active';

-- Returning what a cancelled booking had (ADR 0018). inventory.ReturnBooked runs these in the booking module's
-- transaction, after GetVoyageForHold.

-- name: ReturnBookedCabins :execrows
-- Puts n booked cabins of one class back on sale. Returns 1, or 0 if the counter row is missing. The table's CHECK
-- refuses going below 0 booked.
UPDATE cabin_inventory SET booked = booked - sqlc.arg(n)::int
WHERE voyage_id = sqlc.arg(voyage_id) AND cabin_class_id = sqlc.arg(cabin_class_id);

-- name: ReturnBookedTrekPlaces :execrows
-- Puts n booked places on one trek back on sale, like ReturnBookedCabins.
UPDATE trek_inventory SET booked = booked - sqlc.arg(n)::int
WHERE trek_id = sqlc.arg(trek_id);
