// Tests for the REST API's operations (server.go), through the whole router, with a fake engine. No engine needed.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// fakeEngine stands in for the engine's client: it answers every call with what the test gave it.
type fakeEngine struct {
	voyage        *catalogv1.Voyage                  // the voyage GetVoyage answers with
	voyages       []*catalogv1.Voyage                // the page ListVoyages answers with
	nextPageToken string                             // ListVoyages' next_page_token; "" on the last page
	availability  []*inventoryv1.CabinAvailability   // the cabins left GetVoyageAvailability answers with
	treks         []*inventoryv1.TrekAvailability    // the trek places left GetVoyageAvailability answers with
	prices        *pricingv1.GetVoyagePricesResponse // what GetVoyagePrices answers with
	hold          *inventoryv1.Hold                  // the hold PlaceHold and GetHold answer with
	booking       *bookingv1.Booking                 // the booking every booking call answers with
	language      string                             // the language the voyage calls say they chose (Content-Language)
	err           error                              // if set, every call fails with it

	gotLanguage []string                        // the Accept-Language headers the last voyage call came with, for the test to check
	gotList     *catalogv1.ListVoyagesRequest   // what ListVoyages was asked, for the test to check
	gotHold     *inventoryv1.PlaceHoldRequest   // what PlaceHold was asked, for the test to check
	gotGetHold  *inventoryv1.GetHoldRequest     // what GetHold was asked, for the test to check
	gotConfirm  *bookingv1.ConfirmHoldRequest   // what ConfirmHold was asked, for the test to check
	gotCancel   *bookingv1.CancelBookingRequest // what CancelBooking was asked, for the test to check
	gotGet      *bookingv1.GetBookingRequest    // what GetBooking was asked, for the test to check
}

func (f *fakeEngine) GetVoyage(_ context.Context, req *connect.Request[catalogv1.GetVoyageRequest]) (*connect.Response[catalogv1.GetVoyageResponse], error) {
	f.gotLanguage = req.Header().Values("Accept-Language")
	if f.err != nil {
		return nil, f.err
	}
	res := connect.NewResponse(&catalogv1.GetVoyageResponse{Voyage: f.voyage})
	res.Header().Set("Content-Language", f.language)
	return res, nil
}

func (f *fakeEngine) ListVoyages(_ context.Context, req *connect.Request[catalogv1.ListVoyagesRequest]) (*connect.Response[catalogv1.ListVoyagesResponse], error) {
	f.gotList = req.Msg
	f.gotLanguage = req.Header().Values("Accept-Language")
	if f.err != nil {
		return nil, f.err
	}
	res := connect.NewResponse(&catalogv1.ListVoyagesResponse{Voyages: f.voyages, NextPageToken: f.nextPageToken})
	res.Header().Set("Content-Language", f.language)
	return res, nil
}

func (f *fakeEngine) GetVoyageAvailability(context.Context, *connect.Request[inventoryv1.GetVoyageAvailabilityRequest]) (*connect.Response[inventoryv1.GetVoyageAvailabilityResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&inventoryv1.GetVoyageAvailabilityResponse{CabinClasses: f.availability, Treks: f.treks}), nil
}

func (f *fakeEngine) GetVoyagePrices(context.Context, *connect.Request[pricingv1.GetVoyagePricesRequest]) (*connect.Response[pricingv1.GetVoyagePricesResponse], error) {
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.prices), nil
}

func (f *fakeEngine) PlaceHold(_ context.Context, req *connect.Request[inventoryv1.PlaceHoldRequest]) (*connect.Response[inventoryv1.PlaceHoldResponse], error) {
	f.gotHold = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&inventoryv1.PlaceHoldResponse{Hold: f.hold}), nil
}

func (f *fakeEngine) GetHold(_ context.Context, req *connect.Request[inventoryv1.GetHoldRequest]) (*connect.Response[inventoryv1.GetHoldResponse], error) {
	f.gotGetHold = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&inventoryv1.GetHoldResponse{Hold: f.hold}), nil
}

