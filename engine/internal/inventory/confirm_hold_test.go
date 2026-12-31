// Integration tests for ConfirmHold (confirm_hold.go), against a test database.

package inventory

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// confirm runs ConfirmHold in a transaction of its own, as the booking module will: commit on success, else rollback.
func confirm(t *testing.T, pool *pgxpool.Pool, customer, hold string) (ConfirmedHold, error) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		return ConfirmedHold{}, err
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	confirmed, err := ConfirmHold(t.Context(), db.New(tx), customer, hold)
	if err != nil {
		return ConfirmedHold{}, err
	}
	return confirmed, tx.Commit(t.Context())
}

// placeActive places Elena's hold on 2 Berths and 1 Flag Suite, with 15 minutes to go, and returns its ID.
func placeActive(t *testing.T, svc *Service) string {
	t.Helper()
	hold, err := place(t, svc, elena, berthsAndSuite())
	if err != nil {
		t.Fatal(err)
	}
	return hold.GetId()
}

// counters gives held and booked, summed over all classes of the Cygnus X-1 voyage.
func counters(t *testing.T, pool *pgxpool.Pool) (held, booked int) {
	t.Helper()
	err := pool.QueryRow(t.Context(), "SELECT sum(held), sum(booked) FROM cabin_inventory WHERE voyage_id = $1", tauCeti).
		Scan(&held, &booked)
	if err != nil {
		t.Fatal(err)
	}
	return held, booked
}

// trekCounters gives held and booked, summed over all treks.
func trekCounters(t *testing.T, pool *pgxpool.Pool) (held, booked int) {
	t.Helper()
	err := pool.QueryRow(t.Context(), "SELECT sum(held), sum(booked) FROM trek_inventory").Scan(&held, &booked)
	if err != nil {
		t.Fatal(err)
	}
	return held, booked
}

func TestConfirmHoldMovesCabinsFromHeldToBooked(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeActive(t, svc)

	got, err := confirm(t, pool, elena, id)
	if err != nil {
		t.Fatal(err)
	}

	wantCabins := []BookedCabins{
		{CabinClassID: berth, Cabins: 2, Price: 1200_00}, {CabinClassID: flagSuite, Cabins: 1, Price: 7500_00},
	}
	if got.VoyageID != tauCeti || got.Currency != "EUR" || !slices.Equal(got.Cabins, wantCabins) {
		t.Errorf("got %+v, want voyage %s, EUR and %+v", got, tauCeti, wantCabins)
	}
	if s := holdStatus(t, pool, id); s != "confirmed" {
		t.Errorf("got status %s, want confirmed", s)
	}
	if held, booked := counters(t, pool); held != 0 || booked != 3 {
		t.Errorf("got %d held and %d booked, want 0 and 3", held, booked)
	}
	if b, f := cabinsLeft(t, svc, berth), cabinsLeft(t, svc, flagSuite); b != 28 || f != 1 {
		t.Errorf("got %d Berths and %d Flag Suites left, want 28 and 1: the same as while held", b, f)
	}
}

func TestConfirmHoldRefusals(t *testing.T) {
	const noSuchHold = "00000009-0000-7000-8000-000000000099"
	tests := []struct {
		name     string
		setup    string // SQL run after placing the hold; "" for nothing
		customer string
		hold     string // "" for the hold just placed
		wantErr  error
	}{
		{name: "unknown hold gives not found", customer: elena, hold: noSuchHold, wantErr: ErrHoldNotFound},
		{name: "another customer's hold gives not found", customer: dask, wantErr: ErrHoldNotFound},
		{name: "released hold gives expired", customer: elena,
			setup: "UPDATE hold SET status = 'released'", wantErr: ErrHoldExpired},
		{name: "expired hold not released yet gives expired", customer: elena,
			setup:   "UPDATE hold SET created_at = now() - interval '20 minutes', expires_at = now() - interval '1 second'",
			wantErr: ErrHoldExpired},
		{name: "confirmed hold gives already confirmed", customer: elena,
			setup: "UPDATE hold SET status = 'confirmed'", wantErr: ErrHoldConfirmed},
		{name: "confirmed hold past its expiry still gives already confirmed", customer: elena,
			setup: `UPDATE hold SET status = 'confirmed',
				created_at = now() - interval '20 minutes', expires_at = now() - interval '1 second'`,
			wantErr: ErrHoldConfirmed},
		{name: "cancelled voyage gives voyage closed", customer: elena,
			setup: "UPDATE voyage SET status = 'cancelled'", wantErr: ErrVoyageClosed},
		{name: "departed voyage gives voyage closed", customer: elena,
			setup: "UPDATE voyage SET departs_at = now() - interval '1 day'", wantErr: ErrVoyageClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			id := placeActive(t, svc)
			if tt.setup != "" { // as the owner: the engine may change only a hold's status
				if _, err := testdb.Owner(t, pool).Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}
			if tt.hold != "" {
				id = tt.hold
			}

			if _, err := confirm(t, pool, tt.customer, id); !errors.Is(err, tt.wantErr) {
				t.Errorf("got %v, want %v", err, tt.wantErr)
			}
			if held, booked := counters(t, pool); held != 3 || booked != 0 {
				t.Errorf("got %d held and %d booked, want 3 and 0: a refusal changes nothing", held, booked)
			}
		})
	}
}

// Another transaction changes the hold and hasn't committed yet: ConfirmHold must wait for it and act on the result.
func TestConfirmHoldWaitsForWhoeverHasTheHold(t *testing.T) {
	tests := []struct {
		name    string
		status  string // what the other transaction sets it to
		wantErr error
	}{
		{name: "being released gives expired", status: "released", wantErr: ErrHoldExpired},
		{name: "being confirmed gives already confirmed", status: "confirmed", wantErr: ErrHoldConfirmed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			id := placeActive(t, svc)
			other := beginTx(t, pool)
			if _, err := other.Exec(t.Context(), "UPDATE hold SET status = $1 WHERE id = $2", tt.status, id); err != nil {
				t.Fatal(err)
			}

			result := make(chan error, 1)
			go func() {
				_, err := confirm(t, pool, elena, id)
				result <- err
			}()
			waitUntilBlocked(t, pool)
			if err := other.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}

			if err := <-result; !errors.Is(err, tt.wantErr) {
				t.Errorf("got %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestConfirmHoldMovesTrekPlacesFromHeldToBooked(t *testing.T) {
	svc, pool := newHoldService(t)
	req := suiteAndTrek(spacewalk, 2)
	req.Treks = append(req.Treks, &inventoryv1.TrekClaim{TrekId: observatory, Places: 1})
	hold, err := place(t, svc, elena, req)
	if err != nil {
		t.Fatal(err)
	}

	got, err := confirm(t, pool, elena, hold.GetId())
	if err != nil {
		t.Fatal(err)
	}

	want := []BookedTrek{{TrekID: spacewalk, Places: 2, Price: 300_00}, {TrekID: observatory, Places: 1, Price: 80_00}}
	if !slices.Equal(got.Treks, want) {
		t.Errorf("got treks %+v, want %+v", got.Treks, want)
	}
	if held, booked := trekCounters(t, pool); held != 0 || booked != 3 {
		t.Errorf("got %d places held and %d booked, want 0 and 3", held, booked)
	}
	if s := placesLeft(t, svc, spacewalk); s != 2 {
		t.Errorf("got %d spacewalk places left, want 2: the same as while held", s)
	}
}
