// Integration tests for PlaceHold (place_hold.go), against a test database.

package inventory

import (
	"log/slog"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// newHoldService returns a service on a fresh seeded database, and that database's pool.
func newHoldService(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t, testdb.Seeded)
	return NewService(pool, 15*time.Minute, slog.New(slog.DiscardHandler)), pool
}

// place calls PlaceHold as customer (no header when ""), through the REST door.
func place(t *testing.T, svc *Service, customer string, req *inventoryv1.PlaceHoldRequest) (*inventoryv1.Hold, error) {
	t.Helper()
	r := connect.NewRequest(req)
	if customer != "" {
		r.Header().Set(caller.CustomerHeader, customer)
	}
	r.Header().Set(caller.ViaHeader, caller.ViaREST)
	res, err := svc.PlaceHold(t.Context(), r)
	if err != nil {
		return nil, err
	}
	return res.Msg.GetHold(), nil
}

// count runs a count(*) query as the owner, who may also read audit records and events.
func count(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()
	var n int
	if err := testdb.Owner(t, pool).QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// cabinsLeft is what GetVoyageAvailability says is left of one class on the Tau Ceti voyage.
func cabinsLeft(t *testing.T, svc *Service, class string) int32 {
	t.Helper()
	rows, err := svc.q.ListVoyageAvailability(t.Context(), tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.CabinClassID == class {
			return r.CabinsLeft
		}
	}
	t.Fatalf("class %s not on the voyage", class)
	return 0
}

// berthsAndSuite asks for 2 Berths and 1 Flag Suite with key-1.
func berthsAndSuite() *inventoryv1.PlaceHoldRequest {
	return request(
		&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 2},
		&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 1},
	)
}

func TestPlaceHoldGivesHoldAndWritesEverythingOnce(t *testing.T) {
	svc, pool := newHoldService(t)

	hold, err := place(t, svc, elena, berthsAndSuite())
	if err != nil {
		t.Fatal(err)
	}
	if hold.GetVoyageId() != tauCeti || len(hold.GetCabins()) != 2 || hold.GetExpiresAtGsd() == "" {
		t.Errorf("got %v, want a Tau Ceti hold with 2 cabin lines and an expiry date", hold)
	}
	if until := time.Until(hold.GetExpiresAt().AsTime()); until < 14*time.Minute || until > 15*time.Minute {
		t.Errorf("hold expires in %v, want about 15 minutes", until)
	}
	if b, f := cabinsLeft(t, svc, berth), cabinsLeft(t, svc, flagSuite); b != 28 || f != 1 {
		t.Errorf("got %d Berths and %d Flag Suites left, want 28 and 1", b, f)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_record WHERE action = 'hold.place' AND via = 'rest'"); n != 1 {
		t.Errorf("got %d audit records, want 1", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM outbox WHERE type = 'hold.placed' AND data->>'holdId' = '"+hold.GetId()+"' AND data->>'customerId' = '"+elena+"'"); n != 1 {
		t.Errorf("got %d hold.placed events with the customer, want 1", n)
	}
}

func TestPlaceHoldRetryGivesFirstHoldAndChangesNothing(t *testing.T) {
	svc, pool := newHoldService(t)
	first, err := place(t, svc, elena, berthsAndSuite())
	if err != nil {
		t.Fatal(err)
	}

	again, err := place(t, svc, elena, berthsAndSuite())
	if err != nil || again.GetId() != first.GetId() {
		t.Fatalf("got %v, %v; want the first hold %s again", again, err, first.GetId())
	}
	if b := cabinsLeft(t, svc, berth); b != 28 {
		t.Errorf("got %d Berths left, want 28: a retry must not claim again", b)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_record"); n != 1 {
		t.Errorf("got %d audit records, want 1: a retry changes nothing", n)
	}
}

func TestPlaceHoldSameKeyForDifferentRequestGivesAlreadyExists(t *testing.T) {
	svc, _ := newHoldService(t)
	if _, err := place(t, svc, elena, berthsAndSuite()); err != nil {
		t.Fatal(err)
	}
	other := request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 3}) // same key-1, different cabins
	if _, err := place(t, svc, elena, other); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("got %v, want already exists", err)
	}
}

