// Integration tests for PlaceHold (place_hold.go), against a test database.

package inventory

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/pricing"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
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

// cabinsLeft is what GetVoyageAvailability says is left of one class on the Cygnus X-1 voyage.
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

// placesLeft is what the availability query says is left of one trek on the Cygnus X-1 voyage.
func placesLeft(t *testing.T, svc *Service, trek string) int32 {
	t.Helper()
	rows, err := svc.q.ListTrekAvailability(t.Context(), tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.TrekID == trek {
			return r.PlacesLeft
		}
	}
	t.Fatalf("trek %s not on the voyage", trek)
	return 0
}

// suiteAndTrek asks for 1 Flag Suite, room for 2 guests, and places on one trek, with key-1.
func suiteAndTrek(trek string, places int32) *inventoryv1.PlaceHoldRequest {
	req := request(&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 1})
	req.Treks = []*inventoryv1.TrekClaim{{TrekId: trek, Places: places}}
	return req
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
		t.Errorf("got %v, want a Cygnus X-1 hold with 2 cabin lines and an expiry date", hold)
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
	if n := count(t, pool, "SELECT count(*) FROM audit_record WHERE action = 'hold.place'"); n != 1 {
		t.Errorf("got %d records of placing, want 1: a retry changes nothing", n)
	}
	if n := holdReads(t, pool, first.GetId()); n != 1 {
		t.Errorf("got %d records of reading, want 1: the second answer is a read", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM outbox"); n != 1 {
		t.Errorf("got %d events, want 1", n)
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

func TestPlaceHoldWithTreksClaimsTheirPlaces(t *testing.T) {
	svc, pool := newHoldService(t)
	req := suiteAndTrek(spacewalk, 2) // as many as the suite has room for
	req.Treks = append(req.Treks, &inventoryv1.TrekClaim{TrekId: observatory, Places: 1})

	hold, err := place(t, svc, elena, req)
	if err != nil {
		t.Fatal(err)
	}
	// Prices of one, fixed in the currency asked for, and the total of all: 1 × 7,500 + 2 × 300 + 1 × 80 EUR.
	wantCabins := []*inventoryv1.HeldCabins{{CabinClassId: flagSuite, Cabins: 1, Price: pricing.ToMoney("EUR", 750000)}}
	if diff := cmp.Diff(wantCabins, hold.GetCabins(), protocmp.Transform()); diff != "" {
		t.Errorf("the hold's cabins (-want +got):\n%s", diff)
	}
	wantHeld := []*inventoryv1.HeldTrek{
		{TrekId: spacewalk, Places: 2, Price: pricing.ToMoney("EUR", 30000)},
		{TrekId: observatory, Places: 1, Price: pricing.ToMoney("EUR", 8000)},
	}
	if diff := cmp.Diff(wantHeld, hold.GetTreks(), protocmp.Transform()); diff != "" {
		t.Errorf("the hold's treks (-want +got):\n%s", diff)
	}
	if want := pricing.ToMoney("EUR", 818000); !proto.Equal(hold.GetTotal(), want) {
		t.Errorf("got total %v, want %v", hold.GetTotal(), want)
	}
	if s, o := placesLeft(t, svc, spacewalk), placesLeft(t, svc, observatory); s != 2 || o != 11 {
		t.Errorf("got %d spacewalk and %d observatory places left, want 2 and 11", s, o)
	}
	wantTreks := `[{"trekId": "` + spacewalk + `", "places": 2, "price": 30000},
		{"trekId": "` + observatory + `", "places": 1, "price": 8000}]`
	query := `SELECT count(*) FROM outbox WHERE type = 'hold.placed' AND data->>'currency' = 'EUR'
		AND data->'cabins' = '[{"cabinClassId": "` + flagSuite + `", "cabins": 1, "price": 750000}]'
		AND data->'treks' = '` + wantTreks + `'`
	if n := count(t, pool, query); n != 1 {
		t.Errorf("got %d hold.placed events with these cabins, treks and prices, want 1", n)
	}

	// The same request again gives the same hold, treks included, and claims nothing more.
	again, err := place(t, svc, elena, req)
	if err != nil || !proto.Equal(again, hold) {
		t.Errorf("retry: got %v, %v; want the first hold %v", again, err, hold)
	}
	if s := placesLeft(t, svc, spacewalk); s != 2 {
		t.Errorf("got %d spacewalk places left after the retry, want still 2", s)
	}
}

// The price in the hold is a promise: raising today's price doesn't change it, for a retry or a lookup.
func TestPlaceHoldKeepsItsPricesWhenTheyChange(t *testing.T) {
	svc, pool := newHoldService(t)
	first, err := place(t, svc, elena, suiteAndTrek(spacewalk, 2))
	if err != nil {
		t.Fatal(err)
	}
	// As the owner, because the engine may not change prices.
	_, err = testdb.Owner(t, pool).Exec(t.Context(), "UPDATE fare SET amount = amount * 2")
	if err != nil {
		t.Fatal(err)
	}

	again, err := place(t, svc, elena, suiteAndTrek(spacewalk, 2))
	if err != nil || !proto.Equal(again, first) {
		t.Errorf("retry: got %v, %v; want the first hold %v", again, err, first)
	}
	looked, err := getHold(t, svc, elena, first.GetId())
	if err != nil || !proto.Equal(looked, first) {
		t.Errorf("lookup: got %v, %v; want the hold as placed %v", looked, err, first)
	}

	// A new hold gets the new fare: 1 × 15,000 + 2 × 300 EUR.
	later := suiteAndTrek(spacewalk, 2)
	later.IdempotencyKey = "key-2"
	second, err := place(t, svc, elena, later)
	if want := pricing.ToMoney("EUR", 1560000); err != nil || !proto.Equal(second.GetTotal(), want) {
		t.Errorf("new hold: got total %v, %v; want %v", second.GetTotal(), err, want)
	}
}

func TestPlaceHoldSameKeyForAnotherCurrencyGivesAlreadyExists(t *testing.T) {
	svc, _ := newHoldService(t)
	if _, err := place(t, svc, elena, berthsAndSuite()); err != nil {
		t.Fatal(err)
	}
	inUSD := berthsAndSuite()
	inUSD.Currency = pricingv1.Currency_CURRENCY_USD
	if _, err := place(t, svc, elena, inUSD); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("got %v, want already exists", err)
	}
}

// A price Boldly forgot to set is our fault: an internal error, and never a hold for free.
func TestPlaceHoldWithMissingPriceHoldsNothing(t *testing.T) {
	tests := []struct{ name, remove string }{
		{"no fare in this currency", "DELETE FROM fare WHERE currency = 'EUR'"},
		{"no trek price in this currency", "DELETE FROM trek_price WHERE currency = 'EUR'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			if _, err := testdb.Owner(t, pool).Exec(t.Context(), tt.remove); err != nil {
				t.Fatal(err)
			}
			if _, err := place(t, svc, elena, suiteAndTrek(spacewalk, 1)); connect.CodeOf(err) != connect.CodeInternal {
				t.Errorf("got %v, want an internal error", err)
			}
			if f, s := cabinsLeft(t, svc, flagSuite), placesLeft(t, svc, spacewalk); f != 2 || s != 4 {
				t.Errorf("got %d suites and %d places left, want all 2 and 4", f, s)
			}
		})
	}
}

