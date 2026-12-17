// Integration tests for the engine's own database user (boldly_engine): it may do exactly what the migrations grant
// (migration 00004), so audit records are append-only (ADR 0007) whatever the engine's code does.

package main

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// One audit record, as the engine will write it (placeholders for actor and authorized_by until phase 6).
const insertAudit = `INSERT INTO audit_record (action, actor, authorized_by, target, via, trace_id)
	VALUES ('hold.place', 'anonymous', 'anonymous', 'hold:test', 'rest', '4bf92f3577b34da6a3ce929d0e0e4736')`

func TestEngineUserAddsAuditRecordsAndEvents(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)
	ctx := t.Context()

	if _, err := engine.Exec(ctx, insertAudit); err != nil {
		t.Fatalf("add audit record: %v", err)
	}
	if _, err := engine.Exec(ctx, `INSERT INTO outbox (type, subject, data) VALUES ('hold.placed', 'hold:test', '{}')`); err != nil {
		t.Fatalf("add outbox row: %v", err)
	}

	// The engine's user can't read them back (next test), so the owner checks they are there.
	var audits, events int
	if err := testdb.Owner(t, engine).QueryRow(ctx,
		"SELECT (SELECT count(*) FROM audit_record), (SELECT count(*) FROM outbox)").Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits != 1 || events != 1 {
		t.Errorf("got %d audit records and %d outbox rows, want 1 and 1", audits, events)
	}
}

func TestEngineUserCannotTouchWhatItMayNot(t *testing.T) {
	tests := []struct {
		name string
		stmt string
	}{
		{name: "changing an audit record is refused", stmt: "UPDATE audit_record SET action = 'nothing.happened'"},
		{name: "deleting an audit record is refused", stmt: "DELETE FROM audit_record"},
		{name: "reading audit records is refused", stmt: "SELECT count(*) FROM audit_record"},
		{name: "changing an outbox row is refused", stmt: "UPDATE outbox SET type = 'nothing.happened'"},
		{name: "deleting outbox rows is refused", stmt: "DELETE FROM outbox"},
		{name: "touching the migration record is refused", stmt: "DELETE FROM goose_db_version"},
		{name: "dropping a table is refused", stmt: "DROP TABLE customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := testdb.New(t, testdb.Seeded)
			if _, err := engine.Exec(t.Context(), insertAudit); err != nil {
				t.Fatal(err) // so there is a record to try to change or delete
			}

			_, err := engine.Exec(t.Context(), tt.stmt)

			// 42501: insufficient_privilege. DROP fails with 42501 too: only a table's owner may drop it.
			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != "42501" {
				t.Errorf("got %v, want permission denied (42501)", err)
			}
		})
	}
}
