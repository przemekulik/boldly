// Integration tests for CancelBooking (cancel_booking.go), against a test database.

package booking

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// SQL that makes the ship leave.
const depart = "UPDATE voyage SET departs_at = now() - interval '1 second'"

// newBooked returns a service on a fresh seeded database, that database's pool, and Elena's booking of 1 Flag Suite
// and 2 places on the spacewalk, confirmed with key-1.
func newBooked(t *testing.T) (svc *Service, pool *pgxpool.Pool, booking *bookingv1.Booking) {
	t.Helper()
	svc, pool, hold := newBookingService(t)
	booking, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))
	if err != nil {
		t.Fatal(err)
	}
	return svc, pool, booking
}

// cancel calls CancelBooking as customer (no header when "").
func cancel(t *testing.T, svc *Service, customer, reference string) (*bookingv1.Booking, error) {
	t.Helper()
	res, err := svc.CancelBooking(t.Context(), withCaller(customer, &bookingv1.CancelBookingRequest{Reference: reference}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetBooking(), nil
}

// execSQL runs statement, or nothing when it is "".
func execSQL(t *testing.T, pool *pgxpool.Pool, statement string) {
	t.Helper()
	if statement == "" {
		return
	}
	if _, err := pool.Exec(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}

// cancelState is what is in the database: what cancelling changes, and a refusal must not.
type cancelState struct{ Booked, PlacesBooked, Cancelled, Audits, Events int }

var (
	stillBooked   = cancelState{Booked: 1, PlacesBooked: 2}
	cancelledOnce = cancelState{Cancelled: 1, Audits: 1, Events: 1}
)

func readCancelState(t *testing.T, pool *pgxpool.Pool) cancelState {
	t.Helper()
	var s cancelState
	// As the owner, who may also read audit records and events.
	err := testdb.Owner(t, pool).QueryRow(t.Context(), `SELECT
		(SELECT sum(booked) FROM cabin_inventory), (SELECT sum(booked) FROM trek_inventory),
		(SELECT count(*) FROM booking WHERE status = 'cancelled'),
		(SELECT count(*) FROM audit_record WHERE action = 'booking.cancel'),
		(SELECT count(*) FROM outbox WHERE type = 'booking.cancelled')`).
		Scan(&s.Booked, &s.PlacesBooked, &s.Cancelled, &s.Audits, &s.Events)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCancelBookingGivesCancelledBookingAndWritesEverythingOnce(t *testing.T) {
	svc, pool, booked := newBooked(t)

	got, err := cancel(t, svc, elena, booked.GetReference())
	if err != nil {
		t.Fatal(err)
	}

	// The same booking, cabins, treks and travellers included, but for the status and the time.
	want := proto.CloneOf(booked)
	want.Status = bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED
	ignore := protocmp.IgnoreFields(&bookingv1.Booking{}, "cancelled_at", "cancelled_at_gsd")
	if diff := cmp.Diff(want, got, protocmp.Transform(), ignore); diff != "" {
		t.Errorf("booking (-want +got):\n%s", diff)
	}
	if got.GetCancelledAtGsd() == "" || time.Since(got.GetCancelledAt().AsTime()) > time.Minute {
		t.Errorf("got %v, want cancelled just now", got)
	}
	if s := readCancelState(t, pool); s != cancelledOnce {
		t.Errorf("got %+v, want %+v", s, cancelledOnce)
	}

	// The hold stays confirmed, and the audit record and the event are about this booking. The event says exactly
	// this, so no names.
	subject := "booking:" + booked.GetReference()
	var holdStatus, actor, target, eventSubject string
	var data []byte
	err = testdb.Owner(t, pool).QueryRow(t.Context(), `SELECT h.status, a.actor, a.target, o.subject, o.data
		FROM hold h, audit_record a, outbox o WHERE a.action = 'booking.cancel' AND o.type = 'booking.cancelled'`).
		Scan(&holdStatus, &actor, &target, &eventSubject, &data)
	if err != nil {
		t.Fatal(err)
	}
	if holdStatus != "confirmed" {
		t.Errorf("got hold status %s, want confirmed", holdStatus)
	}
	if actor != "customer:"+elena || target != subject || eventSubject != subject {
		t.Errorf("got actor %s, target %s, event subject %s; want Elena and %s twice", actor, target, eventSubject, subject)
	}
	var event map[string]any
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	wantEvent := map[string]any{
		"reference": booked.GetReference(), "customerId": elena, "voyageId": tauCeti,
		"cabins": []any{map[string]any{"cabinClassId": flagSuite, "cabins": 1.0}}, // JSON numbers become float64
		"treks":  []any{map[string]any{"trekId": spacewalk, "places": 2.0}},
	}
	if diff := cmp.Diff(wantEvent, event); diff != "" {
		t.Errorf("event (-want +got):\n%s", diff)
	}
}

func TestCancelBookingOnCancelledVoyageWorks(t *testing.T) {
	svc, pool, booked := newBooked(t)
	execSQL(t, pool, "UPDATE voyage SET status = 'cancelled'")

	if _, err := cancel(t, svc, elena, booked.GetReference()); err != nil {
		t.Fatal(err)
	}
	if s := readCancelState(t, pool); s != cancelledOnce {
		t.Errorf("got %+v, want %+v", s, cancelledOnce)
	}
}

func TestCancelBookingRefusals(t *testing.T) {
	tests := []struct {
		name      string
		setup     string // SQL run after booking; "" for nothing
		customer  string
		reference string // "" for the booking's own
		wantCode  connect.Code
	}{
		{name: "no customer gives unauthenticated", wantCode: connect.CodeUnauthenticated},
		{name: "text that is no reference gives invalid argument", customer: elena, reference: "BLD-ILOU",
			wantCode: connect.CodeInvalidArgument},
		{name: "unknown reference gives not found", customer: elena, reference: "BLD-00000",
			wantCode: connect.CodeNotFound},
		{name: "another customer's booking gives not found", customer: dask, wantCode: connect.CodeNotFound},
		{name: "departed voyage gives failed precondition", customer: elena, setup: depart,
			wantCode: connect.CodeFailedPrecondition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool, booked := newBooked(t)
			execSQL(t, pool, tt.setup)
			reference := tt.reference
			if reference == "" {
				reference = booked.GetReference()
			}

			if _, err := cancel(t, svc, tt.customer, reference); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if s := readCancelState(t, pool); s != stillBooked {
				t.Errorf("got %+v, want %+v: a refusal changes nothing", s, stillBooked)
			}
		})
	}
}

func TestCancelBookingAgainGivesTheSameAnswer(t *testing.T) {
	tests := []struct {
		name  string
		setup string // SQL run between the two requests; "" for nothing
	}{
		{name: "before departure"},
		{name: "after departure", setup: depart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool, booked := newBooked(t)
			first, err := cancel(t, svc, elena, booked.GetReference())
			if err != nil {
				t.Fatal(err)
			}
			execSQL(t, pool, tt.setup)

			again, err := cancel(t, svc, elena, booked.GetReference())

			if err != nil || !proto.Equal(again, first) {
				t.Errorf("got %v, %v; want the first answer %v", again, err, first)
			}
			if s := readCancelState(t, pool); s != cancelledOnce {
				t.Errorf("got %+v, want %+v: the second request changes nothing", s, cancelledOnce)
			}
			if got := reads(t, pool); len(got) != 1 {
				t.Errorf("got records %q, want 1: the second answer is a read", got)
			}
		})
	}
}

// Two requests for the same booking at the same moment, each in its own goroutine.
func TestCancelBookingTwiceAtOnceReturnsEverythingOnce(t *testing.T) {
	svc, pool, booked := newBooked(t)

	var wg sync.WaitGroup
	var bookings [2]*bookingv1.Booking
	var errs [2]error
	for i := range 2 {
		wg.Go(func() { bookings[i], errs[i] = cancel(t, svc, elena, booked.GetReference()) })
	}
	wg.Wait()

	if errs[0] != nil || errs[1] != nil || !proto.Equal(bookings[0], bookings[1]) {
		t.Errorf("got %v and %v (%v), want the same booking twice", bookings[0], bookings[1], errs)
	}
	if s := readCancelState(t, pool); s != cancelledOnce {
		t.Errorf("got %+v, want %+v", s, cancelledOnce)
	}
}

// A client that never got the answer to its ConfirmHold may retry it after the booking was cancelled.
func TestConfirmHoldRetryAfterCancellingGivesTheCancelledBooking(t *testing.T) {
	svc, pool, hold := newBookingService(t)
	booked, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := cancel(t, svc, elena, booked.GetReference())
	if err != nil {
		t.Fatal(err)
	}

	again, err := confirm(t, svc, elena, confirmRequest(hold, "key-1"))

	if err != nil || !proto.Equal(again, cancelled) {
		t.Errorf("got %v, %v; want the cancelled booking %v", again, err, cancelled)
	}
	if s := readCancelState(t, pool); s != cancelledOnce {
		t.Errorf("got %+v, want %+v: the retry books nothing", s, cancelledOnce)
	}
}
