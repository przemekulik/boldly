// Package rpcerr builds the error part of an answer to an engine call, the same way in every module, and writes
// the log line that goes with it (ADR 0007). Only for answers: work with no caller waiting (e.g. background loops)
// just logs its errors.
package rpcerr

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
)

// Errors holds the two loggers its methods write to. Each module's Service keeps one, made by New.
type Errors struct {
	app      *slog.Logger // for errors that are our fault ("kind":"app")
	security *slog.Logger // for input we refuse ("kind":"security")
}

// New returns an Errors that writes to logger, adding the kind to each line. Whoever creates the Service decides
// where the lines go (stdout in the engine, memory in tests).
func New(logger *slog.Logger) Errors {
	return Errors{
		app:      logger.With("kind", "app"),
		security: logger.With("kind", "security"),
	}
}

// Hide is for errors that are our fault, not the client's: it writes the real error to our log and returns a
// generic one, so details about our system never reach clients. ctx is the request's, like every function on a
// request's path receives it.
func (e Errors) Hide(ctx context.Context, err error) error {
	e.app.ErrorContext(ctx, "request failed", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

// Reject is for input the client got wrong: it writes one security line (ADR 0007, input.rejected) with a fixed
// reason, and returns err to the client as "invalid argument". The reason never holds the client's value: that can
// be anything, including personal data, and doesn't belong in our log.
func (e Errors) Reject(ctx context.Context, reason string, err error) error {
	e.security.WarnContext(ctx, "input rejected", "event", "input.rejected", "reason", reason)
	return connect.NewError(connect.CodeInvalidArgument, err)
}

// RejectCaller is Reject for calls that don't say who is asking (no or malformed Boldly-Customer-Id, see
// internal/caller): the same security line, but the client gets "unauthenticated", the code for "who are you?".
func (e Errors) RejectCaller(ctx context.Context, reason string, err error) error {
	e.security.WarnContext(ctx, "input rejected", "event", "input.rejected", "reason", reason)
	return connect.NewError(connect.CodeUnauthenticated, err)
}
