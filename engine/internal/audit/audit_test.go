// Integration tests for Write and WriteByEngine (audit.go): what lands in audit_record, and that it lands only
// with its change.

package audit

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	"github.com/przemekulik/boldly/internal/caller"
)

var elena = caller.Caller{CustomerID: "00000005-0000-7000-8000-000000000001", Via: caller.ViaREST}

// withTraceID returns ctx carrying a request's trace, as the engine's access log attaches one to every request.
func withTraceID(ctx context.Context, id string) context.Context {
	traceID, _ := trace.TraceIDFromHex(id)
	return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID}))
}

// writeInTx writes one record in a transaction and commits it, or rolls it back when commit is false.
func writeInTx(ctx context.Context, t *testing.T, engine *pgxpool.Pool, commit bool) {
	t.Helper()
	tx, err := engine.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Rollback undoes everything when there was no commit, and does nothing after one; its error only says which.
	defer func() { _ = tx.Rollback(ctx) }()

	if err := Write(ctx, db.New(engine).WithTx(tx), elena, "hold.place", "hold:test"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if commit {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWriteInCommittedTransactionGivesOneFullRecord(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)
	ctx := withTraceID(t.Context(), "4bf92f3577b34da6a3ce929d0e0e4736")

	writeInTx(ctx, t, engine, true)

	// The engine's user may not read audit records, so the owner reads them.
	var action, actor, authorizedBy, target, via, traceID string
	err := testdb.Owner(t, engine).QueryRow(ctx,
		"SELECT action, actor, authorized_by, target, via, trace_id FROM audit_record").
		Scan(&action, &actor, &authorizedBy, &target, &via, &traceID)
	if err != nil {
		t.Fatal(err) // also when there is no record at all
	}
	want := "customer:" + elena.CustomerID
	if action != "hold.place" || actor != want || authorizedBy != want || target != "hold:test" || via != "rest" ||
		traceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("got %s %s %s %s %s %s, want hold.place, %s twice, hold:test, rest and the request's trace id",
			action, actor, authorizedBy, target, via, traceID, want)
	}
}

func TestWriteInRolledBackTransactionLeavesNoRecord(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)

	writeInTx(t.Context(), t, engine, false)

	var n int
	if err := testdb.Owner(t, engine).QueryRow(t.Context(), "SELECT count(*) FROM audit_record").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("got %d audit records, want 0: a rolled-back change must leave no record", n)
	}
}

func TestWriteByEngineGivesEngineTaskAsActorAndNoTrace(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)
	ctx := t.Context() // no request, so no trace: as in the engine's own background work

	tx, err := engine.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := WriteByEngine(ctx, db.New(engine).WithTx(tx), "hold-expiry", "hold.release", "hold:test"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var action, actor, authorizedBy, target, via, traceID string
	err = testdb.Owner(t, engine).QueryRow(ctx,
		"SELECT action, actor, authorized_by, target, via, trace_id FROM audit_record").
		Scan(&action, &actor, &authorizedBy, &target, &via, &traceID)
	if err != nil {
		t.Fatal(err)
	}
	if action != "hold.release" || actor != "engine:hold-expiry" || authorizedBy != "engine:hold-expiry" ||
		target != "hold:test" || via != "engine" || traceID != "00000000000000000000000000000000" {
		t.Errorf("got %s %s %s %s %s %s, want hold.release, engine:hold-expiry twice, hold:test, engine and 32 zeros",
			action, actor, authorizedBy, target, via, traceID)
	}
}