func TestPlaceHoldRefusals(t *testing.T) {
	tests := []struct {
		name     string
		setup    string // SQL run before the call, as the engine's user; "" for the seed as it is
		customer string
		req      *inventoryv1.PlaceHoldRequest
		wantCode connect.Code
	}{
		{name: "no customer gives unauthenticated", req: berthsAndSuite(), wantCode: connect.CodeUnauthenticated},
		{name: "customer that isn't a UUID gives unauthenticated", customer: "elena", req: berthsAndSuite(), wantCode: connect.CodeUnauthenticated},
		{name: "unknown customer gives unauthenticated", customer: "00000005-0000-7000-8000-000000000099", req: berthsAndSuite(), wantCode: connect.CodeUnauthenticated},
		{name: "bad input gives invalid argument", customer: elena, req: request(), wantCode: connect.CodeInvalidArgument},
		{name: "unknown voyage gives not found", customer: elena,
			req:      &inventoryv1.PlaceHoldRequest{VoyageId: "00000003-0000-7000-8000-000000000099", Cabins: berthsAndSuite().Cabins, IdempotencyKey: "k"},
			wantCode: connect.CodeNotFound},
		{name: "class of another ship gives invalid argument", customer: elena,
			req: request(&inventoryv1.CabinClaim{CabinClassId: constellationBerth, Cabins: 1}), wantCode: connect.CodeInvalidArgument},
		{name: "cancelled voyage gives failed precondition", customer: elena,
			setup: "UPDATE voyage SET status = 'cancelled' WHERE id = '" + tauCeti + "'",
			req:   berthsAndSuite(), wantCode: connect.CodeFailedPrecondition},
		{name: "departed voyage gives failed precondition", customer: elena,
			setup: "UPDATE voyage SET departs_at = now() - interval '1 day' WHERE id = '" + tauCeti + "'",
			req:   berthsAndSuite(), wantCode: connect.CodeFailedPrecondition},
		{name: "more cabins than left gives failed precondition", customer: elena,
			req: request(&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 3}), wantCode: connect.CodeFailedPrecondition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			if tt.setup != "" {
				if _, err := pool.Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := place(t, svc, tt.customer, tt.req); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if n := count(t, pool, "SELECT count(*) FROM hold"); n != 0 {
				t.Errorf("got %d holds, want none after a refusal", n)
			}
		})
	}
}

func TestPlaceHoldWithoutRoomForOneClassClaimsNoneOfThem(t *testing.T) {
	svc, _ := newHoldService(t)
	// 2 Berths fit, 3 Flag Suites don't: all or nothing, so the Berths stay free too.
	req := request(
		&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 2},
		&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 3},
	)
	if _, err := place(t, svc, elena, req); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("got %v, want failed precondition", err)
	}
	if b := cabinsLeft(t, svc, berth); b != 30 {
		t.Errorf("got %d Berths left, want all 30", b)
	}
}

// The two tests below start two calls at the same moment, each in its own goroutine: a function running alongside
// the rest of the program (started here by wg.Go). wg.Wait waits until both have finished.

func TestPlaceHoldTwoCustomersForTheLastSuitesGivesThemToOne(t *testing.T) {
	svc, _ := newHoldService(t)
	lastTwo := func() *inventoryv1.PlaceHoldRequest {
		return request(&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 2})
	}

	var wg sync.WaitGroup
	errs := make([]error, 2) // each goroutine writes only its own element, so they never write the same memory
	wg.Go(func() { _, errs[0] = place(t, svc, elena, lastTwo()) })
	wg.Go(func() { _, errs[1] = place(t, svc, dask, lastTwo()) })
	wg.Wait()

	won := 0
	for _, err := range errs {
		switch connect.CodeOf(err) {
		case connect.CodeFailedPrecondition: // lost the race: no room left
		default:
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			won++
		}
	}
	if won != 1 || cabinsLeft(t, svc, flagSuite) != 0 {
		t.Errorf("%d got the suites, %d left; want exactly one winner and 0 left", won, cabinsLeft(t, svc, flagSuite))
	}
}

func TestPlaceHoldSameKeyTwiceAtOnceGivesOneHold(t *testing.T) {
	svc, pool := newHoldService(t)

	var wg sync.WaitGroup
	holds := make([]*inventoryv1.Hold, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { holds[i], errs[i] = place(t, svc, elena, berthsAndSuite()) })
	}
	wg.Wait()

	if errs[0] != nil || errs[1] != nil || holds[0].GetId() != holds[1].GetId() {
		t.Fatalf("got %v and %v; want the same hold twice", errs, []string{holds[0].GetId(), holds[1].GetId()})
	}
	if n := count(t, pool, "SELECT count(*) FROM hold"); n != 1 {
		t.Errorf("got %d holds, want 1", n)
	}
	if b := cabinsLeft(t, svc, berth); b != 28 {
		t.Errorf("got %d Berths left, want 28: claimed once", b)
	}
}
