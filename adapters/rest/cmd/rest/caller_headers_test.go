// Tests for withCustomer and callerHeaders (caller_headers.go): the customer's way from the client's request to the
// engine call.

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// engineCallHeaders sends a client request with the given Boldly-Customer-Id ("" for none) through withCustomer,
// makes an engine call through callerHeaders inside it, as a handler would, and returns the headers that call got.
func engineCallHeaders(t *testing.T, customer string) http.Header {
	t.Helper()
	var got http.Header
	// The engine call itself, replaced by one that only keeps its headers.
	engineCall := func(_ context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		got = req.Header()
		return nil, nil
	}
	handler := withCustomer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		req := connect.NewRequest(&inventoryv1.PlaceHoldRequest{})
		_, _ = callerHeaders()(engineCall)(r.Context(), req)
	}))

	r := httptest.NewRequest(http.MethodPost, "/v1/holds", nil)
	if customer != "" {
		r.Header.Set(caller.CustomerHeader, customer)
	}
	handler.ServeHTTP(httptest.NewRecorder(), r)
	return got
}

func TestEngineCallWithCustomerHeaderGivesCustomerAndVia(t *testing.T) {
	const elena = "00000005-0000-7000-8000-000000000001"
	got := engineCallHeaders(t, elena)
	if c, v := got.Get(caller.CustomerHeader), got.Get(caller.ViaHeader); c != elena || v != caller.ViaREST {
		t.Errorf("got customer %q via %q, want %q via %q", c, v, elena, caller.ViaREST)
	}
}

func TestEngineCallWithoutCustomerHeaderGivesViaOnly(t *testing.T) {
	got := engineCallHeaders(t, "")
	if c, v := got.Get(caller.CustomerHeader), got.Get(caller.ViaHeader); c != "" || v != caller.ViaREST {
		t.Errorf("got customer %q via %q, want none via %q", c, v, caller.ViaREST)
	}
}
