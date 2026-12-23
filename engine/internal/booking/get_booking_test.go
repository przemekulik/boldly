// Integration tests for GetBooking (get_booking.go), against a test database.

package booking

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// get calls GetBooking as customer (no header when "").
func get(t *testing.T, svc *Service, customer, reference string) (*bookingv1.Booking, error) {
	t.Helper()
	res, err := svc.GetBooking(t.Context(), withCaller(customer, &bookingv1.GetBookingRequest{Reference: reference}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetBooking(), nil
}

// reads lists the audit records of reads, each as "actor target".
func reads(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	// As the owner: the engine may not read audit records.
	rows, err := testdb.Owner(t, pool).Query(t.Context(),
		"SELECT actor || ' ' || target FROM audit_record WHERE action = 'booking.read'")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string]) // reads every row into a slice and closes rows
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGetBookingGivesTheBookingAndRecordsEachRead(t *testing.T) {
	svc, pool, booked := newBooked(t)

	for range 2 {
		got, err := get(t, svc, elena, booked.GetReference())
		if err != nil || !proto.Equal(got, booked) {
			t.Errorf("got %v, %v; want the booking as confirmed: %v", got, err, booked)
		}
	}

	record := "customer:" + elena + " booking:" + booked.GetReference()
	if got, want := reads(t, pool), []string{record, record}; !slices.Equal(got, want) {
		t.Errorf("got records %q, want %q", got, want)
	}
}

func TestGetBookingGivesCancelledBookingToo(t *testing.T) {
	svc, _, booked := newBooked(t)
	cancelled, err := cancel(t, svc, elena, booked.GetReference())
	if err != nil {
		t.Fatal(err)
	}

	got, err := get(t, svc, elena, booked.GetReference())
	if err != nil || !proto.Equal(got, cancelled) {
		t.Errorf("got %v, %v; want the cancelled booking %v", got, err, cancelled)
	}
}

func TestGetBookingRefusals(t *testing.T) {
	svc, pool, booked := newBooked(t) // one for all cases: none of them changes anything
	tests := []struct {
		name, customer, reference string
		wantCode                  connect.Code
	}{
		{"no customer gives unauthenticated", "", booked.GetReference(), connect.CodeUnauthenticated},
		{"text that is no reference gives invalid argument", elena, "BLD-ILOU", connect.CodeInvalidArgument},
		{"unknown reference gives not found", elena, "BLD-00000", connect.CodeNotFound},
		{"another customer's booking gives not found", dask, booked.GetReference(), connect.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := get(t, svc, tt.customer, tt.reference); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if got := reads(t, pool); len(got) != 0 {
				t.Errorf("got records %q, want none: nothing was shown", got)
			}
		})
	}
}

func TestGetBookingWhoseRecordCannotBeWrittenIsNotShown(t *testing.T) {
	svc, pool, booked := newBooked(t)
	if _, err := testdb.Owner(t, pool).Exec(t.Context(), "REVOKE INSERT ON audit_record FROM boldly_engine"); err != nil {
		t.Fatal(err)
	}

	got, err := get(t, svc, elena, booked.GetReference())
	if got != nil || connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("got %v, %v; want no booking and an internal error", got, err)
	}
}
