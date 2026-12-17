// PlaceHold: claims cabins on one voyage for a while, all or nothing (ADR 0012).

package inventory

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// PlaceHold claims the asked cabins for the customer in the call's headers, until the hold expires.
func (s *Service) PlaceHold(
	ctx context.Context,
	req *connect.Request[inventoryv1.PlaceHoldRequest],
) (*connect.Response[inventoryv1.PlaceHoldResponse], error) {
	// Who is asking, from the headers the adapter set (internal/caller).
	if _, err := caller.FromHeader(req.Header()); err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	// The request's form; its error message is a fixed reason, so it serves as the log's reason too.
	if _, err := readPlaceHold(req.Msg); err != nil {
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	// TEMPORARY: the transaction that places the hold replaces this line next.
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("placing holds is not built yet"))
}
