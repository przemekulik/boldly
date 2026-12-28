// ListVoyages: the voyage list, one page at a time.

package catalog

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/language"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

const (
	defaultPageSize = 20  // when the client sends page_size 0
	maxPageSize     = 100 // larger requests are reduced to this
)

// ListVoyages returns one page of voyages, soonest departure first, and a token for the next page.
func (s *Service) ListVoyages(
	ctx context.Context,
	req *connect.Request[catalogv1.ListVoyagesRequest],
) (*connect.Response[catalogv1.ListVoyagesResponse], error) {
	size := req.Msg.GetPageSize()
	switch {
	case size < 0:
		return nil, s.errs.Reject(ctx, "page_size is negative", errors.New("the page size must not be negative"))
	case size == 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}
	after, err := decodePageToken(req.Msg.GetPageToken()) // where the previous page ended
	if err != nil {
		return nil, s.errs.Reject(ctx, "page_token is not valid", err)
	}

	// Ask for one voyage more than the page holds: if it comes back, there is a next page.
	rows, err := s.q.ListVoyages(ctx, db.ListVoyagesParams{
		AfterDepartsAt: after.departsAt,
		AfterID:        after.id,
		PageSize:       size + 1,
	})
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list voyages: %w", err))
	}
	nextPageToken := "" // empty = this is the last page
	if len(rows) > int(size) {
		rows = rows[:size] // drop the extra voyage; it starts the next page
		last := rows[len(rows)-1].Voyage
		nextPageToken = encodePageToken(pagePosition{departsAt: last.DepartsAt, id: last.ID})
	}

	lang := language.Choose(req.Header().Get("Accept-Language"))
	voyages, err := s.toVoyages(ctx, rows, lang)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	res := connect.NewResponse(&catalogv1.ListVoyagesResponse{Voyages: voyages, NextPageToken: nextPageToken})
	res.Header().Set("Content-Language", lang) // says which language we chose (ADR 0021)
	return res, nil
}
