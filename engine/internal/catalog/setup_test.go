// Setup for all tests in this folder: a test database (see engine/internal/testdb),
// plus small helpers the test files here share.

package catalog

import (
	"flag"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// TestMain runs once for the whole package, around all the TestXxx functions.
func TestMain(m *testing.M) {
	flag.Parse() // needed before testing.Short() can be read
	stop := testdb.Start()
	code := m.Run() // ← runs every TestXxx function in this package; 0 = all passed
	stop()
	os.Exit(code)
}

// --- Helpers ---

// newService gives one test a Service on its own fresh database, copied from a template.
// Its log lines are thrown away; a test that checks them creates its own Service.
func newService(t *testing.T, template string) (*Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t, template)
	return NewService(db.New(pool), slog.New(slog.DiscardHandler)), pool
}

// day mirrors the seed's pg_temp.d(days, time): the tests' fixed today + days, at hh:mm UTC.
func day(t *testing.T, days int, hhmm string) time.Time {
	t.Helper()
	at, err := time.Parse("15:04", hhmm)
	if err != nil {
		t.Fatalf("day: %q is not a time like 09:00", hhmm)
	}
	y, m, d := testdb.Today.Date()
	return time.Date(y, m, d+days, at.Hour(), at.Minute(), 0, 0, time.UTC)
}

// ts returns a timestamp and its GSD string, the pair every date in the API has.
func ts(t time.Time) (*timestamppb.Timestamp, string) { return timestamppb.New(t), gsd.Format(t) }
