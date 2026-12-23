// clientProblem, engineUnavailable and engineTooSlow: deciding how an error from the engine is answered to the REST
// client.

package main

import (
	"errors"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
)

// clientProblem decides whether an error from the engine is something the client should hear about (their input,
// or something that doesn't exist) and, if so, returns the Problem Details answer for it, with ok true.
//
// For every other error, ok is false: that is our side's problem, so the caller returns the error, and the client
// gets 503, 504 or 500 without details while the error goes to our log (handler.go).
func clientProblem(err error) (problem api.Problem, ok bool) {
	// Find the engine's error inside err (it may be wrapped); anything else isn't from the engine.
	engineErr, found := errors.AsType[*connect.Error](err)
	if !found {
		return api.Problem{}, false
	}

	var status int
	switch engineErr.Code() {
	case connect.CodeInvalidArgument: // the client's input was wrong
		status = http.StatusBadRequest // 400
	case connect.CodeUnauthenticated: // no customer, or one that doesn't exist
		status = http.StatusUnauthorized // 401
	case connect.CodeNotFound: // what the client asked for doesn't exist
		status = http.StatusNotFound // 404
	case connect.CodeFailedPrecondition: // a valid request the current state doesn't allow, e.g. too few cabins left
		status = http.StatusConflict // 409
	case connect.CodeAlreadyExists: // an idempotency key already used for a different request
		status = http.StatusUnprocessableEntity // 422, as the Idempotency-Key header's IETF draft says
	default: // any other code: our fault
		return api.Problem{}, false
	}

	message := engineErr.Message() // the engine's message for the client, without Connect's code in front
	return api.Problem{Title: http.StatusText(status), Status: status, Detail: &message}, true
}

// engineUnavailable reports whether err means the engine could not be reached (it is stopped, restarting or
// overloaded). The client then gets 503 instead of 500: nothing is broken in what they asked, and trying again
// later can work. Connect gives this code when no connection could be made, but also when it broke before the answer
// came: a change may have been saved, so the client must repeat the same request, not make a new one.
func engineUnavailable(err error) bool {
	return connect.CodeOf(err) == connect.CodeUnavailable
}

// engineTooSlow reports whether err means the engine didn't answer within our time limit (the engine client's
// Timeout in main.go). The client then gets 504: we waited for the service behind us and gave up.
func engineTooSlow(err error) bool {
	return connect.CodeOf(err) == connect.CodeDeadlineExceeded
}
