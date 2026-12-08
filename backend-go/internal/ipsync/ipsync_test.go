package ipsync

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, eipo.IST)
	if err != nil {
		panic(err)
	}
	return t
}

func ptr[T any](v T) *T { return &v }

// Expected values Python se: uuid.uuid5(NAMESPACE, "nse|ACME|2026-12-01") waghera.
func TestIPOIDMatchesPython(t *testing.T) {
	cases := map[[2]string]string{
		{"ACME", "2026-12-01"}:       "76648455-a464-5e0e-9b53-ae5e2d85fbd0",
		{"GUJVICTORY", "2026-12-07"}: "208f797d-554b-55ea-aea5-bfbf1a9968aa",
		{"A&B", "2026-12-09"}:        "768ea96b-8c73-57af-8637-a2569b114b32",
	}
	for in, want := range cases {
		if got := IPOID("nse", in[0], day(in[1])); got != want {
			t.Fatalf("%v: %s, want %s", in, got, want)
		}
	}
	// UTC me aadhi raat ke baad wala samay bhi IST ki tareekh deta hai
	if IPOID("nse", "ACME", time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC)) != cases[[2]string{"ACME", "2026-12-01"}] {
		t.Fatal("IST tareekh nahi li")
	}
}

// test_resolver.py ke saare examples.
func TestNameKeyMatchesPython(t *testing.T) {
	cases := map[string]string{
		"Matangi Rubber Limited":                "matangi rubber",
		"MATANGI RUBBER LTD.":                   "matangi rubber",
		"Foodlink F&B Holdings (India) Limited": "foodlink f and b holdings india",
		"Equirus Capital Limited (formerly known as Equirus Capital Private Limited)": "equirus capital",
		"Acme Tech Private Limited": "acme tech",
		"Limited":                   "limited",
		"":                          "",
		"İstanbul Foods Ltd":        "i stanbul foods", // Python ka 'İ'.lower() jaisa
	}
	for in, want := range cases {
		if got := NameKey(in); got != want {
			t.Fatalf("NameKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// test_parse.py ke compute_status cases (open 2026-12-01, close 2026-12-03).
func TestStatusMatchesPython(t *testing.T) {
	open, close := day("2026-12-01"), day("2026-12-03")
	cases := []struct {
		today   string
		listing *time.Time
		want    string
	}{
		{"2026-11-30", nil, "upcoming"},
		{"2026-12-01", nil, "open"},
		{"2026-12-03", nil, "open"},
		{"2026-12-04", nil, "closed"},
		{"2026-12-07", ptr(day("2026-12-08")), "closed"},
		{"2026-12-08", ptr(day("2026-12-08")), "listed"},
		{"2027-01-01", ptr(day("2026-12-08")), "listed"},
		{"2027-01-02", nil, "closed"},
		{"2027-01-03", nil, "archived"},
	}
	for _, c := range cases {
		if got := Status(&open, &close, c.listing, day(c.today)); got != c.want {
			t.Fatalf("today %s listing %v: %s, want %s", c.today, c.listing, got, c.want)
		}
	}
	if Status(nil, nil, nil, day("2026-12-02")) != "upcoming" {
		t.Fatal("bina tareekh upcoming")
	}
	if Status(&open, nil, nil, day("2027-06-01")) != "open" {
		t.Fatal("close date na ho to open")
	}
}

func TestTodayIST(t *testing.T) {
	// 2026-12-07 20:00 UTC = 2026-12-08 01:30 IST
	if got := DateString(TodayIST(time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC))); got != "2026-12-08" {
		t.Fatal(got)
	}
}

func fixture(t *testing.T) []eipo.IPOMaster {
	t.Helper()
	b, err := os.ReadFile("testdata/ipomaster_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []eipo.IPOMaster `json:"data"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	return body.Data
}

func TestPrepareFixture(t *testing.T) {
	master := fixture(t)
	master = append(master, master[0]) // duplicate
	rows, skipped, skipTest, dups := Prepare(master, day("2026-12-08"))
	if len(rows) != 3 || skipped != 1 || skipTest != 1 || dups != 1 {
		t.Fatalf("rows=%d skipped=%d skipTest=%d dups=%d", len(rows), skipped, skipTest, dups)
	}
	for _, r := range rows {
		if IsTestSymbol(r.Fields.Symbol) {
			t.Fatal("test IPO bacha")
		}
	}
	got := map[string]string{}
	open := map[string]bool{}
	for _, r := range rows {
		got[r.Fields.Symbol] = r.Status
		open[r.Fields.Symbol] = r.OpenForBidding(day("2026-12-08"))
	}
	if got["ALPHAIND"] != "open" || got["BETASME"] != "upcoming" || got["GAMMATECH"] != "open" {
		t.Fatalf("status %v", got)
	}
	if !open["ALPHAIND"] || open["BETASME"] || !open["GAMMATECH"] {
		t.Fatalf("open %v", open)
	}
	if !strings.Contains(string(rows[0].Raw), `"cutOffPrice": 152.0`) {
		t.Fatal("raw row nahi bachi")
	}
}

func TestParsedAndFieldSourcesSkipNil(t *testing.T) {
	r := Row{Fields: eipo.IPOFields{
		Symbol: "X", CompanyName: "X Ltd", Board: "sme", OpenDate: day("2026-12-09"),
		PriceMax: ptr(106.0), IssueSizeShares: ptr(int64(5196000)),
	}}
	p := r.Parsed()
	want := map[string]any{"symbol": "X", "company_name": "X Ltd", "board": "sme", "open_date": "2026-12-09",
		"price_max": 106.0, "issue_size_shares": int64(5196000)}
	if len(p) != len(want) {
		t.Fatalf("parsed = %v", p)
	}
	for k, v := range want {
		if p[k] != v {
			t.Fatalf("%s = %v, want %v", k, p[k], v)
		}
	}
	fs := r.InsertFieldSources()
	if fs["status"] != "derived" || fs["price_max"] != "nse" || fs["price_min"] != "" || fs["lot_size"] != "" {
		t.Fatalf("field_sources = %v", fs)
	}
	// nil values SQL me NULL jaate hain (coalesce purani value rakhta hai)
	vals := r.values()
	if len(vals) != len(dataColumns) || !isNil(vals[2]) || !isNil(vals[4]) || isNil(vals[5]) || !isNil(vals[11]) || !isNil(vals[12]) {
		t.Fatalf("values = %v", vals)
	}
}

func TestSnapshots(t *testing.T) {
	var cats []eipo.Catwise
	_ = json.Unmarshal([]byte(`[
		{"category":"qib","subCategory":"fii","quantity":"200","bidCount":2},
		{"category":"RETAIL","subcategory":"ind","quantity":500,"bidCount":"5"},
		{"category":"NIB","quantity":null},
		{"category":" ","quantity":9}]`), &cats)
	got := Snapshots(cats)
	want := []Snapshot{{"QIB", "FII", 200, 2}, {"RETAIL", "IND", 500, 5}, {"NIB", "", 0, 0}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestChangedColumns(t *testing.T) {
	before := []byte(`{"lot_size": 40, "price_max": 368, "symbol": "X", "updated_at": "a"}`)
	after := []byte(`{"lot_size": 45, "price_max": 368, "symbol": "X", "updated_at": "b"}`)
	if got := changedColumns(before, after); len(got) != 1 || got[0] != "lot_size" {
		t.Fatalf("%v", got)
	}
}

func TestSQLNeverTouchesProtectedColumns(t *testing.T) {
	for _, sql := range []string{upsertIPOSQL, upsertSourceSQL, refreshStatusSQL} {
		for _, col := range []string{"listing_date =", "issue_price", "allotment_date", "lead_managers", "rhp_url",
			"needs_review", "review_history", "match_method =", "review_note", "detail_payload"} {
			if strings.Contains(sql, col) {
				t.Fatalf("SQL %q chhoota hai:\n%s", col, sql)
			}
		}
	}
	if !strings.Contains(upsertIPOSQL, "is distinct from") || !strings.Contains(upsertIPOSQL, "coalesce(excluded.lot_size, ipos.lot_size)") ||
		!strings.Contains(upsertIPOSQL, "coalesce(excluded.min_bid_quantity, ipos.min_bid_quantity)") {
		t.Fatal("upsert me coalesce / is distinct from nahi")
	}
}

// Placeholders dataColumns ki ginti se: $1 id, $2..$14 data, $15 name_key, $16 status, $17 field_sources.
func TestUpsertPlaceholdersMatchArgs(t *testing.T) {
	if len(dataColumns) != 13 {
		t.Fatalf("dataColumns badle (%d): neeche ke numbers bhi jaancho", len(dataColumns))
	}
	if !strings.Contains(upsertIPOSQL, "$14::integer, $15, $16, $17::jsonb, 'unknown'") {
		t.Fatalf("placeholders:\n%s", upsertIPOSQL)
	}
	if strings.Contains(upsertIPOSQL, "$18") {
		t.Fatal("extra placeholder")
	}
	rows, _, _, _ := Prepare(fixture(t), day("2026-12-08"))
	if got := 1 + len(rows[0].values()) + 3; got != 17 {
		t.Fatalf("upsertIPO %d args bhejta hai", got)
	}
}

func TestMinBidQuantityFromFixture(t *testing.T) {
	rows, _, _, _ := Prepare(fixture(t), day("2026-12-08"))
	got := map[string]*int64{}
	for _, r := range rows {
		got[r.Fields.Symbol] = r.Fields.MinBidQuantity
	}
	if got["ALPHAIND"] == nil || *got["ALPHAIND"] != 98 || got["BETASME"] == nil || *got["BETASME"] != 2400 || got["GAMMATECH"] != nil {
		t.Fatalf("min_bid %v %v %v", got["ALPHAIND"], got["BETASME"], got["GAMMATECH"])
	}
	for _, r := range rows {
		if r.Fields.Symbol == "BETASME" && r.Parsed()["min_bid_quantity"] != int64(2400) {
			t.Fatalf("parsed %v", r.Parsed())
		}
	}
}

func TestSummaryLine(t *testing.T) {
	s := Summary{MasterRows: 15, Created: 2, Updated: 1, Unchanged: 9, Skipped: 3, SkipTest: 2, CatwiseSymbols: 4, CatwiseFailed: 1,
		Snapshots: 20, StatusChanges: []string{"X:closed"}}
	if s.Line() != "sync: naye 2, badle 1, bina badlaav 9, skip 3, skip_test 2 (ipomaster 15, duplicate 0), status badla 1, catwise 3/4, snapshots 20, holidays purane, anumaan badle 0" {
		t.Fatal(s.Line())
	}
	s.HolidaysFetched, s.EstimatesChanged = 12, 3
	if !strings.HasSuffix(s.Line(), ", holidays 12, anumaan badle 3") {
		t.Fatal(s.Line())
	}
	s.HolidaysFailed, s.EstimatesSkipped = true, true
	if !strings.HasSuffix(s.Line(), ", holidays FAIL (purane), anumaan nahi (chhuttiyan nahi)") {
		t.Fatal(s.Line())
	}
}

func TestRowDetail(t *testing.T) {
	rows, _, _, _ := Prepare(fixture(t), day("2026-12-08"))
	if got := rows[0].Detail(); got != "mainboard open close 2026-12-09 price 142-152 lot 98 min_bid 98 shares 12950000" {
		t.Fatal(got)
	}
	r := Row{Fields: eipo.IPOFields{Board: "sme", OpenDate: day("2026-12-09")}, Status: "upcoming"}
	if got := r.Detail(); got != "sme upcoming close - price --- lot - min_bid - shares -" {
		t.Fatal(got)
	}
	s := Summary{Changes: []Change{{Symbol: "X", OpenDate: "2026-12-09", Kind: "naya", Detail: "d"}}}
	if got := s.Report(); len(got) != 1 || got[0] != "  naya   X              2026-12-09  d" {
		t.Fatalf("%q", got)
	}
}

func TestIsTestSymbol(t *testing.T) {
	for s, want := range map[string]bool{"TESTSMEAPI": true, "TESTSMEAPO": true, " testx": true, "TEST": true,
		"GUJVICTORY": false, "ATEST": false, "TES": false, "": false} {
		if IsTestSymbol(s) != want {
			t.Fatalf("%q", s)
		}
	}
}

func TestStatusNowEstimatedListingAndStickyListed(t *testing.T) {
	open, close := day("2026-12-01"), day("2026-12-03")
	est := day("2026-12-08")
	for _, c := range []struct {
		current, today string
		listing, est   *time.Time
		want           string
	}{
		{"closed", "2026-12-07", nil, &est, "closed"},
		{"closed", "2026-12-08", nil, &est, "listed"},                    // anumaanit listing beeti
		{"closed", "2026-12-08", ptr(day("2026-12-10")), &est, "closed"}, // asli tareekh jeetti hai
		{"closed", "2026-12-10", ptr(day("2026-12-10")), &est, "listed"},
		{"listed", "2026-12-04", nil, nil, "listed"}, // listed hamesha listed
		{"listed", "2027-06-01", nil, nil, "listed"},
		{"closed", "2027-01-02", nil, nil, "closed"},
		{"closed", "2027-01-03", nil, nil, "archived"}, // 30 din baad bhi koi listing date nahi
		{"archived", "2027-01-03", nil, &est, "listed"},
		{"open", "2026-12-02", nil, &est, "open"},
	} {
		if got := StatusNow(c.current, &open, &close, c.listing, c.est, day(c.today)); got != c.want {
			t.Fatalf("%+v: %s", c, got)
		}
	}
}
