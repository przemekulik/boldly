// Integration tests for GetHold (get_hold.go), against a test database.

package inventory

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// timeUp makes every hold's time run out without releasing it, as in the seconds before the hold-expiry loop comes by.
const timeUp = "UPDATE hold SET created_at = now() - interval '20 minutes', expires_at = now() - interval '1 second'"

// getHold calls GetHold as customer (no header when ""), through the REST door.
func getHold(t *testing.T, svc *Service, customer, id string) (*inventoryv1.Hold, error) {
	t.Helper()
	r := connect.NewRequest(&inventoryv1.GetHoldRequest{Id: id})
	if customer != "" {
		r.Header().Set(caller.CustomerHeader, customer)
	}
	r.Header().Set(caller.ViaHeader, caller.ViaREST)
	res, err := svc.GetHold(t.Context(), r)
	if err != nil {
		return nil, err
	}
	return res.Msg.GetHold(), nil
}

// holdReads counts the audit records that say Elena read this hold.
func holdReads(t *testing.T, pool *pgxpool.Pool, id string) int {
	t.Helper()
	return count(t, pool, "SELECT count(*) FROM audit_record WHERE action = 'hold.read' AND actor = 'customer:"+elena+
		"' AND target = 'hold:"+id+"'")
}

func TestGetHoldGivesTheHoldAndRecordsEachRead(t *testing.T) {
	svc, pool := newHoldService(t)
	placed, err := place(t, svc, elena, suiteAndTrek(spacewalk, 2))
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		got, err := getHold(t, svc, elena, placed.GetId())
		if err != nil || !proto.Equal(got, placed) {
			t.Errorf("got %v, %v; want the hold as placed: %v", got, err, placed)
		}
	}
	if n := holdReads(t, pool, placed.GetId()); n != 2 {
		t.Errorf("got %d audit records, want 2", n)
	}
}

// The lookup and a retry of PlaceHold show the same status.
func TestHoldStatus(t *testing.T) {
	const (
		active    = inventoryv1.HoldStatus_HOLD_STATUS_ACTIVE
		expired   = inventoryv1.HoldStatus_HOLD_STATUS_EXPIRED
		confirmed = inventoryv1.HoldStatus_HOLD_STATUS_CONFIRMED
	)
	tests := []struct {
		name    string
		confirm bool   // confirm the hold first
		setup   string // SQL run after that; "" for nothing
		want    inventoryv1.HoldStatus
	}{
		{name: "new hold is active", want: active},
		{name: "time up but not released yet is expired", setup: timeUp, want: expired},
		{name: "released hold is expired", setup: "UPDATE hold SET status = 'released'", want: expired},
		{name: "confirmed hold is confirmed", confirm: true, want: confirmed},
		{name: "confirmed hold stays confirmed when its time is up", confirm: true, setup: timeUp, want: confirmed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, pool := newHoldService(t)
			id := placeActive(t, svc)
			if tt.confirm {
				if _, err := confirm(t, pool, elena, id); err != nil {
					t.Fatal(err)
				}
			}
			if tt.setup != "" { // as the owner: the engine may change only a hold's status
				if _, err := testdb.Owner(t, pool).Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}

			if got, err := getHold(t, svc, elena, id); err != nil || got.GetStatus() != tt.want {
				t.Errorf("GetHold: got %v, %v; want %v", got.GetStatus(), err, tt.want)
			}
			if got, err := place(t, svc, elena, berthsAndSuite()); err != nil || got.GetStatus() != tt.want {
				t.Errorf("PlaceHold again: got %v, %v; want %v", got.GetStatus(), err, tt.want)
			}
		})
	}
}

func TestGetHoldRefusals(t *testing.T) {
	svc, pool := newHoldService(t) // one for all cases: none of them changes anything
	id := placeActive(t, svc)
	tests := []struct {
		name, customer, id string
		wantCode           connect.Code
	}{
		{"no customer gives unauthenticated", "", id, connect.CodeUnauthenticated},
		{"id that is no UUID gives invalid argument", elena, "my-hold", connect.CodeInvalidArgument},
		{"unknown hold gives not found", elena, "0193a000-0000-7000-8000-00000000000a", connect.CodeNotFound},
		{"another customer's hold gives not found", dask, id, connect.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := getHold(t, svc, tt.customer, tt.id); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if n := count(t, pool, "SELECT count(*) FROM audit_record WHERE action = 'hold.read'"); n != 0 {
				t.Errorf("got %d audit records, want none: nothing was shown", n)
			}
		})
	}
}

func TestGetHoldWhoseRecordCannotBeWrittenIsNotShown(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeActive(t, svc)
	if _, err := testdb.Owner(t, pool).Exec(t.Context(), "REVOKE INSERT ON audit_record FROM boldly_engine"); err != nil {
		t.Fatal(err)
	}

	got, err := getHold(t, svc, elena, id)
	if got != nil || connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("got %v, %v; want no hold and an internal error", got, err)
	}
}
