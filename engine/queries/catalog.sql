-- Catalog queries. sqlc turns each "-- name:" block into a Go function in engine/internal/db.

-- name: ListVoyages :many
-- One page, soonest departure first. Keyset pagination: pass the last row's
-- (departs_at, id) to get the rows after it.
SELECT sqlc.embed(v), sqlc.embed(s)
FROM voyage v
JOIN starship s ON s.id = v.starship_id
WHERE (v.departs_at, v.id) > (sqlc.arg(after_departs_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY v.departs_at, v.id
LIMIT sqlc.arg(page_size);

-- name: GetVoyage :one
SELECT sqlc.embed(v), sqlc.embed(s)
FROM voyage v
JOIN starship s ON s.id = v.starship_id
WHERE v.id = sqlc.arg(id);

-- name: ListDestinations :many
-- Several destinations in one round trip: where voyages start and end.
SELECT *
FROM destination
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListPortCalls :many
-- Port calls for many voyages in one round trip (avoids one query per voyage).
SELECT pc.voyage_id, pc.seq, pc.arrives_at, pc.departs_at, sqlc.embed(d)
FROM port_call pc
JOIN destination d ON d.id = pc.destination_id
WHERE pc.voyage_id = ANY(sqlc.arg(voyage_ids)::uuid[])
ORDER BY pc.voyage_id, pc.seq;

-- name: ListTreks :many
-- Treks for many voyages in one round trip, each with its type, soonest first within each port call.
SELECT sqlc.embed(t), sqlc.embed(tt)
FROM trek t
JOIN trek_type tt ON tt.id = t.trek_type_id
WHERE t.voyage_id = ANY(sqlc.arg(voyage_ids)::uuid[])
ORDER BY t.voyage_id, t.port_call_seq, t.starts_at, t.id;

-- name: ListCabinClasses :many
-- Cabin classes for many starships in one round trip, each ship's simplest first.
SELECT *
FROM cabin_class
WHERE starship_id = ANY(sqlc.arg(starship_ids)::uuid[])
ORDER BY starship_id, seq;
