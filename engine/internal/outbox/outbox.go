// Package outbox adds events to the outbox table (ADR 0013): one row per meaningful change, saved in the same
// transaction as the change. Nothing reads the rows yet; in phase 8 a publisher sends them on as CloudEvents.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// Add adds one event: eventType is a glossary noun plus a past-tense verb (e.g. "hold.placed"), subject says what
// it is about (e.g. "hold:0193…"), and data is the event's content, any Go value that encoding/json can turn into
// a JSON object (typically a struct with json tags).
//
// q must be bound to the transaction that makes the change (q.WithTx(tx)), so the event and the change are saved
// together or not at all: no event about a change that was rolled back, and no change without its event.
//
// Example, inside PlaceHold's transaction:
//
//	if err := outbox.Add(ctx, qtx, "hold.placed", "hold:"+holdID, placed); err != nil { … }
func Add(ctx context.Context, q *db.Queries, eventType, subject string, data any) error {
	// any: the empty interface, which every Go type satisfies, so each event can bring its own struct.
	content, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("event %s %s to JSON: %w", eventType, subject, err)
	}
	err = q.InsertOutboxEvent(ctx, db.InsertOutboxEventParams{Type: eventType, Subject: subject, Data: content})
	if err != nil {
		return fmt.Errorf("add event %s %s: %w", eventType, subject, err)
	}
	return nil
}
