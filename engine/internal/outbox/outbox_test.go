// Integration tests for Add (outbox.go): what lands in the outbox, and that it lands only with its change.

package outbox

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// placed stands in for an event's content; the json tags give the field names in the stored JSON.
type placed struct {
	HoldID string `json:"holdId"`
	Cabins int    `json:"cabins"`
}

// addInTx adds data as one event in a transaction and commits it, or rolls it back when commit is false.
// It returns Add's error.
func addInTx(ctx context.Context, t *testing.T, engine *pgxpool.Pool, data any, commit bool) error {
	t.Helper()
	tx, err := engine.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Rollback undoes everything when there was no commit, and does nothing after one; its error only says which.
	defer func() { _ = tx.Rollback(ctx) }()

	if err := Add(ctx, db.New(engine).WithTx(tx), "hold.placed", "hold:test", data); err != nil {
		return err
	}
	if commit {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return nil
}

// events counts the outbox rows; the owner counts, because the engine's user may not read them.
func events(ctx context.Context, t *testing.T, engine *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := testdb.Owner(t, engine).QueryRow(ctx, "SELECT count(*) FROM outbox").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAddInCommittedTransactionGivesOneEventWithJSONContent(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)
	ctx := t.Context()

	if err := addInTx(ctx, t, engine, placed{HoldID: "test", Cabins: 2}, true); err != nil {
		t.Fatal(err)
	}

	var eventType, subject string
	var cabins int
	// data->>'cabins': Postgres reads one field out of the stored JSON, so this checks it is real JSON.
	err := testdb.Owner(t, engine).QueryRow(ctx, "SELECT type, subject, (data->>'cabins')::int FROM outbox").
		Scan(&eventType, &subject, &cabins)
	if err != nil {
		t.Fatal(err) // also when there is no event at all
	}
	if eventType != "hold.placed" || subject != "hold:test" || cabins != 2 {
		t.Errorf("got %s %s cabins %d, want hold.placed hold:test cabins 2", eventType, subject, cabins)
	}
}

func TestAddInRolledBackTransactionLeavesNoEvent(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)

	if err := addInTx(t.Context(), t, engine, placed{HoldID: "test", Cabins: 2}, false); err != nil {
		t.Fatal(err)
	}
	if n := events(t.Context(), t, engine); n != 0 {
		t.Errorf("got %d events, want 0: a rolled-back change must leave no event", n)
	}
}

func TestAddWithContentThatIsNotJSONGivesErrorAndNoEvent(t *testing.T) {
	engine := testdb.New(t, testdb.Seeded)

	// A channel has no JSON form, so encoding/json refuses it.
	if err := addInTx(t.Context(), t, engine, make(chan int), true); err == nil {
		t.Error("got no error, want one for content that can't be JSON")
	}
	if n := events(t.Context(), t, engine); n != 0 {
		t.Errorf("got %d events, want 0", n)
	}
}