func TestPlaceHoldSameKeyForDifferentTreksGivesAlreadyExists(t *testing.T) {
	svc, _ := newHoldService(t)
	if _, err := place(t, svc, elena, suiteAndTrek(spacewalk, 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := place(t, svc, elena, suiteAndTrek(spacewalk, 2)); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("got %v, want already exists", err)
	}
}

func TestPlaceHoldOnFullTrekSaysWhichAndClaimsNothing(t *testing.T) {
	svc, pool := newHoldService(t)
	// 1 of the spacewalk's 4 places is left. The observatory comes after it and has room.
	if _, err := pool.Exec(t.Context(), "UPDATE trek_inventory SET booked = 3 WHERE trek_id = $1", spacewalk); err != nil {
		t.Fatal(err)
	}
	req := suiteAndTrek(spacewalk, 2)
	req.Treks = append(req.Treks, &inventoryv1.TrekClaim{TrekId: observatory, Places: 1})

	_, err := place(t, svc, elena, req)
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), spacewalk) {
		t.Errorf("got %v, want failed precondition naming the spacewalk", err)
	}
	if f := cabinsLeft(t, svc, flagSuite); f != 2 {
		t.Errorf("got %d Flag Suites left, want both", f)
	}
	if s, o := placesLeft(t, svc, spacewalk), placesLeft(t, svc, observatory); s != 1 || o != 12 {
		t.Errorf("got %d spacewalk and %d observatory places left, want 1 and 12", s, o)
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
			req: &inventoryv1.PlaceHoldRequest{
				VoyageId: "00000003-0000-7000-8000-000000000099", Cabins: berthsAndSuite().Cabins,
				Currency: pricingv1.Currency_CURRENCY_EUR, IdempotencyKey: "k",
			},
			wantCode: connect.CodeNotFound},
		{name: "class of another ship gives invalid argument", customer: elena,
			req: request(&inventoryv1.CabinClaim{CabinClassId: constellationBerth, Cabins: 1}), wantCode: connect.CodeInvalidArgument},
		{name: "trek of another voyage gives invalid argument", customer: elena,
			req: suiteAndTrek(weekendTrek, 1), wantCode: connect.CodeInvalidArgument},
		{name: "more places on a trek than guests fit gives invalid argument", customer: elena,
			req: suiteAndTrek(spacewalk, 3), wantCode: connect.CodeInvalidArgument},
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

// The three tests below start two calls at the same moment, each in its own goroutine: a function running alongside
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

func TestPlaceHoldTwoCustomersForTheLastTrekPlacesGivesThemToOne(t *testing.T) {
	svc, pool := newHoldService(t)
	if _, err := pool.Exec(t.Context(), "UPDATE trek_inventory SET booked = 2 WHERE trek_id = $1", spacewalk); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, customer := range []string{elena, dask} {
		wg.Go(func() { _, errs[i] = place(t, svc, customer, suiteAndTrek(spacewalk, 2)) })
	}
	wg.Wait()

	// One has no error, the other lost: which is which is up to chance.
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("got %v, want exactly one winner", errs)
	}
	if lost := errors.Join(errs...); connect.CodeOf(lost) != connect.CodeFailedPrecondition {
		t.Errorf("got %v for the loser, want failed precondition", lost)
	}
	// Each asked for one of the 2 suites: the loser's must be free again.
	if s, f := placesLeft(t, svc, spacewalk), cabinsLeft(t, svc, flagSuite); s != 0 || f != 1 {
		t.Errorf("got %d places and %d suites left, want 0 and 1", s, f)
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
