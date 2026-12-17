// Package caller says who asked the engine for something and through which adapter, read from two headers that
// travel with every engine call (Connect calls them request metadata).
//
// Every adapter sets them on its way to the engine; the engine reads them with FromHeader:
//
//	Boldly-Customer-Id  the customer the call is for. Until sign-in exists (phase 6), adapters copy what the
//	                    client claims, unchecked (shortcut, #20); after that they write it from the verified
//	                    token. The engine's side stays the same.
//	Boldly-Via          which adapter the call came through ("rest", later "graphql", "mcp", …), for the audit
//	                    record (ADR 0007). Missing means the call came straight to the engine ("direct").
//
// The names live here, in one place, so the adapters (writers) and the engine (reader) can't drift apart.
package caller

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"
)

// The header names. Go's http.Header looks names up regardless of case, so the spelling here is only for reading.
const (
	CustomerHeader = "Boldly-Customer-Id"
	ViaHeader      = "Boldly-Via"
)

// The doors a call can come through. Each new adapter adds its value here, so the audit record only ever holds
// a known value, never whatever a caller typed.
const (
	ViaDirect = "direct" // no adapter: someone called the engine itself (tests, scripts)
	ViaREST   = "rest"
)

var knownVias = []string{ViaDirect, ViaREST}

// Caller is who asked and through which door.
type Caller struct {
	CustomerID string // a UUID in its standard lowercase form
	Via        string // one of the Via… constants
}

// ErrNoCaller is returned (wrapped) by FromHeader whenever it can't tell who is asking: a missing or malformed
// customer, or an unknown door. The engine answers every such call with "unauthenticated". Callers check it with
// errors.Is, which also sees through the wrapping (%w) that adds the detail.
var ErrNoCaller = errors.New("caller unknown")

// FromHeader reads the caller from a call's headers (in the engine: req.Header() of a connect.Request). It checks
// only the form of the values; whether that customer exists is for the database to say.
func FromHeader(h http.Header) (Caller, error) {
	raw := h.Get(CustomerHeader)
	if raw == "" {
		return Caller{}, fmt.Errorf("%w: no %s header", ErrNoCaller, CustomerHeader)
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		// The value itself stays out of the message: it is the caller's input and may be anything.
		return Caller{}, fmt.Errorf("%w: %s is not a UUID", ErrNoCaller, CustomerHeader)
	}

	via := h.Get(ViaHeader)
	if via == "" {
		via = ViaDirect
	}
	if !slices.Contains(knownVias, via) {
		return Caller{}, fmt.Errorf("%w: unknown %s", ErrNoCaller, ViaHeader)
	}
	return Caller{CustomerID: id.String(), Via: via}, nil
}
