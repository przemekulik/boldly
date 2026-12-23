// Integration tests for ReturnCabins (return_cabins.go), against a test database.

package inventory

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// returnCabins runs ReturnCabins on the Tau Ceti voyage in a transaction of its own, as the booking module will:
// commit on success, else rollback.
func returnCabins(t *testing.T, pool *pgxpool.Pool, cabins []BookedCabins) error {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := ReturnCabins(t.Context(), db.New(tx), tauCeti, cabins); err != nil {
		return err
	}
	return tx.Commit(t.Context())
}

// Each case returns cabins after Elena booked 2 Berths and 1 Flag Suite.
func TestReturnCabins(t *testing.T) {
	theirs := []BookedCabins{{CabinClassID: berth, Cabins: 2}, {CabinClassID: flagSuite, Cabins: 1}}
	errAny := errors.New("any error") // for faults on our side, which have no name
	tests := []struct {
		name       string
		setup      string // SQL run after booking; "" for nothing
		cabins     []BookedCabins
		wantErr    error // nil for success
		wantBooked int
	}{
		{name: "booked cabins are free again", cabins: theirs, wantBooked: 0},
		{name: "cabins of a cancelled voyage are returned too", cabins: theirs, wantBooked: 0,
			setup: "UPDATE voyage SET status = 'cancelled'"},
		{name: "departed voyage is refused", cabins: theirs, wantErr: ErrVoyageDeparted, wantBooked: 3,
			setup: "UPDATE voyage SET departs_at = now() - interval '1 second'"},
		{name: "completed voyage is refused", cabins: theirs, wantErr: ErrVoyageDeparted, wantBooked: 3,
			setup: "UPDATE voyage SET status = 'completed'"},
		{name: "more cabins than are booked is an error, and undoes the Berths", wantErr: errAny, wantBooked: 3,
			cabins: []BookedCabins{{CabinClassID: berth, Cabins: 2}, {CabinClassID: flagSuite, Cabins: 2}}},
		{name: "class of another ship is an error, and undoes the Berths", wantErr: errAny, wantBooked: 3,
			cabins: []BookedCabins{{CabinClassID: berth, Cabins: 2}, {CabinClassID: constellationBerth, Cabins: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			if _, err := confirm(t, pool, elena, placeActive(t, svc)); err != nil {
				t.Fatal(err)
			}
			if tt.setup != "" {
				if _, err := pool.Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}

			err := returnCabins(t, pool, tt.cabins)

			switch {
			case tt.wantErr == errAny:
				if err == nil || errors.Is(err, ErrVoyageDeparted) {
					t.Errorf("got %v, want an error about the counters", err)
				}
			case !errors.Is(err, tt.wantErr):
				t.Errorf("got %v, want %v", err, tt.wantErr)
			}
			if held, booked := counters(t, pool); held != 0 || booked != tt.wantBooked {
				t.Errorf("got %d held and %d booked, want 0 and %d", held, booked, tt.wantBooked)
			}
		})
	}
}
