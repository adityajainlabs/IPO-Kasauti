package ipos_test

// HTTP tests: poora server.New (envelope, errors, request id) + in-memory fake repository.
// Koi DB nahi.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipos"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/server"
)

// ---- fake repository ----

type fakeRepo struct {
	items []ipos.IPODetail
	subs  map[string][]ipos.SubscriptionRow
	err   error // har call yahi lautaye (nil = normal)
	calls int
}

func summary(d ipos.IPODetail) ipos.IPOSummary {
	return ipos.IPOSummary{ID: d.ID, CompanyName: d.CompanyName, Symbol: d.Symbol, Board: d.Board,
		Status: d.Status, PriceMin: d.PriceMin, PriceMax: d.PriceMax, LotSize: d.LotSize, MinBidQuantity: d.MinBidQuantity,
		OpenDate: d.OpenDate, CloseDate: d.CloseDate, IssueSizeShares: d.IssueSizeShares, RegistrarName: d.RegistrarName,
		ExpectedAllotmentDate: d.ExpectedAllotmentDate, ExpectedListingDate: d.ExpectedListingDate, LogoURL: d.LogoURL}
}

// List mirrors the SQL: filter, order by (rank, key, id), keyset after the cursor, limit.
func (f *fakeRepo) List(_ context.Context, p ipos.ListParams) ([]ipos.IPOSummary, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	var out []ipos.IPOSummary
	for _, d := range f.items {
		if !slices.Contains(p.Statuses, d.Status) || (p.Board != "" && d.Board != p.Board) {
			continue
		}
		if q := strings.ToLower(p.Query); q != "" && !strings.Contains(strings.ToLower(d.CompanyName), q) &&
			!strings.Contains(strings.ToLower(d.Symbol), q) {
			continue
		}
		r, k := ipos.SortKey(d.Status, d.OpenDate)
		if p.After != nil && p.After.Before(r, k, d.ID) {
			continue
		}
		out = append(out, summary(d))
	}
	sort.Slice(out, func(i, j int) bool {
		ri, ki := ipos.SortKey(out[i].Status, out[i].OpenDate)
		rj, kj := ipos.SortKey(out[j].Status, out[j].OpenDate)
		if ri != rj {
			return ri < rj
		}
		if ki != kj {
			return ki < kj
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > p.Fetch {
		out = out[:p.Fetch]
	}
	return out, nil
}

// Calendar mirrors calendarSQL: koi bhi tareekh range me ho.
func (f *fakeRepo) Calendar(_ context.Context, from, to ipos.Date) ([]ipos.CalendarIPO, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	in := func(d *ipos.Date) bool {
		return d != nil && !d.Time().Before(from.Time()) && !d.Time().After(to.Time())
	}
	out := []ipos.CalendarIPO{}
	for _, d := range f.items {
		open := d.OpenDate
		if in(&open) || in(d.CloseDate) || in(d.ExpectedAllotmentDate) || in(d.ExpectedListingDate) {
			out = append(out, ipos.CalendarIPO{ID: d.ID, Symbol: d.Symbol, CompanyName: d.CompanyName, Board: d.Board,
				OpenDate: d.OpenDate, CloseDate: d.CloseDate, ExpectedAllotmentDate: d.ExpectedAllotmentDate,
				ExpectedListingDate: d.ExpectedListingDate, LogoURL: d.LogoURL})
		}
	}
	return out, nil
}

func (f *fakeRepo) Get(_ context.Context, id string) (*ipos.IPODetail, error) {

	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	for _, d := range f.items {
		if d.ID == id {
			c := d
			return &c, nil
		}
	}
	return nil, ipos.ErrNotFound
}

func (f *fakeRepo) Subscription(ctx context.Context, id string) ([]ipos.SubscriptionRow, error) {
	if _, err := f.Get(ctx, id); err != nil {
		return nil, err
	}
	return f.subs[id], nil
}

// ---- fixtures (nakli data) ----

func id(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func d(day int) ipos.Date { return ipos.NewDate(2026, 12, day) }

func dp(day int) *ipos.Date { v := d(day); return &v }

func ipo(n int, status, board string, open int) ipos.IPODetail {
	lot := int32(100 + n)
	shares := int64(1_000_000 * n)
	return ipos.IPODetail{
		ID: id(n), CompanyName: fmt.Sprintf("Company %d Ltd", n), Symbol: fmt.Sprintf("CO%d", n),
		Board: board, IssueType: "ipo", Status: status,
		PriceMin: ipos.ParseDecimal("95"), PriceMax: ipos.ParseDecimal("100.50"), LotSize: &lot,
		IssueSizeShares: &shares, OpenDate: d(open), CloseDate: dp(open + 2),
		UpdatedAt: time.Date(2026, 12, 8, 10, 0, 0, 0, ipos.IST),
	}
}

func fixtures() *fakeRepo {
	items := []ipos.IPODetail{
		ipo(1, "closed", "mainboard", 1),
		ipo(2, "open", "mainboard", 7),
		ipo(3, "upcoming", "sme", 12),
		ipo(4, "open", "sme", 5),
		ipo(5, "closed", "sme", 3),
		ipo(6, "upcoming", "mainboard", 10),
		ipo(7, "listed", "mainboard", 1),
		ipo(8, "archived", "sme", 1),
		ipo(9, "open", "mainboard", 7), // same open_date as 2: id decides
	}
	items[0].PriceMax = nil // min_investment null-safe
	minBid := int32(208)    // SME: 2 lot (lot 104)
	items[3].MinBidQuantity = &minBid
	items[3].Registrar, items[3].RegistrarName = strPtr("KARVY"), strPtr("KFin Technologies")
	items[3].ExpectedAllotmentDate, items[3].ExpectedListingDate = dp(8), dp(10)
	items[3].LogoURL = strPtr(testLogo)
	items[1].Registrar, items[1].RegistrarName = strPtr("NEWREG"), strPtr("NEWREG") // mapping nahi: code hi
	return &fakeRepo{items: items, subs: map[string][]ipos.SubscriptionRow{
		id(2): {
			{Category: "QIB", Quantity: 1000, BidCount: 3, CapturedAt: time.Date(2026, 12, 8, 15, 0, 0, 0, ipos.IST)},
			{Category: "RETAIL", SubCategory: strPtr("IND"), Quantity: 5000, BidCount: 50, CapturedAt: time.Date(2026, 12, 8, 16, 0, 0, 0, ipos.IST)},
		},
	}}
}

func strPtr(s string) *string { return &s }

const testLogo = "https://cdn.example.com/storage/v1/object/public/ipo-logos/x/abc.png"

// ---- app ----

type app struct {
	*server.App
	logs *bytes.Buffer
}

func newApp(t *testing.T, repo ipos.Repository) app {
	t.Helper()
	s, err := config.FromLookup(func(n string) (string, bool) {
		if n == "APP_ENV" {
			return "test", true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	a, err := server.New(s, logs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.IPOs = repo
	return app{a, logs}
}

func (a app) get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec
}

type listBody struct {
	Data struct {
		Items      []map[string]any `json:"items"`
		NextCursor *string          `json:"next_cursor"`
	} `json:"data"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("bad JSON %s", rec.Body)
	}
	return v
}

type errBody struct {
	Error struct {
		Code    string `json:"code"`
		Details []struct {
			Loc []string `json:"loc"`
		} `json:"details"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) errBody {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	e := decode[errBody](t, rec)
	if e.Error.Code != code || e.Error.RequestID == "" {
		t.Fatalf("error %s", rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "" {
		t.Fatalf("errors must not be cached: %q", rec.Header().Get("Cache-Control"))
	}
	return e
}

func ids(items []map[string]any) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it["id"].(string))
	}
	return out
}

// ---- list ----

func TestListDefaultFilterAndOrder(t *testing.T) {
	rec := newApp(t, fixtures()).get(t, "/api/v1/ipos")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("cache %q", rec.Header().Get("Cache-Control"))
	}
	b := decode[listBody](t, rec)
	// open (5th, 7th, 7th by id), upcoming (10th, 12th), closed newest first (3rd, 1st). No listed/archived.
	want := []string{id(4), id(2), id(9), id(6), id(3), id(5), id(1)}
	if got := ids(b.Data.Items); !slices.Equal(got, want) {
		t.Fatalf("order\n got %v\nwant %v", got, want)
	}
	if b.Data.NextCursor != nil {
		t.Fatal("single page must have next_cursor null")
	}
}

func TestListItemShape(t *testing.T) {
	b := decode[listBody](t, newApp(t, fixtures()).get(t, "/api/v1/ipos?status=open&board=sme"))
	if len(b.Data.Items) != 1 {
		t.Fatalf("items %v", b.Data.Items)
	}
	got, _ := json.Marshal(b.Data.Items[0])
	want := `{"board":"sme","close_date":"2026-12-07","company_name":"Company 4 Ltd",` +
		`"expected_allotment_date":"2026-12-08","expected_listing_date":"2026-12-10","id":"` + id(4) + `","initials":"C4",` +
		`"issue_size_shares":4000000,"logo_url":"` + testLogo + `","lot_size":104,"min_bid_quantity":208,"min_investment":20904,"open_date":"2026-12-05",` +
		`"price_max":100.5,"price_min":95,"registrar_name":"KFin Technologies","status":"open","symbol":"CO4"}`
	if string(got) != want {
		t.Fatalf("item\n got %s\nwant %s", got, want)
	}
}

func TestListMinInvestmentNullWhenPriceMissing(t *testing.T) {
	b := decode[listBody](t, newApp(t, fixtures()).get(t, "/api/v1/ipos?status=closed&board=mainboard"))
	it := b.Data.Items[0]
	if it["id"] != id(1) || it["min_investment"] != nil || it["price_max"] != nil {
		t.Fatalf("item %v", it)
	}
	if _, present := it["min_investment"]; !present {
		t.Fatal("min_investment must be present as null")
	}
}

func TestListMultiStatusAndBoard(t *testing.T) {
	a := newApp(t, fixtures())
	cases := map[string][]string{
		"/api/v1/ipos?status=listed,archived":         {id(7), id(8)},
		"/api/v1/ipos?status=archived,listed":         {id(7), id(8)},
		"/api/v1/ipos?status=open,open":               {id(4), id(2), id(9)},
		"/api/v1/ipos?status=closed&board=sme":        {id(5)},
		"/api/v1/ipos?board=mainboard":                {id(2), id(9), id(6), id(1)},
		"/api/v1/ipos?status=open,upcoming&board=sme": {id(4), id(3)},
	}
	for target, want := range cases {
		rec := a.get(t, target)
		if rec.Code != 200 {
			t.Fatalf("%s -> %d %s", target, rec.Code, rec.Body)
		}
		if got := ids(decode[listBody](t, rec).Data.Items); !slices.Equal(got, want) {
			t.Fatalf("%s\n got %v\nwant %v", target, got, want)
		}
	}
}

func TestListInvalidParams(t *testing.T) {
	a := newApp(t, fixtures())
	for target, loc := range map[string]string{
		"/api/v1/ipos?status=live":                        "status",
		"/api/v1/ipos?status=open,PAN123":                 "status",
		"/api/v1/ipos?board=nse":                          "board",
		"/api/v1/ipos?limit=0":                            "limit",
		"/api/v1/ipos?limit=101":                          "limit",
		"/api/v1/ipos?limit=abc":                          "limit",
		"/api/v1/ipos?cursor=zzz":                         "cursor",
		"/api/v1/ipos?cursor=" + strings.Repeat("A", 300): "cursor",
	} {
		rec := a.get(t, target)
		e := expectError(t, rec, 422, "validation_error")
		if len(e.Error.Details) == 0 || len(e.Error.Details[0].Loc) < 2 || !strings.HasPrefix(e.Error.Details[0].Loc[1], loc) {
			t.Fatalf("%s: details %s", target, rec.Body)
		}
		for _, echo := range []string{"live", "PAN123", "nse", "abc", "zzz"} {
			if strings.Contains(target, echo) && strings.Contains(withoutRequestID(rec.Body.String()), echo) {
				t.Fatalf("%s: input echoed: %s", target, rec.Body)
			}
		}
	}
}

// withoutRequestID: request_id random hex hai ("abc" jaisa kuch bhi aa sakta hai); echo jaanch se pehle hatao.
func withoutRequestID(body string) string {
	return regexp.MustCompile(`"request_id":"[^"]*"`).ReplaceAllString(body, "")
}

func TestListPaginationWalksEveryItemOnce(t *testing.T) {

	a := newApp(t, fixtures())
	all := "status=open,upcoming,closed,listed,archived"
	var seen []string
	var cursor string
	pages := 0
	for {
		target := "/api/v1/ipos?" + all + "&limit=4"
		if cursor != "" {
			target += "&cursor=" + url.QueryEscape(cursor)
		}
		rec := a.get(t, target)
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		b := decode[listBody](t, rec)
		pages++
		seen = append(seen, ids(b.Data.Items)...)
		if b.Data.NextCursor == nil {
			break
		}
		if len(b.Data.Items) != 4 || pages > 5 {
			t.Fatalf("page %d has %d items", pages, len(b.Data.Items))
		}
		cursor = *b.Data.NextCursor
	}
	want := []string{id(4), id(2), id(9), id(6), id(3), id(5), id(1), id(7), id(8)}
	if pages != 3 || !slices.Equal(seen, want) {
		t.Fatalf("pages=%d\n got %v\nwant %v", pages, seen, want)
	}
}

func TestListExactMultipleHasNoEmptyLastPage(t *testing.T) {
	b := decode[listBody](t, newApp(t, fixtures()).get(t, "/api/v1/ipos?status=open&limit=3"))
	if len(b.Data.Items) != 3 || b.Data.NextCursor != nil {
		t.Fatalf("got %d items, next %v", len(b.Data.Items), b.Data.NextCursor)
	}
}

func TestListCursorFromOtherFilterIsRejected(t *testing.T) {
	a := newApp(t, fixtures())
	b := decode[listBody](t, a.get(t, "/api/v1/ipos?limit=2"))
	if b.Data.NextCursor == nil {
		t.Fatal("expected a next page")
	}
	rec := a.get(t, "/api/v1/ipos?limit=2&board=sme&cursor="+url.QueryEscape(*b.Data.NextCursor))
	expectError(t, rec, 422, "validation_error")
	// Same filter, other limit: fine.
	if rec := a.get(t, "/api/v1/ipos?limit=5&cursor="+url.QueryEscape(*b.Data.NextCursor)); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestListEmpty(t *testing.T) {
	rec := newApp(t, &fakeRepo{}).get(t, "/api/v1/ipos")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"data":{"items":[],"next_cursor":null}}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// ---- detail ----

func TestDetail(t *testing.T) {
	rec := newApp(t, fixtures()).get(t, "/api/v1/ipos/"+strings.ToUpper(id(2)))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("%d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	b := decode[struct {
		Data map[string]any `json:"data"`
	}](t, rec)
	for _, k := range []string{"id", "company_name", "symbol", "isin", "board", "issue_type", "status",
		"price_min", "price_max", "issue_price", "face_value", "lot_size", "issue_size_shares",
		"fresh_issue_shares", "ofs_shares", "fresh_issue_amount", "ofs_amount", "pricing_method",
		"open_date", "close_date", "allotment_date", "listing_date", "registrar", "lead_managers",
		"rhp_url", "updated_at", "min_bid_quantity", "min_investment", "registrar_name",
		"expected_allotment_date", "expected_listing_date", "logo_url", "initials"} {
		if _, ok := b.Data[k]; !ok {
			t.Fatalf("missing %q in %s", k, rec.Body)
		}
	}
	if len(b.Data) != 33 {
		t.Fatalf("want 33 fields, got %d", len(b.Data))
	}
	// Logo nahi: logo_url null (field maujood), app initials dikhaye.
	if b.Data["logo_url"] != nil || b.Data["initials"] != "C2" {
		t.Fatalf("logo %v initials %v", b.Data["logo_url"], b.Data["initials"])
	}
	if b.Data["expected_allotment_date"] != nil || b.Data["expected_listing_date"] != nil {
		t.Fatal("expected dates must be null when unknown")
	}

	if b.Data["registrar"] != "NEWREG" || b.Data["registrar_name"] != "NEWREG" {
		t.Fatalf("registrar %v %v", b.Data["registrar"], b.Data["registrar_name"])
	}
	// min_bid_quantity nahi: lot 102 * 100.50
	if b.Data["min_investment"] != 10251.0 || b.Data["isin"] != nil || b.Data["listing_date"] != nil {
		t.Fatalf("data %v", b.Data)
	}
	if b.Data["updated_at"] != "2026-12-08T10:00:00+05:30" || b.Data["open_date"] != "2026-12-07" {
		t.Fatalf("dates %v %v", b.Data["updated_at"], b.Data["open_date"])
	}
	if !strings.Contains(rec.Body.String(), `"min_investment":10251.00`) {
		t.Fatalf("min_investment must keep the price's decimals exactly: %s", rec.Body)
	}
}

func TestDetailMinInvestmentUsesMinBidQuantity(t *testing.T) {
	rec := newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(4))
	// SME: min bid 208 shares (2 lot of 104) * 100.50
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"lot_size":104,"min_bid_quantity":208,`) ||
		!strings.Contains(rec.Body.String(), `"min_investment":20904.00`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(2))
	if !strings.Contains(rec.Body.String(), `"min_bid_quantity":null,`) {
		t.Fatalf("null min_bid_quantity must be present: %s", rec.Body)
	}
}

func TestDetailNotFound(t *testing.T) {
	expectError(t, newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(99)), 404, "not_found")
}

func TestDetailInvalidID(t *testing.T) {
	a := newApp(t, fixtures())
	for _, bad := range []string{"123", "not-a-uuid", "urn:uuid:" + id(2), "{" + id(2) + "}", strings.ReplaceAll(id(2), "-", "")} {
		for _, suffix := range []string{"", "/subscription"} {
			rec := a.get(t, "/api/v1/ipos/"+url.PathEscape(bad)+suffix)
			e := expectError(t, rec, 422, "validation_error")
			if !slices.Equal(e.Error.Details[0].Loc, []string{"path", "id"}) {
				t.Fatalf("%s: %s", bad, rec.Body)
			}
			if strings.Contains(rec.Body.String(), "not-a-uuid") {
				t.Fatalf("input echoed: %s", rec.Body)
			}
		}
	}
}

// ---- subscription ----

func TestSubscription(t *testing.T) {
	rec := newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(2)+"/subscription")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "public, max-age=30" {
		t.Fatalf("%d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	want := `{"data":{"ipo_id":"` + id(2) + `","captured_at":"2026-12-08T16:00:00+05:30","categories":[` +
		`{"category":"QIB","sub_category":null,"quantity":1000,"bid_count":3,"captured_at":"2026-12-08T15:00:00+05:30"},` +
		`{"category":"RETAIL","sub_category":"IND","quantity":5000,"bid_count":50,"captured_at":"2026-12-08T16:00:00+05:30"}]}}`
	if strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("got  %s\nwant %s", rec.Body, want)
	}
}

func TestSubscriptionEmptyIs200(t *testing.T) {
	rec := newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(3)+"/subscription")
	want := `{"data":{"ipo_id":"` + id(3) + `","captured_at":null,"categories":[]}}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSubscriptionUnknownIPOIs404(t *testing.T) {
	expectError(t, newApp(t, fixtures()).get(t, "/api/v1/ipos/"+id(99)+"/subscription"), 404, "not_found")
}

// ---- database failures ----

func TestDatabaseUnavailableIs503(t *testing.T) {
	a := newApp(t, &fakeRepo{err: apierr.DatabaseUnavailable()})
	for _, p := range []string{"/api/v1/ipos", "/api/v1/ipos/" + id(1), "/api/v1/ipos/" + id(1) + "/subscription"} {
		expectError(t, a.get(t, p), 503, "database_unavailable")
	}
}

func TestDatabaseNotConfiguredIs503(t *testing.T) {
	a := newApp(t, nil)
	for _, p := range []string{"/api/v1/ipos", "/api/v1/ipos/" + id(1), "/api/v1/ipos/" + id(1) + "/subscription"} {
		expectError(t, a.get(t, p), 503, "database_not_configured")
	}
}

func TestOtherRepositoryErrorIsGeneric500(t *testing.T) {
	a := newApp(t, &fakeRepo{err: errors.New("ipos list: SQLSTATE 42501")})
	rec := a.get(t, "/api/v1/ipos")
	expectError(t, rec, 500, "internal_error")
	if strings.Contains(rec.Body.String(), "42501") {
		t.Fatalf("internal detail leaked: %s", rec.Body)
	}
}

func TestValidationHappensBeforeDatabase(t *testing.T) {
	repo := fixtures()
	a := newApp(t, repo)
	a.get(t, "/api/v1/ipos?limit=0")
	a.get(t, "/api/v1/ipos/abc")
	a.get(t, "/api/v1/ipos?cursor=bad")
	if repo.calls != 0 {
		t.Fatalf("repository called %d times for invalid requests", repo.calls)
	}
}

// ---- OpenAPI ----

func TestOpenAPIListsIPORoutes(t *testing.T) {
	a := newApp(t, fixtures())
	rec := a.get(t, "/openapi.json")
	if rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	var doc struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/api/v1/ipos", "/api/v1/ipos/{id}", "/api/v1/ipos/{id}/subscription", "/api/v1/calendar"} {
		if _, ok := doc.Paths[p]; !ok {
			t.Fatalf("OpenAPI lacks %s", p)
		}
	}
	for _, s := range []string{`"min_investment"`, `"next_cursor"`, `"format":"date"`} {
		if !bytes.Contains(rec.Body.Bytes(), []byte(s)) {
			t.Fatalf("OpenAPI lacks %s", s)
		}
	}
}

func TestListSearch(t *testing.T) {
	a := newApp(t, fixtures())
	// q ke saath bina status: saare status (listed/archived bhi).
	b := decode[listBody](t, a.get(t, "/api/v1/ipos?q=company"))
	if len(b.Data.Items) != 9 {
		t.Fatalf("all statuses: %d", len(b.Data.Items))
	}
	// Symbol se, case-insensitive, trim.
	b = decode[listBody](t, a.get(t, "/api/v1/ipos?q=%20co7%20"))
	if got := ids(b.Data.Items); !slices.Equal(got, []string{id(7)}) {
		t.Fatalf("symbol: %v", got)
	}
	// Baaki filters ke saath.
	b = decode[listBody](t, a.get(t, "/api/v1/ipos?q=company&status=open&board=sme"))
	if got := ids(b.Data.Items); !slices.Equal(got, []string{id(4)}) {
		t.Fatalf("filters: %v", got)
	}
	// Pagination: cursor wahi q ke saath chale, doosre q ke saath nahi.
	b = decode[listBody](t, a.get(t, "/api/v1/ipos?q=company&limit=4"))
	if b.Data.NextCursor == nil {
		t.Fatal("next page")
	}
	cur := url.QueryEscape(*b.Data.NextCursor)
	if rec := a.get(t, "/api/v1/ipos?q=COMPANY&limit=4&cursor="+cur); rec.Code != 200 {
		t.Fatalf("same q other case: %d", rec.Code)
	}
	expectError(t, a.get(t, "/api/v1/ipos?q=ltd&limit=4&cursor="+cur), 422, "validation_error")
	expectError(t, a.get(t, "/api/v1/ipos?limit=4&cursor="+cur), 422, "validation_error")
	// Koi match nahi: khaali list.
	if b := decode[listBody](t, a.get(t, "/api/v1/ipos?q=zzzz")); len(b.Data.Items) != 0 {
		t.Fatal("no match")
	}
}

func TestListSearchLength(t *testing.T) {
	a := newApp(t, fixtures())
	for _, q := range []string{"x", "%20x%20", strings.Repeat("y", 51)} {
		rec := a.get(t, "/api/v1/ipos?q="+q)
		e := expectError(t, rec, 422, "validation_error")
		if len(e.Error.Details) == 0 || e.Error.Details[0].Loc[1] != "q" {
			t.Fatalf("%q: %s", q, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "yyyy") {
			t.Fatal("q echoed")
		}
	}
	// Sirf khaali/space = koi search nahi (purana default).
	if b := decode[listBody](t, a.get(t, "/api/v1/ipos?q=%20%20")); len(b.Data.Items) != 7 {
		t.Fatalf("blank q: %d", len(b.Data.Items))
	}
	if ipos.LikeEscape(`50%_a\b`) != `50\%\_a\b` {
		t.Fatal("escape")
	}
}
