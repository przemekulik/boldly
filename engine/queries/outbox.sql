-- Outbox queries (ADR 0013). sqlc turns each "-- name:" block into a Go function in engine/internal/db.
-- Only an insert for now: the publisher that reads and sends the rows comes in phase 8.

-- name: InsertOutboxEvent :exec
-- One event. id (subscribers use it to skip duplicates) and time are filled in by the database.
INSERT INTO outbox (type, subject, data)
VALUES (sqlc.arg(type), sqlc.arg(subject), sqlc.arg(data));
