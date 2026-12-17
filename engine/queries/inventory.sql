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
