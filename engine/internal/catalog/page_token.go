// The page token: the bookmark that lets clients fetch the voyage list one page at a time.

package catalog

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// pagePosition is where a page of voyages ends: the last voyage's departure time and ID.
// The next page starts right after it (see the ListVoyages query in engine/queries/catalog.sql).
type pagePosition struct {
	departsAt time.Time
	id        string
}

// firstPage is a position before every voyage: the earliest possible time and the lowest possible ID.
var firstPage = pagePosition{id: "00000000-0000-0000-0000-000000000000"}

var errInvalidPageToken = errors.New("page_token is not valid; pass next_page_token from a previous response unchanged")

// encodePageToken turns a position into the page_token text that clients pass back.
// Base64 makes it one opaque piece of text: clients should pass it back, not read or build it.
func encodePageToken(p pagePosition) string {
	raw := p.departsAt.UTC().Format(time.RFC3339Nano) + "|" + p.id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// decodePageToken reads a page_token from a client. An empty token means the first page.
// The token comes from outside, so every part of it is checked.
func decodePageToken(token string) (pagePosition, error) {
	if token == "" {
		return firstPage, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return pagePosition{}, errInvalidPageToken
	}
	timeText, id, found := strings.Cut(string(raw), "|")
	if !found {
		return pagePosition{}, errInvalidPageToken
	}
	departsAt, err := time.Parse(time.RFC3339Nano, timeText)
	if err != nil {
		return pagePosition{}, errInvalidPageToken
	}
	if err := new(pgtype.UUID).Scan(id); err != nil {
		return pagePosition{}, errInvalidPageToken
	}
	return pagePosition{departsAt: departsAt, id: id}, nil
}
