// Integration tests for ReturnBooked (return_booked.go), against a test database.

package inventory

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// returnBooked runs ReturnBooked on the Cygnus X-1 voyage in a transaction of its own, as the booking module will:
// commit on success, else rollback.
func returnBooked(t *testing.T, pool *pgxpool.Pool, cabins []BookedCabins, treks []BookedTrek) error {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := ReturnBooked(t.Context(), db.New(tx), tauCeti, cabins, treks); err != nil {
		return err
	}
	return tx.Commit(t.Context())
}

// Each case returns cabins after Elena booked 2 Berths and 1 Flag Suite.
func TestReturnBookedCabins(t *testing.T) {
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

			err := returnBooked(t, pool, tt.cabins, nil)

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

// Each case returns the Flag Suite and trek places after Elena booked 1 Flag Suite and 2 places on the spacewalk.
func TestReturnBookedTreks(t *testing.T) {
	tests := []struct {
		name       string
		treks      []BookedTrek
		wantErr    bool
		wantCabins int // cabins still booked
		wantPlaces int // trek places still booked
	}{
		{name: "booked places are free again", treks: []BookedTrek{{TrekID: spacewalk, Places: 2}}},
		{name: "more places than are booked is an error, and undoes the cabin", wantErr: true, wantCabins: 1, wantPlaces: 2,
			treks: []BookedTrek{{TrekID: spacewalk, Places: 3}}},
		{name: "unknown trek is an error, and undoes the cabin", wantErr: true, wantCabins: 1, wantPlaces: 2,
			treks: []BookedTrek{{TrekID: "00000006-0000-7000-8000-000000000099", Places: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			hold, err := place(t, svc, elena, suiteAndTrek(spacewalk, 2))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := confirm(t, pool, elena, hold.GetId()); err != nil {
				t.Fatal(err)
			}

			err = returnBooked(t, pool, []BookedCabins{{CabinClassID: flagSuite, Cabins: 1}}, tt.treks)

			if (err != nil) != tt.wantErr {
				t.Errorf("got %v, want an error: %t", err, tt.wantErr)
			}
			_, cabins := counters(t, pool)
			held, places := trekCounters(t, pool)
			if cabins != tt.wantCabins || places != tt.wantPlaces || held != 0 {
				t.Errorf("got %d cabins and %d places booked, %d held; want %d, %d and 0",
					cabins, places, held, tt.wantCabins, tt.wantPlaces)
			}
		})
	}
}
