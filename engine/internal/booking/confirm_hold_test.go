// Integration tests for ConfirmHold (confirm_hold.go), against a test database.

package booking

import (
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// flagSuite has 2 cabins on the Cygnus X-1 voyage, for 2 guests each.
const flagSuite = "00000004-0000-7000-8000-000000000003"

// spacewalk is the Frontier spacewalk, a trek on the Cygnus X-1 voyage with 4 places.
const spacewalk = "00000006-0000-7000-8000-000000000002"

// euros is an amount in the contract's form, given in whole euros.
func euros(whole int64) *pricingv1.Money {
	return &pricingv1.Money{Currency: pricingv1.Currency_CURRENCY_EUR, Amount: whole * 100}
}

// withCaller wraps msg in a request from customer (no header when ""), through the REST door.
func withCaller[T any](customer string, msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	if customer != "" {
		r.Header().Set(caller.CustomerHeader, customer)
	}
	r.Header().Set(caller.ViaHeader, caller.ViaREST)
	return r
}

// placeHold places Elena's hold on 1 Flag Suite, room for 2 guests, and 2 places on the spacewalk, the way a client
// does, and returns its ID.
func placeHold(t *testing.T, pool *pgxpool.Pool, key string) string {
	t.Helper()
	svc := inventory.NewService(pool, 15*time.Minute, slog.New(slog.DiscardHandler))
	res, err := svc.PlaceHold(t.Context(), withCaller(elena, &inventoryv1.PlaceHoldRequest{
		VoyageId: tauCeti, Cabins: []*inventoryv1.CabinClaim{{CabinClassId: flagSuite, Cabins: 1}},
		Treks: []*inventoryv1.TrekClaim{{TrekId: spacewalk, Places: 2}}, IdempotencyKey: key,
		Currency: pricingv1.Currency_CURRENCY_EUR,
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetHold().GetId()
}

// newBookingService returns a service on a fresh seeded database, that database's pool, and Elena's active hold.
func newBookingService(t *testing.T) (svc *Service, pool *pgxpool.Pool, hold string) {
	t.Helper()
	pool = testdb.New(t, testdb.Seeded)
	return NewService(pool, slog.New(slog.DiscardHandler)), pool, placeHold(t, pool, "hold-1")
}

// confirmRequest asks to confirm the hold for Elena Marsh and Oru, who has a single name.
func confirmRequest(hold, key string) *bookingv1.ConfirmHoldRequest {
	return &bookingv1.ConfirmHoldRequest{
		HoldId: hold, IdempotencyKey: key, Travellers: []*bookingv1.Traveller{person("Elena", "Marsh"), person("Oru")},
	}
}

// confirm calls ConfirmHold as customer (no header when "").
func confirm(
	t *testing.T, svc *Service, customer string, req *bookingv1.ConfirmHoldRequest,
) (*bookingv1.Booking, error) {
	t.Helper()
	res, err := svc.ConfirmHold(t.Context(), withCaller(customer, req))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetBooking(), nil
}

// state is what is in the database: what a confirmed hold changes, and a refused one must not.
type state struct{ Held, Booked, PlacesHeld, PlacesBooked, Bookings, Travellers, Audits, Events int }

var (
	onlyHeld  = state{Held: 1, PlacesHeld: 2}
	confirmed = state{Booked: 1, PlacesBooked: 2, Bookings: 1, Travellers: 2, Audits: 1, Events: 1}
)

func readState(t *testing.T, pool *pgxpool.Pool) state {
	t.Helper()
	var s state
	// As the owner, who may also read audit records and events.
	err := testdb.Owner(t, pool).QueryRow(t.Context(), `SELECT
		(SELECT sum(held) FROM cabin_inventory), (SELECT sum(booked) FROM cabin_inventory),
		(SELECT sum(held) FROM trek_inventory), (SELECT sum(booked) FROM trek_inventory),
		(SELECT count(*) FROM booking), (SELECT count(*) FROM traveller),
		(SELECT count(*) FROM audit_record WHERE action = 'booking.confirm'),
		(SELECT count(*) FROM outbox WHERE type = 'booking.confirmed')`).
		Scan(&s.Held, &s.Booked, &s.PlacesHeld, &s.PlacesBooked, &s.Bookings, &s.Travellers, &s.Audits, &s.Events)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConfirmHoldGivesBookingAndWritesEverythingOnce(t *testing.T) {
	svc, pool, hold := newBookingService(t)

	got, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))
	if err != nil {
		t.Fatal(err)
	}

	want := &bookingv1.Booking{
		VoyageId:   tauCeti,
		Cabins:     []*bookingv1.BookedCabins{{CabinClassId: flagSuite, Cabins: 1, Price: euros(7500)}},
		Treks:      []*bookingv1.BookedTrek{{TrekId: spacewalk, Places: 2, Price: euros(300)}},
		Total:      euros(8100),
		Travellers: []*bookingv1.Traveller{person("Elena", "Marsh"), person("Oru")},
		Status:     bookingv1.BookingStatus_BOOKING_STATUS_CONFIRMED,
	}
	// protocmp lets cmp compare generated messages; the ignored fields differ every time and are checked below.
	ignore := protocmp.IgnoreFields(&bookingv1.Booking{}, "reference", "confirmed_at", "confirmed_at_gsd")
	if diff := cmp.Diff(want, got, protocmp.Transform(), ignore); diff != "" {
		t.Errorf("booking (-want +got):\n%s", diff)
	}
	age := time.Since(got.GetConfirmedAt().AsTime())
	if got.GetReference() == "" || got.GetConfirmedAtGsd() == "" || age > time.Minute {
		t.Errorf("got %v, want a reference and confirmed just now", got)
	}
	if s := readState(t, pool); s != confirmed {
		t.Errorf("got %+v, want %+v", s, confirmed)
	}

	// The audit record and the event are about this booking, and the event says exactly this, so no names.
	subject := "booking:" + got.GetReference()
	var actor, target, eventSubject string
	var data []byte
	err = testdb.Owner(t, pool).QueryRow(t.Context(), `SELECT a.actor, a.target, o.subject, o.data
		FROM audit_record a, outbox o WHERE a.action = 'booking.confirm' AND o.type = 'booking.confirmed'`).
		Scan(&actor, &target, &eventSubject, &data)
	if err != nil {
		t.Fatal(err)
	}
	if actor != "customer:"+elena || target != subject || eventSubject != subject {
		t.Errorf("got actor %s, target %s, event subject %s; want Elena and %s twice", actor, target, eventSubject, subject)
	}
	var event map[string]any
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	wantEvent := map[string]any{
		"reference": got.GetReference(), "customerId": elena, "voyageId": tauCeti, "holdId": hold, "currency": "EUR",
		// JSON numbers become float64.
		"cabins": []any{map[string]any{"cabinClassId": flagSuite, "cabins": 1.0, "price": 7500_00.0}},
		"treks":  []any{map[string]any{"trekId": spacewalk, "places": 2.0, "price": 300_00.0}},
	}
	if diff := cmp.Diff(wantEvent, event); diff != "" {
		t.Errorf("event (-want +got):\n%s", diff)
	}
}

// Every price doubles twice: during the hold, and again after confirming.
func TestBookingKeepsThePricesOfTheHold(t *testing.T) {
	svc, pool, hold := newBookingService(t)
	doublePrices := func() {
		t.Helper()
		// As the owner: the engine may not change prices.
		owner := testdb.Owner(t, pool)
		for _, stmt := range []string{"UPDATE fare SET amount = amount * 2", "UPDATE trek_price SET amount = amount * 2"} {
			if _, err := owner.Exec(t.Context(), stmt); err != nil {
				t.Fatal(err)
			}
		}
	}

	doublePrices()
	booked, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(booked.GetTotal(), euros(8100)) {
		t.Errorf("got total %v after confirming, want the hold's €8,100", booked.GetTotal())
	}

	doublePrices()
	later, err := get(t, svc, elena, booked.GetReference())
	if err != nil || !proto.Equal(later, booked) {
		t.Errorf("got %v, %v; want the booking as confirmed: %v", later, err, booked)
	}
}

func TestConfirmHoldRefusals(t *testing.T) {
	tests := []struct {
		name     string
		setup    string // SQL run after placing the hold; "" for nothing
		customer string
		change   func(*bookingv1.ConfirmHoldRequest) // makes the good request a bad one; nil to leave it
		wantCode connect.Code
	}{
		{name: "no customer gives unauthenticated", wantCode: connect.CodeUnauthenticated},
		{name: "bad input gives invalid argument", customer: elena, wantCode: connect.CodeInvalidArgument,
			change: func(r *bookingv1.ConfirmHoldRequest) { r.Travellers = nil }},
		{name: "3 travellers in a cabin for 2 gives invalid argument", customer: elena, wantCode: connect.CodeInvalidArgument,
			change: func(r *bookingv1.ConfirmHoldRequest) { r.Travellers = append(r.Travellers, person("Dask", "Pell")) }},
		{name: "1 traveller for 2 places on a trek gives invalid argument", customer: elena,
			wantCode: connect.CodeInvalidArgument,
			change:   func(r *bookingv1.ConfirmHoldRequest) { r.Travellers = r.Travellers[:1] }},
		{name: "unknown hold gives not found", customer: elena, wantCode: connect.CodeNotFound,
			change: func(r *bookingv1.ConfirmHoldRequest) { r.HoldId = someHold }},
		{name: "another customer's hold gives not found", customer: dask, wantCode: connect.CodeNotFound},
		{name: "expired hold gives failed precondition", customer: elena, wantCode: connect.CodeFailedPrecondition,
			setup: "UPDATE hold SET created_at = now() - interval '20 minutes', expires_at = now() - interval '1 second'"},
		{name: "cancelled voyage gives failed precondition", customer: elena, wantCode: connect.CodeFailedPrecondition,
			setup: "UPDATE voyage SET status = 'cancelled'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool, hold := newBookingService(t)
			if tt.setup != "" { // as the owner: the engine may change only a hold's status
				if _, err := testdb.Owner(t, pool).Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}
			req := confirmRequest(hold, "key-1")
			if tt.change != nil {
				tt.change(req)
			}

			if _, err := confirm(t, svc, tt.customer, req); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if s := readState(t, pool); s != onlyHeld {
				t.Errorf("got %+v, want %+v: a refusal changes nothing", s, onlyHeld)
			}
		})
	}
}

// A refusal leaves the hold active, so the customer can name everyone and try again, even with the same key.
func TestConfirmHoldAfterTooFewTravellersWorksWithAllOfThem(t *testing.T) {
	svc, pool, hold := newBookingService(t)
	tooFew := confirmRequest(hold, "key-1")
	tooFew.Travellers = tooFew.Travellers[:1]
	if _, err := confirm(t, svc, elena, tooFew); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("got %v, want invalid argument", err)
	}

	if _, err := confirm(t, svc, elena, confirmRequest(hold, "key-1")); err != nil {
		t.Errorf("got %v, want the booking", err)
	}
	if s := readState(t, pool); s != confirmed {
		t.Errorf("got %+v, want %+v", s, confirmed)
	}
}

// Each case sends a second request after Elena's hold was confirmed with key-1.
func TestConfirmHoldAgain(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*bookingv1.ConfirmHoldRequest) // what the second request has different; nil for nothing
		wantCode connect.Code                        // 0 for the first booking again
	}{
		{name: "same request gives the first booking"},
		{name: "same key with other travellers gives already exists", wantCode: connect.CodeAlreadyExists,
			change: func(r *bookingv1.ConfirmHoldRequest) { r.Travellers = r.Travellers[:1] }},
		{name: "another key gives failed precondition", wantCode: connect.CodeFailedPrecondition,
			change: func(r *bookingv1.ConfirmHoldRequest) { r.IdempotencyKey = "key-2" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool, hold := newBookingService(t)
			first, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))
			if err != nil {
				t.Fatal(err)
			}
			req := confirmRequest(hold, "key-1")
			if tt.change != nil {
				tt.change(req)
			}

			again, err := confirm(t, svc, elena, req)

			if tt.wantCode == 0 {
				if err != nil || !proto.Equal(again, first) {
					t.Errorf("got %v, %v; want the first booking %v", again, err, first)
				}
			} else if connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v, want %v", err, tt.wantCode)
			}
			if s := readState(t, pool); s != confirmed {
				t.Errorf("got %+v, want %+v: the second request changes nothing", s, confirmed)
			}
			wantReads := 0 // a refusal shows nothing
			if tt.wantCode == 0 {
				wantReads = 1
			}
			if got := reads(t, pool); len(got) != wantReads {
				t.Errorf("got records %q, want %d", got, wantReads)
			}
		})
	}
}

