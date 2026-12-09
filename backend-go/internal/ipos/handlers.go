package ipos

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
)

// Cache-Control values (sirf 200 par).
const (
	CacheList         = "public, max-age=60"
	CacheDetail       = "public, max-age=60"
	CacheSubscription = "public, max-age=30"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
	// MinQuery / MaxQuery: ?q= ki lambai (trim ke baad, runes).
	MinQuery = 2
	MaxQuery = 50
)

// ---- inputs / outputs ----

type listInput struct {
	Status []string `query:"status" enum:"open,upcoming,closed,listed,archived" maxItems:"5" doc:"Comma-separated statuses. Default: open,upcoming,closed."`
	Board  string   `query:"board" enum:"mainboard,sme" doc:"Only this board. Default: both."`
	Limit  int      `query:"limit" minimum:"1" maximum:"100" default:"20" doc:"Items per page."`
	Cursor string   `query:"cursor" maxLength:"256" doc:"next_cursor from the previous page. Use it with the same status, board and q."`
	Q      string   `query:"q" maxLength:"100" doc:"Search company_name or symbol (case-insensitive, 2-50 characters). With q and no status, every status is searched."`
}

type idInput struct {
	ID string `path:"id" pattern:"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$" patternDescription:"uuid" doc:"IPO id (UUID)."`
}

// ListPage is the data of GET /api/v1/ipos.
type ListPage struct {
	Items      []IPOSummary `json:"items" nullable:"false"`
	NextCursor *string      `json:"next_cursor" doc:"Pass as cursor for the next page; null on the last page."`
}

// Subscription is the data of GET /api/v1/ipos/{id}/subscription.
type Subscription struct {
	IPOID      string            `json:"ipo_id" format:"uuid"`
	CapturedAt *time.Time        `json:"captured_at" doc:"Newest captured_at among the categories; null when there is no data yet."`
	Categories []SubscriptionRow `json:"categories" nullable:"false" doc:"Empty when NSE has no subscription data yet."`
}

type listOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[ListPage]
}

type detailOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[IPODetail]
}

type subscriptionOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[Subscription]
}

// Register mounts the IPO routes on the /api/v1 group. repo is read on every request (nil =
// database not configured -> 503), so tests can swap in a fake after the app is built.
func Register(v1 huma.API, repo func() Repository) {
	registerCalendar(v1, repo)

	errs := []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusServiceUnavailable}

	huma.Register(v1, huma.Operation{
		OperationID: "list-ipos",
		Method:      http.MethodGet,
		Path:        "/ipos",
		Summary:     "List IPOs",
		Description: "Open first, then upcoming, then closed (then listed, archived). Within open and " +
			"upcoming the earliest open_date comes first; within the others the latest. Cursor pagination.",
		Tags:   []string{"ipos"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		r := repo()
		if r == nil {
			return nil, apierr.DatabaseNotConfigured()
		}
		q, err := normaliseQuery(in.Q)
		if err != nil {
			return nil, err
		}
		statuses := normaliseStatuses(in.Status)
		if q != "" && len(in.Status) == 0 {
			statuses = slices.Clone(Statuses) // naam se khoj: purane IPO bhi
		}
		filter := FilterHash(statuses, in.Board, q)
		var after *Cursor
		if in.Cursor != "" {
			c, err := DecodeCursor(in.Cursor, filter)
			if err != nil {
				return nil, invalidCursor()
			}
			after = c
		}
		limit := in.Limit
		if limit == 0 {
			limit = DefaultLimit
		}
		items, err := r.List(ctx, ListParams{Statuses: statuses, Board: in.Board, Query: q, After: after, Fetch: limit + 1})
		if err != nil {
			return nil, mapErr(err)
		}
		if items == nil {
			items = []IPOSummary{}
		}
		page := ListPage{Items: items}
		if len(items) > limit {
			page.Items = items[:limit]
			next := CursorAfter(page.Items[limit-1], filter).Encode()
			page.NextCursor = &next
		}
		for i := range page.Items {
			page.Items[i].MinInvestment = MinInvestment(page.Items[i].PriceMax, page.Items[i].MinBidQuantity, page.Items[i].LotSize)
			page.Items[i].Initials = Initials(page.Items[i].CompanyName)
		}
		return &listOutput{CacheControl: CacheList, Body: apierr.Envelope[ListPage]{Data: page}}, nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "get-ipo",
		Method:      http.MethodGet,
		Path:        "/ipos/{id}",
		Summary:     "Get one IPO",
		Tags:        []string{"ipos"},
		Errors:      errs,
	}, func(ctx context.Context, in *idInput) (*detailOutput, error) {
		r := repo()
		if r == nil {
			return nil, apierr.DatabaseNotConfigured()
		}
		d, err := r.Get(ctx, strings.ToLower(in.ID))
		if err != nil {
			return nil, mapErr(err)
		}
		d.MinInvestment = MinInvestment(d.PriceMax, d.MinBidQuantity, d.LotSize)
		d.Initials = Initials(d.CompanyName)
		return &detailOutput{CacheControl: CacheDetail, Body: apierr.Envelope[IPODetail]{Data: *d}}, nil
	})

	huma.Register(v1, huma.Operation{
		OperationID: "get-ipo-subscription",
		Method:      http.MethodGet,
		Path:        "/ipos/{id}/subscription",
		Summary:     "Latest subscription (demand) by category",
		Description: "404 when the IPO does not exist. 200 with an empty categories list when the IPO " +
			"exists but there is no subscription data yet.",
		Tags:   []string{"ipos"},
		Errors: errs,
	}, func(ctx context.Context, in *idInput) (*subscriptionOutput, error) {
		r := repo()
		if r == nil {
			return nil, apierr.DatabaseNotConfigured()
		}
		id := strings.ToLower(in.ID)
		rows, err := r.Subscription(ctx, id)
		if err != nil {
			return nil, mapErr(err)
		}
		if rows == nil {
			rows = []SubscriptionRow{}
		}
		s := Subscription{IPOID: id, Categories: rows}
		for _, row := range rows {
			if s.CapturedAt == nil || row.CapturedAt.After(*s.CapturedAt) {
				t := row.CapturedAt
				s.CapturedAt = &t
			}
		}
		return &subscriptionOutput{CacheControl: CacheSubscription, Body: apierr.Envelope[Subscription]{Data: s}}, nil
	})
}

// normaliseStatuses: khaali -> default; duplicates hatao; list order me.
func normaliseStatuses(in []string) []string {
	if len(in) == 0 {
		return slices.Clone(DefaultStatuses)
	}
	out := []string{}
	for _, s := range Statuses {
		if slices.Contains(in, s) {
			out = append(out, s)
		}
	}
	return out
}

// normaliseQuery: trim; khaali = koi search nahi; 2-50 akshar. Error me value kabhi nahi.
func normaliseQuery(raw string) (string, error) {
	q := strings.Join(strings.Fields(raw), " ")
	if q == "" {
		return "", nil
	}
	if n := utf8.RuneCountInString(q); n < MinQuery || n > MaxQuery {
		return "", apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
			[]map[string]any{{"loc": []string{"query", "q"}, "message": "q must be 2-50 characters", "type": "value_error"}})
	}
	return q, nil
}

func invalidCursor() error {
	return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
		[]map[string]any{{"loc": []string{"query", "cursor"}, "message": "invalid cursor (use next_cursor with the same filters)", "type": "value_error"}})
}

func mapErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return apierr.NotFound("IPO not found.")
	}
	return err
}
