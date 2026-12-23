// Package audit writes audit records (ADR 0007): one per business action, saying who did what, through which
// adapter, in which request, or that the engine did it by itself. It is the one place where the caller of an engine
// call becomes the record's actor and authorized_by, so when real identities arrive (phase 6) only this file changes.
package audit

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/trace"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/internal/caller"
)

// Write adds one audit record: c did action (e.g. "hold.place") to target (type and id, never contents, e.g.
// "hold:0193…").
//
// q must be bound to the transaction that makes the change (q.WithTx(tx)), so the record and the change are saved
// together or not at all. A record written outside it could say something happened that was then rolled back.
//
// Example, inside PlaceHold's transaction:
//
//	if err := audit.Write(ctx, qtx, c, "hold.place", "hold:"+holdID); err != nil { … }
func Write(ctx context.Context, q *db.Queries, c caller.Caller, action, target string) error {
	// shortcut: until sign-in exists, every caller is a customer acting for themselves, so actor and
	// authorized_by are the same. With real identities they can differ, e.g. the AI concierge acting with a
	// customer's rights (#20).
	who := "customer:" + c.CustomerID
	return insert(ctx, q, action, who, who, target, c.Via)
}

// viaEngine is the via of the engine's own actions: no request came through an adapter.
const viaEngine = "engine"

// WriteByEngine adds one audit record for something the engine did by itself, with no request and no person behind
// it (ADR 0007): task names the engine task that acted (e.g. "hold-expiry"), and becomes actor and authorized_by
// "engine:<task>". Like Write, q must be bound to the transaction that makes the change.
func WriteByEngine(ctx context.Context, q *db.Queries, task, action, target string) error {
	who := "engine:" + task
	return insert(ctx, q, action, who, who, target, viaEngine)
}

// insert writes the record for Write and WriteByEngine.
func insert(ctx context.Context, q *db.Queries, action, actor, authorizedBy, target, via string) error {
	err := q.InsertAuditRecord(ctx, db.InsertAuditRecordParams{
		Action:       action,
		Actor:        actor,
		AuthorizedBy: authorizedBy,
		Target:       target,
		Via:          via,
		// The request's trace id, attached to ctx when the request arrived (internal/telemetry). It links this
		// record to the request's log lines. A ctx without one gives 32 zeros, which no real trace has: the
		// engine's own actions get zeros until phase 5 gives them their own trace.
		TraceID: trace.SpanContextFromContext(ctx).TraceID().String(),
	})
	if err != nil {
		return fmt.Errorf("write audit record %s %s: %w", action, target, err)
	}
	return nil
}