func TestConfirmHoldWithKeyOfAnotherHoldGivesAlreadyExists(t *testing.T) {
	svc, pool, hold := newBookingService(t)
	other := placeHold(t, pool, "hold-2")
	if _, err := confirm(t, svc, elena, confirmRequest(hold, "key-1")); err != nil {
		t.Fatal(err)
	}

	if _, err := confirm(t, svc, elena, confirmRequest(other, "key-1")); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("got %v, want already exists", err)
	}
	want := confirmed
	want.Held, want.PlacesHeld = 1, 2 // the other hold is still active
	if s := readState(t, pool); s != want {
		t.Errorf("got %+v, want %+v", s, want)
	}
}

// Two requests for the same hold at the same moment, each in its own goroutine.
func TestConfirmHoldTwiceAtOnceGivesOneBooking(t *testing.T) {
	tests := []struct {
		name     string
		keys     [2]string
		wantGood int // how many of the two get the booking
	}{
		{name: "same key gives both the same booking", keys: [2]string{"key-1", "key-1"}, wantGood: 2},
		{name: "different keys gives it to one", keys: [2]string{"key-1", "key-2"}, wantGood: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool, hold := newBookingService(t)

			var wg sync.WaitGroup
			var bookings [2]*bookingv1.Booking
			var errs [2]error
			for i := range 2 {
				wg.Go(func() { bookings[i], errs[i] = confirm(t, svc, elena, confirmRequest(hold, tt.keys[i])) })
			}
			wg.Wait()

			good := 0
			for _, err := range errs {
				if err == nil {
					good++
				} else if connect.CodeOf(err) != connect.CodeFailedPrecondition {
					t.Errorf("got %v, want failed precondition for the one that lost", err)
				}
			}
			if good != tt.wantGood {
				t.Errorf("%d got the booking (%v), want %d", good, errs, tt.wantGood)
			}
			if tt.wantGood == 2 && !proto.Equal(bookings[0], bookings[1]) {
				t.Errorf("got %v and %v, want the same booking twice", bookings[0], bookings[1])
			}
			if s := readState(t, pool); s != confirmed {
				t.Errorf("got %+v, want %+v", s, confirmed)
			}
		})
	}
}