func (f *fakeEngine) ConfirmHold(_ context.Context, req *connect.Request[bookingv1.ConfirmHoldRequest]) (*connect.Response[bookingv1.ConfirmHoldResponse], error) {
	f.gotConfirm = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&bookingv1.ConfirmHoldResponse{Booking: f.booking}), nil
}

func (f *fakeEngine) CancelBooking(_ context.Context, req *connect.Request[bookingv1.CancelBookingRequest]) (*connect.Response[bookingv1.CancelBookingResponse], error) {
	f.gotCancel = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&bookingv1.CancelBookingResponse{Booking: f.booking}), nil
}

func (f *fakeEngine) GetBooking(_ context.Context, req *connect.Request[bookingv1.GetBookingRequest]) (*connect.Response[bookingv1.GetBookingResponse], error) {
	f.gotGet = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(&bookingv1.GetBookingResponse{Booking: f.booking}), nil
}

// One voyage: the engine's answer becomes the REST answer, with the status openapi.yaml promises.
func TestGetVoyage(t *testing.T) {
	withoutTreks := engineVoyage()
	withoutTreks.Itinerary[0].Treks = nil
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
		{name: "port call without treks gives an empty list, not null",
			engine: fakeEngine{voyage: withoutTreks}, wantStatus: 200, wantBody: `"treks":[]`},
		{name: "voyage the engine doesn't have gives 404 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeNotFound, errors.New(`voyage "x" not found`))},
			wantStatus: 404, wantBody: `voyage \"x\" not found`},
		{name: "input the engine refuses gives 400 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeInvalidArgument, errors.New("id is not a UUID"))},
			wantStatus: 400, wantBody: "id is not a UUID"},
		{name: "engine not reachable gives 503 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))},
			wantStatus: 503, wantBody: `"detail":"the service is unavailable; try again later"`},
		{name: "engine answering too late gives 504 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeDeadlineExceeded, errors.New("timeout"))},
			wantStatus: 504, wantBody: `"detail":"the service took too long to answer; try again later"`},
		{name: "voyage REST can't show gives 500 without details",
			engine: fakeEngine{voyage: spoiled}, wantStatus: 500, wantBody: `"detail":"internal error"`},
		{name: "engine error openapi.yaml doesn't list here gives 500 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeFailedPrecondition, errors.New("not allowed"))},
			wantStatus: 500, wantBody: `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), &tt.engine).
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

// Cabins left: the engine's answer becomes the REST answer, with the status openapi.yaml promises.
func TestGetVoyageAvailability(t *testing.T) {
	tests := []struct {
		name       string
		engine     fakeEngine
		wantStatus int
		wantBody   string // text the answer must contain
	}{
		{name: "voyage the engine has gives 200 with cabins and trek places left",
			engine: fakeEngine{
				availability: []*inventoryv1.CabinAvailability{{CabinClassId: cabinClassID, CabinsLeft: 2}},
				treks:        []*inventoryv1.TrekAvailability{{TrekId: trekID, PlacesLeft: 4}},
			},
			wantStatus: 200, wantBody: `{"cabinClasses":[{"cabinClassId":"` + cabinClassID + `","cabinsLeft":2}],` +
				`"treks":[{"placesLeft":4,"trekId":"` + trekID + `"}]}`},
		{name: "nothing to list gives 200 with empty lists, not null",
			engine: fakeEngine{}, wantStatus: 200, wantBody: `{"cabinClasses":[],"treks":[]}`},
		{name: "voyage the engine doesn't have gives 404 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeNotFound, errors.New(`voyage "x" not found`))},
			wantStatus: 404, wantBody: `voyage \"x\" not found`},
		{name: "engine not reachable gives 503 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))},
			wantStatus: 503, wantBody: `"detail":"the service is unavailable; try again later"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), &tt.engine).
				ServeHTTP(w, httptest.NewRequest("GET", "/v1/voyages/"+voyageID+"/availability", nil))

			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got answer %s, want it to contain %s", w.Body, tt.wantBody)
			}
		})
	}
}

// A page of voyages: the engine's page becomes the REST page, with the status openapi.yaml promises.
func TestListVoyages(t *testing.T) {
	tests := []struct {
		name       string
		engine     fakeEngine
		wantStatus int
		wantBody   string // text the answer must contain
		wantNot    string // text the answer must not contain; "" to skip
	}{
		{name: "a page with more after it gives 200 with nextPageToken",
			engine:     fakeEngine{voyages: []*catalogv1.Voyage{engineVoyage()}, nextPageToken: "next"},
			wantStatus: 200, wantBody: `"nextPageToken":"next"`},
		{name: "the last page gives 200 without nextPageToken",
			engine:     fakeEngine{voyages: []*catalogv1.Voyage{engineVoyage()}},
			wantStatus: 200, wantBody: `"name":"Nebula Rim Expedition"`, wantNot: "nextPageToken"},
		{name: "no voyages gives 200 with an empty list, not null",
			engine: fakeEngine{}, wantStatus: 200, wantBody: `"voyages":[]`},
		{name: "page token the engine refuses gives 400 with the engine's message",
			engine:     fakeEngine{err: connect.NewError(connect.CodeInvalidArgument, errors.New("page_token is not valid"))},
			wantStatus: 400, wantBody: "page_token is not valid"},
		{name: "not found from the engine gives 500, as openapi.yaml promises no 404 here",
			engine:     fakeEngine{err: connect.NewError(connect.CodeNotFound, errors.New("not found"))},
			wantStatus: 500, wantBody: `"detail":"internal error"`},
		{name: "engine not reachable gives 503 without details",
			engine:     fakeEngine{err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))},
			wantStatus: 503, wantBody: `"detail":"the service is unavailable; try again later"`, wantNot: "connection refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), &tt.engine).
				ServeHTTP(w, httptest.NewRequest("GET", "/v1/voyages", nil))

			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if !json.Valid(w.Body.Bytes()) {
				t.Fatalf("answer is not JSON: %s", w.Body)
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got answer %s, want it to contain %s", w.Body, tt.wantBody)
			}
			if tt.wantNot != "" && strings.Contains(w.Body.String(), tt.wantNot) {
				t.Errorf("got answer %s, want it without %s", w.Body, tt.wantNot)
			}
		})
	}
}

// The page settings reach the engine; left out, they reach it as "default" (0) and "first page" ("").
func TestListVoyagesPassesPageSettings(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		wantSize  int32
		wantToken string
	}{
		{name: "settings given are passed on", query: "?pageSize=5&pageToken=next", wantSize: 5, wantToken: "next"},
		{name: "settings left out are passed on as 0 and empty", query: "", wantSize: 0, wantToken: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{}
			newHandler(slog.New(slog.DiscardHandler), engine).
				ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/voyages"+tt.query, nil))

			if engine.gotList.GetPageSize() != tt.wantSize || engine.gotList.GetPageToken() != tt.wantToken {
				t.Errorf("engine got page size %d token %q, want %d %q",
					engine.gotList.GetPageSize(), engine.gotList.GetPageToken(), tt.wantSize, tt.wantToken)
			}
		})
	}
}

// A client that hung up gets no answer, and our log gets no error line: nothing is broken on our side.
func TestClientThatLeftIsNotAnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the client has already hung up when the request is handled

	var log bytes.Buffer
	engine := &fakeEngine{err: connect.NewError(connect.CodeCanceled, context.Canceled)}
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.NewJSONHandler(&log, nil)), engine).
		ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", "/v1/voyages", nil))

	if w.Code != statusClientClosedRequest {
		t.Errorf("got status %d, want %d", w.Code, statusClientClosedRequest)
	}
	if w.Body.Len() != 0 {
		t.Errorf("got answer %s, want none", w.Body)
	}
	if strings.Contains(log.String(), `"level":"ERROR"`) {
		t.Errorf("got an error line in the log, want none:\n%s", log.String())
	}
}
