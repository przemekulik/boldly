// Integration tests for PlaceHold (place_hold.go), against a test database.

package inventory

import (
	"log/slog"
	"testing"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

func TestPlaceHoldRefusesBeforeTheDatabase(t *testing.T) {
	good := request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 2})
	tests := []struct {
		name     string
		customer string // Boldly-Customer-Id; "" for none
		req      *inventoryv1.PlaceHoldRequest
		wantCode connect.Code
	}{
		{"no customer gives unauthenticated", "", good, connect.CodeUnauthenticated},
		{"customer that isn't a UUID gives unauthenticated", "elena", good, connect.CodeUnauthenticated},
		{"bad input gives invalid argument", elena, request(), connect.CodeInvalidArgument},
	}
	svc := NewService(db.New(testdb.New(t, testdb.Seeded)), slog.New(slog.DiscardHandler))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := connect.NewRequest(tt.req)
			if tt.customer != "" {
				req.Header().Set(caller.CustomerHeader, tt.customer)
			}
			_, err := svc.PlaceHold(t.Context(), req)
			if got := connect.CodeOf(err); got != tt.wantCode {
				t.Errorf("got %v (%v), want %v", got, err, tt.wantCode)
			}
		})
	}
}
