// Integration tests for the queries PlaceHold uses (engine/queries/inventory.sql): the ones whose answer carries a
// rule, not just data.

package inventory

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// constellationBerth is a cabin class of another ship, so not on the Tau Ceti voyage.
const constellationBerth = "00000004-0000-7000-8000-000000000004"

func TestClaimCabinsTakesOnlyWhatIsLeft(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	claim := func(n int32) int64 {
		t.Helper()
		changed, err := q.ClaimCabins(t.Context(), db.ClaimCabinsParams{N: n, VoyageID: tauCeti, CabinClassID: flagSuite})
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}

	// The Flag Suite has 2 cabins on this voyage.
	if got := claim(2); got != 1 {
		t.Errorf("claiming the last 2: got %d rows changed, want 1", got)
	}
	if got := claim(1); got != 0 {
		t.Errorf("claiming 1 more: got %d rows changed, want 0 (no room)", got)
	}
	left, err := q.ListVoyageAvailability(t.Context(), tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	if left[2].CabinClassID != flagSuite || left[2].CabinsLeft != 0 {
		t.Errorf("got %+v, want the Flag Suite with 0 left, not below", left[2])
	}
}

func TestInsertHoldWithUsedKeyGivesNoRow(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	params := db.InsertHoldParams{CustomerID: elena, VoyageID: tauCeti, IdempotencyKey: "key-1", TtlSeconds: 900}

	first, err := q.InsertHold(t.Context(), params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertHold(t.Context(), params); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("same key again: got %v, want no row (pgx.ErrNoRows)", err)
	}
	// GetHoldByKey finds the first hold, for comparing a retry with it.
	found, err := q.GetHoldByKey(t.Context(), db.GetHoldByKeyParams{CustomerID: elena, IdempotencyKey: "key-1"})
	if err != nil || found.ID != first.ID {
		t.Errorf("got %+v, %v; want the first hold %s", found, err, first.ID)
	}
}

func TestCountVoyageCabinClassesCountsOnlyThisShipsClasses(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	n, err := q.CountVoyageCabinClasses(t.Context(), db.CountVoyageCabinClassesParams{
		VoyageID:      tauCeti,
		CabinClassIds: []string{berth, flagSuite, constellationBerth},
	})
	if err != nil || n != 2 {
		t.Errorf("got %d, %v; want 2 (the other ship's class doesn't count)", n, err)
	}
}
