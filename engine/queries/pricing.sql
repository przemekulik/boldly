-- Pricing queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: ListVoyageFares :many
-- One row per cabin class and currency, the classes in the ship's order.
SELECT f.cabin_class_id, f.currency, f.amount
FROM fare f
JOIN cabin_class c ON c.id = f.cabin_class_id
WHERE f.voyage_id = sqlc.arg(voyage_id)
ORDER BY c.seq, f.currency;

-- name: ListVoyageTrekPrices :many
-- One row per trek and currency, the treks in the order the catalog lists them (ListTreks).
SELECT p.trek_id, p.currency, p.amount
FROM trek_price p
JOIN trek t ON t.id = p.trek_id
WHERE t.voyage_id = sqlc.arg(voyage_id)
ORDER BY t.port_call_seq, t.starts_at, t.id, p.currency;
