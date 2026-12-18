// Tests for POST /v1/holds (place_hold.go), through the whole router, with a fake engine.

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// The seed's Tau Ceti voyage with 2 Berths and 1 Flag Suite, as in openapi.yaml's example.
const holdBody = `{"voyageId":"00000003-0000-7000-8000-000000000002","cabins":[` +
	`{"cabinClassId":"00000004-0000-7000-8000-000000000001","cabins":2},` +
	`{"cabinClassId":"00000004-0000-7000-8000-000000000003","cabins":1}]}`

// postHold sends POST /v1/holds with holdBody, Elena as the customer and the given key ("" for none).
func postHold(engine *fakeEngine, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/holds", strings.NewReader(holdBody))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestPlaceHoldGives201WithHoldAndPassesRequestOn(t *testing.T) {
	engine := &fakeEngine{hold: &inventoryv1.Hold{
		Id:       "0193f6a1-0000-7000-8000-000000000001",
		VoyageId: "00000003-0000-7000-8000-000000000002",
		Cabins: []*inventoryv1.CabinClaim{
			{CabinClassId: "00000004-0000-7000-8000-000000000001", Cabins: 2},
			{CabinClassId: "00000004-0000-7000-8000-000000000003", Cabins: 1},
		},
		ExpiresAt:    timestamppb.New(time.Now().Add(15 * time.Minute)),
		ExpiresAtGsd: "3026.882",
	}}
	w := postHold(engine, "key-1")

	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"id":"0193f6a1-0000-7000-8000-000000000001"`) {
		t.Errorf("got %d %s, want 201 with the hold", w.Code, w.Body)
	}
	got := engine.gotHold
	if got.GetVoyageId() != "00000003-0000-7000-8000-000000000002" || len(got.GetCabins()) != 2 || got.GetIdempotencyKey() != "key-1" {
		t.Errorf("engine got %v, want the body's voyage and 2 cabin lines with key-1", got)
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; the engine's own failure
// stays hidden.
func TestPlaceHoldEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"bad input gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown voyage gives 404", connect.CodeNotFound, 404, "engine says"},
		{"too few cabins left gives 409", connect.CodeFailedPrecondition, 409, "engine says"},
		{"key reused for a different request gives 422", connect.CodeAlreadyExists, 422, "engine says"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postHold(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, "key-1")
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestPlaceHoldWithoutKeyGives400AndNoEngineCall(t *testing.T) {
	engine := &fakeEngine{}
	w := postHold(engine, "")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Idempotency-Key") {
		t.Errorf("got %d %s, want 400 naming Idempotency-Key", w.Code, w.Body)
	}
	if engine.gotHold != nil {
		t.Error("the engine was called, want no call")
	}
}

// The request check leaves the caller to the engine: a request without Boldly-Customer-Id still reaches it, and
// its "unauthenticated" becomes 401.
func TestPlaceHoldWithoutCustomerReachesEngineAndGives401(t *testing.T) {
	engine := &fakeEngine{err: connect.NewError(connect.CodeUnauthenticated, errors.New("caller unknown"))}
	r := httptest.NewRequest(http.MethodPost, "/v1/holds", strings.NewReader(holdBody))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "key-1")
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)

	if engine.gotHold == nil || w.Code != http.StatusUnauthorized {
		t.Errorf("got %d %s (engine called: %v), want 401 from the engine", w.Code, w.Body, engine.gotHold != nil)
	}
}
