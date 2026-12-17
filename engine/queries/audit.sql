-- Audit queries (ADR 0007). sqlc turns each "-- name:" block into a Go function in engine/internal/db.
-- Only an insert: the engine's database user may add audit records, never read, change or delete them.

-- name: InsertAuditRecord :exec
-- One record per business action. id and time are filled in by the database.
INSERT INTO audit_record (action, actor, authorized_by, target, via, trace_id)
VALUES (sqlc.arg(action), sqlc.arg(actor), sqlc.arg(authorized_by), sqlc.arg(target), sqlc.arg(via), sqlc.arg(trace_id));
