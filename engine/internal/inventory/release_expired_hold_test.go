// Integration tests for releaseExpiredHold (release_expired_hold.go), against a test database.

package inventory

import (
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// placeExpired places Elena's hold on 2 Berths, 1 Flag Suite and 3 places on the spacewalk, moves it into the past so
// that its time is up, and returns its ID.
func placeExpired(t *testing.T, svc *Service, pool *pgxpool.Pool) string {
	t.Helper()
	req := berthsAndSuite()
	req.Treks = []*inventoryv1.TrekClaim{{TrekId: spacewalk, Places: 3}}
	hold, err := place(t, svc, elena, req)
	if err != nil {
		t.Fatal(err)
	}
	// As the owner: the engine may change only a hold's status.
	_, err = testdb.Owner(t, pool).Exec(t.Context(), `UPDATE hold
		SET created_at = now() - interval '20 minutes', expires_at = now() - interval '5 minutes'
		WHERE id = $1`, hold.GetId())
	if err != nil {
		t.Fatal(err)
	}
	return hold.GetId()
}

// holdStatus is the status of the hold with this ID.
func holdStatus(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(t.Context(), "SELECT status FROM hold WHERE id = $1", id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestReleaseExpiredHoldGivesEverythingBackAndWritesEverythingOnce(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)

	released, err := releaseExpiredHold(t.Context(), pool, nil)
	if err != nil || released != id {
		t.Fatalf("got %q, %v; want %s", released, err, id)
	}

	if s := holdStatus(t, pool, id); s != "released" {
		t.Errorf("got status %s, want released", s)
	}
	if b, f := cabinsLeft(t, svc, berth), cabinsLeft(t, svc, flagSuite); b != 30 || f != 2 {
		t.Errorf("got %d Berths and %d Flag Suites left, want all 30 and 2", b, f)
	}
	if s := placesLeft(t, svc, spacewalk); s != 4 {
		t.Errorf("got %d spacewalk places left, want all 4", s)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_record
		WHERE action = 'hold.release' AND actor = 'engine:hold-expiry' AND target = 'hold:`+id+`'`); n != 1 {
		t.Errorf("got %d audit records by engine:hold-expiry, want 1", n)
	}

	// QueryRow fails without a row; the count of all hold.released events is checked by the "twice at once" test.
	var data []byte
	err = testdb.Owner(t, pool).QueryRow(t.Context(),
		"SELECT data FROM outbox WHERE type = 'hold.released' AND subject = $1", "hold:"+id).Scan(&data)
	if err != nil {
		t.Fatal(err)
	}
	var got holdReleased
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := holdReleased{HoldID: id, CustomerID: elena, VoyageID: tauCeti, Cabins: []holdEventCabins{
		{CabinClassID: berth, Cabins: 2}, {CabinClassID: flagSuite, Cabins: 1},
	}, Treks: []holdEventTrek{{TrekID: spacewalk, Places: 3}}}
	// DeepEqual, because == doesn't work on structs that hold a slice.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got event %+v, want %+v", got, want)
	}
}

func TestReleaseExpiredHoldWithoutExpiredHoldChangesNothing(t *testing.T) {
	svc, pool := newHoldService(t)
	hold, err := place(t, svc, elena, berthsAndSuite()) // 15 minutes to go
	if err != nil {
		t.Fatal(err)
	}

	released, err := releaseExpiredHold(t.Context(), pool, nil)
	if err != nil || released != "" {
		t.Errorf("got %q, %v; want no hold", released, err)
	}
	if s := holdStatus(t, pool, hold.GetId()); s != "active" {
		t.Errorf("got status %s, want active", s)
	}
	if b := cabinsLeft(t, svc, berth); b != 28 {
		t.Errorf("got %d Berths left, want 28: still held", b)
	}
}

func TestReleaseExpiredHoldFailingHalfwayChangesNothing(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)
	// Break the spacewalk's counter: giving 3 back would make it negative, which the table's CHECK refuses. The cabins
	// come first, so by then they have already been given back inside the transaction.
	_, err := pool.Exec(t.Context(), "UPDATE trek_inventory SET held = 0 WHERE trek_id = $1", spacewalk)
	if err != nil {
		t.Fatal(err)
	}

	if failed, err := releaseExpiredHold(t.Context(), pool, nil); err == nil || failed != id {
		t.Fatalf("got %q, %v; want an error and %s, the hold that failed", failed, err, id)
	}
	if s := holdStatus(t, pool, id); s != "active" {
		t.Errorf("got status %s, want active", s)
	}
	if b := cabinsLeft(t, svc, berth); b != 28 {
		t.Errorf("got %d Berths left, want 28: the failure must undo giving them back", b)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_record WHERE action = 'hold.release'"); n != 0 {
		t.Errorf("got %d hold.release audit records, want 0", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM outbox WHERE type = 'hold.released'"); n != 0 {
		t.Errorf("got %d hold.released events, want 0", n)
	}
}

func TestReleaseExpiredHoldTwiceAtOnceReleasesOnce(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)

	// Like two engine copies checking at the same moment.
	var wg sync.WaitGroup
	released := make([]string, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { released[i], errs[i] = releaseExpiredHold(t.Context(), pool, nil) })
	}
	wg.Wait()

	if errs[0] != nil || errs[1] != nil || released[0]+released[1] != id {
		t.Errorf("got %q, %v; want %s exactly once and no errors", released, errs, id)
	}
	if b := cabinsLeft(t, svc, berth); b != 30 {
		t.Errorf("got %d Berths left, want 30", b)
	}
	if n := count(t, pool, "SELECT count(*) FROM outbox WHERE type = 'hold.released'"); n != 1 {
		t.Errorf("got %d hold.released events, want 1", n)
	}
}
