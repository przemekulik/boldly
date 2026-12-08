// clientProblem: deciding how an error from the engine is answered to the REST client.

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
// For every other error, ok is false: that is our fault, so the caller returns the error, and the client gets
// 500 without details while the error goes to our log (handler.go).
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
	case connect.CodeNotFound: // what the client asked for doesn't exist
		status = http.StatusNotFound // 404
	default: // any other code: our fault
		return api.Problem{}, false
	}

	message := engineErr.Message() // the engine's message for the client, without Connect's code in front
	return api.Problem{Title: http.StatusText(status), Status: status, Detail: &message}, true
}
