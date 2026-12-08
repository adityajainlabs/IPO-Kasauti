package ipos

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
)

// Order of GET /ipos: status rank (open, upcoming, closed, listed, archived), then open_date
// (open/upcoming: oldest first; closed/listed/archived: newest first), then id.
// The repository's SQL computes the same rank and key; both must stay in step.

// StatusRank is the status's position in the list order; -1 for an unknown status.
func StatusRank(status string) int { return slices.Index(Statuses, status) }

// SortKey: open/upcoming par open_date ke din (ASC), baaki par minus din (yaani DESC).
func SortKey(status string, openDate Date) (rank, key int) {
	rank = StatusRank(status)
	key = openDate.days()
	if rank >= 2 {
		key = -key
	}
	return rank, key
}

// Cursor is the position after the last item of a page. Clients see it only as an opaque string.
type Cursor struct {
	V      int    `json:"v"`
	Rank   int    `json:"r"`
	Key    int    `json:"k"`
	ID     string `json:"i"`
	Filter string `json:"f"`
}

const cursorVersion = 1

// errBadCursor: kabhi client ka value message me nahi.
var errBadCursor = errors.New("invalid cursor")

// FilterHash ties a cursor to the filters it was made with (statuses in any order, board, q).
func FilterHash(statuses []string, board, q string) string {
	s := slices.Clone(statuses)
	slices.Sort(s)
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.Join(s, ",") + "|" + board + "|" + strings.ToLower(q)))
	return fmt.Sprintf("%08x", h.Sum32())
}

// CursorAfter is the cursor pointing just past item.
func CursorAfter(item IPOSummary, filter string) Cursor {
	rank, key := SortKey(item.Status, item.OpenDate)
	return Cursor{V: cursorVersion, Rank: rank, Key: key, ID: item.ID, Filter: filter}
}

// Encode returns the opaque base64url form.
func (c Cursor) Encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor parses s and checks it was made for the same filter.
func DecodeCursor(s, filter string) (*Cursor, error) {
	if len(s) > 256 {
		return nil, errBadCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, errBadCursor
	}
	var c Cursor
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, errBadCursor
	}
	if c.V != cursorVersion || c.Rank < 0 || c.Rank >= len(Statuses) || !uuidRe.MatchString(c.ID) {
		return nil, errBadCursor
	}
	if c.Filter != filter {
		return nil, errBadCursor
	}
	return &c, nil
}

// Before reports whether position (rank, key, id) is at or before c, i.e. not on the next page.
// For fakes that mirror the SQL row comparison; ids are lowercase, so string order = uuid order.
func (c Cursor) Before(rank, key int, id string) bool {
	if rank != c.Rank {
		return rank < c.Rank
	}
	if key != c.Key {
		return key < c.Key
	}
	return id <= c.ID
}
