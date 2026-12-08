// Tests for the REST API's operations (server.go), through the whole router, with a fake engine. No engine needed.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// fakeEngine stands in for the engine's client: it answers every call with what the test gave it.
type fakeEngine struct {
	voyage *catalogv1.Voyage // the voyage GetVoyage answers with
	err    error             // if set, every call fails with it
}

func (f fakeEngine) GetVoyage(context.Context, *connect.Request[catalogv1.GetVoyageRequest]) (*connect.Response[catalogv1.GetVoyageResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&catalogv1.GetVoyageResponse{Voyage: f.voyage}), nil
}

func (f fakeEngine) ListVoyages(context.Context, *connect.Request[catalogv1.ListVoyagesRequest]) (*connect.Response[catalogv1.ListVoyagesResponse], error) {
	return nil, errors.New("not used yet")
}

// One voyage: the engine's answer becomes the REST answer, with the status openapi.yaml promises.
func TestGetVoyage(t *testing.T) {
	spoiled := engineVoyage()
	spoiled.Status = catalogv1.VoyageStatus_VOYAGE_STATUS_UNSPECIFIED

	tests := []struct {
		name       string
		engine     fakeEngine
		wantStatus int
		wantBody   string // text the answer must contain
	}{
		{name: "voyage the engine has gives 200 with the voyage",
			engine: fakeEngine{voyage: engineVoyage()}, wantStatus: 200, wantBody: `"name":"Nebula Rim Expedition"`},
		{name: "voyage the engine doesn't have gives 404 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeNotFound, errors.New(`voyage "x" not found`))},
			wantStatus: 404, wantBody: `voyage \"x\" not found`},
		{name: "input the engine refuses gives 400 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeInvalidArgument, errors.New("id is not a UUID"))},
			wantStatus: 400, wantBody: "id is not a UUID"},
		{name: "engine not reachable gives 500 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))},
			wantStatus: 500, wantBody: `"detail":"internal error"`},
		{name: "voyage REST can't show gives 500 without details",
			engine: fakeEngine{voyage: spoiled}, wantStatus: 500, wantBody: `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), tt.engine).
				ServeHTTP(w, httptest.NewRequest("GET", "/v1/voyages/"+voyageID, nil))

			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if !json.Valid(w.Body.Bytes()) {
				t.Fatalf("answer is not JSON: %s", w.Body)
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got answer %s, want it to contain %s", w.Body, tt.wantBody)
			}
		})
	}
}
