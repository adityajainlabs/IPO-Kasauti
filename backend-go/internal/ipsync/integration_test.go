package ipsync

// Asli PostgreSQL, sirf TEST_DATABASE_URL set ho to (local/disposable DB, production kabhi nahi).
// Schema (saari migrations) pehle se laga hona chahiye. Har test ek transaction me chalta hai
// aur aakhir me ROLLBACK: DB me kuch nahi bachta. NSE nakli hai.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

type fakeNSE struct {
	master  []eipo.IPOMaster
	cats    map[string]string // symbol -> catwise JSON
	logins  int
	catwise []string
	// holidaymaster
	holidays []eipo.Holiday
	holErr   error
	holCalls int
}

func (f *fakeNSE) Login(context.Context) error { f.logins++; return nil }

func (f *fakeNSE) Holidays(context.Context, time.Time, time.Time) ([]eipo.Holiday, error) {
	f.holCalls++
	return f.holidays, f.holErr
}

func (f *fakeNSE) IPOMaster(context.Context) ([]eipo.IPOMaster, error) { return f.master, nil }

func (f *fakeNSE) Catwise(_ context.Context, symbol string) ([]eipo.Catwise, error) {
	f.catwise = append(f.catwise, symbol)
	raw, ok := f.cats[symbol]
	if !ok {
		return nil, &eipo.Error{Op: "catwise", Msg: "HTTP 502"}
	}
	var out []eipo.Catwise
	return out, json.Unmarshal([]byte(raw), &out)
}

func connect(t *testing.T) *pgx.Conn {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	cfg, err := ConnConfig(url, 5*time.Second) // wahi config jo cmd/sync use karta hai
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %T", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	var ok bool
	if err := conn.QueryRow(ctx, "select to_regclass('public.ipo_subscription_snapshots') is not null").Scan(&ok); err != nil || !ok {
		t.Skip("schema nahi laga (ipo_subscription_snapshots nahi)")
	}
	return conn
}

func begin(t *testing.T, conn *pgx.Conn) pgx.Tx {
	t.Helper()
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

var runAt = time.Date(2026, 12, 8, 10, 0, 0, 0, eipo.IST)

func newFake(t *testing.T) *fakeNSE {
	return &fakeNSE{master: fixture(t), cats: map[string]string{
		"ALPHAIND": `[{"category":"RETAIL","subCategory":"IND","quantity":500,"bidCount":5},
		              {"category":"QIB","subcategory":"FII","quantity":"200","bidCount":2}]`,
	}}
}

func one[T any](t *testing.T, tx pgx.Tx, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func TestIntegrationFirstRunThenNoChange(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	nse := newFake(t)

	s, err := Run(ctx, tx, nse, Options{Now: runAt})
	if err != nil {
		t.Fatal(err)
	}
	if s.Created != 3 || s.Skipped != 1 || s.SkipTest != 1 || s.CatwiseSymbols != 2 || s.CatwiseFailed != 1 || s.Snapshots != 2 || nse.logins != 1 {
		t.Fatalf("%s %+v", s.Line(), nse)
	}
	id := IPOID("nse", "ALPHAIND", day("2026-12-07"))
	if got := one[string](t, tx, "select name_key || '|' || status || '|' || issue_type || '|' || primary_source || '|' || issue_size_shares from public.ipos where id = $1::uuid", id); got != "alpha industries|open|unknown|nse|12950000" {
		t.Fatal(got)
	}
	if got := one[string](t, tx, "select match_method || '|' || (payload ? 'eipo')::text || '|' || (parsed->>'lot_size') from public.ipo_sources where ipo_id = $1::uuid", id); got != "created|true|98" {
		t.Fatal(got)
	}
	// min_bid_quantity: mainboard 1 lot, SME 2 lot, na diya to NULL
	if got := one[string](t, tx, `select string_agg(symbol || '=' || coalesce(min_bid_quantity::text, '-'), ',' order by symbol)
		from public.ipos where symbol in ('ALPHAIND', 'BETASME', 'GAMMATECH')`); got != "ALPHAIND=98,BETASME=2400,GAMMATECH=-" {
		t.Fatal(got)
	}
	if n := one[int](t, tx, "select count(distinct captured_at)::int from public.ipo_subscription_snapshots where ipo_id = $1::uuid", id); n != 1 {
		t.Fatal(n)
	}
	before := one[time.Time](t, tx, "select updated_at from public.ipos where id = $1::uuid", id)

	s, err = Run(ctx, tx, newFake(t), Options{Now: runAt.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if s.Created != 0 || s.Updated != 0 || s.Unchanged != 3 || len(s.StatusChanges) != 0 {
		t.Fatalf("dobara run: %s", s.Line())
	}
	if after := one[time.Time](t, tx, "select updated_at from public.ipos where id = $1::uuid", id); !after.Equal(before) {
		t.Fatal("bina badlaav ke updated_at badla")
	}
	if n := one[int](t, tx, "select count(distinct captured_at)::int from public.ipo_subscription_snapshots where ipo_id = $1::uuid", id); n != 2 {
		t.Fatal("doosre run ka snapshot nahi")
	}
}

func TestIntegrationNilKeepsOldValueAndProtectedColumnsStay(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := Run(ctx, tx, newFake(t), Options{Now: runAt, SkipSubscription: true}); err != nil {
		t.Fatal(err)
	}
	id := IPOID("nse", "GAMMATECH", day("2026-12-04"))
	// insaan / doosre source ke likhe columns
	if _, err := tx.Exec(ctx, `update public.ipos set listing_date = '2026-12-11', rhp_url = 'https://x.example/rhp',
		needs_review = true, review_history = '[{"event":"flagged"}]'::jsonb where id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update public.ipo_sources set match_method = 'manual', review_note = 'dekha'
		where ipo_id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}

	nse := newFake(t)
	for i := range nse.master {
		if nse.master[i].Symbol == "GAMMATECH" {
			nse.master[i].LotSize = eipo.Number{}        // NSE ne nahi diya
			nse.master[i].MaxPrice = eipo.NewNumber(650) // badla
		}
		if nse.master[i].Symbol == "BETASME" {
			nse.master[i].MinBidQuantity = eipo.Number{} // nahi diya: purana 2400 rahe
		}
	}
	s, err := Run(ctx, tx, nse, Options{Now: runAt.Add(time.Hour), SkipSubscription: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.Updated != 1 || len(s.Changes) != 1 || len(s.Changes[0].Columns) != 1 || s.Changes[0].Columns[0] != "price_max" {
		t.Fatalf("%s %+v", s.Line(), s.Changes)
	}
	got := one[string](t, tx, `select lot_size || '|' || price_max || '|' || listing_date || '|' || rhp_url || '|' ||
		needs_review || '|' || jsonb_array_length(review_history) || '|' || (field_sources->>'price_max')
		from public.ipos where id = $1::uuid`, id)
	if got != "23|650|2026-12-11|https://x.example/rhp|true|1|nse" {
		t.Fatal(got)
	}
	if got := one[string](t, tx, "select coalesce(min_bid_quantity, 0)::text from public.ipos where symbol = 'BETASME'"); got != "2400" {
		t.Fatal("min_bid_quantity coalesce: " + got)
	}
	if got := one[string](t, tx, "select match_method || '|' || review_note from public.ipo_sources where ipo_id = $1::uuid", id); got != "manual|dekha" {
		t.Fatal(got)
	}
}

func TestIntegrationStatusRefresh(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := Run(ctx, tx, newFake(t), Options{Now: runAt, SkipSubscription: true}); err != nil {
		t.Fatal(err)
	}
	id := IPOID("nse", "GAMMATECH", day("2026-12-04"))
	if _, err := tx.Exec(ctx, "update public.ipos set listing_date = '2026-12-11' where id = $1::uuid", id); err != nil {
		t.Fatal(err)
	}
	// GAMMATECH ab ipomaster me nahi: phir bhi status badalna chahiye
	nse := newFake(t)
	nse.master = nse.master[:2]
	for _, c := range []struct{ at, want string }{{"2026-12-09", "closed"}, {"2026-12-11", "listed"}} {
		s, err := Run(ctx, tx, nse, Options{Now: day(c.at).Add(10 * time.Hour), SkipSubscription: true})
		if err != nil {
			t.Fatal(err)
		}
		if st := one[string](t, tx, "select status from public.ipos where id = $1::uuid", id); st != c.want {
			t.Fatalf("%s: %s (%v)", c.at, st, s.StatusChanges)
		}
	}
	// listed hamesha listed: listing date hat jaaye tab bhi.
	if _, err := tx.Exec(ctx, "update public.ipos set listing_date = null where id = $1::uuid", id); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, tx, nse, Options{Now: day("2027-01-08").Add(10 * time.Hour), SkipSubscription: true}); err != nil {
		t.Fatal(err)
	}
	if st := one[string](t, tx, "select status from public.ipos where id = $1::uuid", id); st != "listed" {
		t.Fatalf("listed must stay listed: %s", st)
	}
	// Kabhi listed nahi hua aur koi listing date (asli ya anumaanit) nahi: 31 din baad archived.
	if _, err := tx.Exec(ctx, "update public.ipos set status = 'closed', est_allotment_date = null, est_listing_date = null where id = $1::uuid", id); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ at, want string }{{"2027-01-07", "closed"}, {"2027-01-08", "archived"}} {
		if _, err := Run(ctx, tx, nse, Options{Now: day(c.at).Add(10 * time.Hour), SkipSubscription: true}); err != nil {
			t.Fatal(err)
		}
		if st := one[string](t, tx, "select status from public.ipos where id = $1::uuid", id); st != c.want {
			t.Fatalf("%s: %s, want %s", c.at, st, c.want)
		}
	}
}

func TestIntegrationUnmappedRegistrars(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	s, err := Run(ctx, tx, newFake(t), Options{Now: runAt, SkipSubscription: true})
	if err != nil {
		t.Fatal(err)
	}
	// Fixture ke dono naam mapping me nahi; KARVY wala hota to list me na aata.
	if !slices.Contains(s.UnmappedRegistrars, "EXAMPLE REGISTRAR PVT LTD") || !slices.Contains(s.UnmappedRegistrars, "OTHER REGISTRAR LIMITED") {
		t.Fatalf("unmapped %v", s.UnmappedRegistrars)
	}
	if _, err := tx.Exec(ctx, "insert into public.registrars (code, full_name) values ('OTHER REGISTRAR LIMITED', 'Other Registrar')"); err != nil {
		t.Fatal(err)
	}
	s, err = Run(ctx, tx, newFake(t), Options{Now: runAt.Add(time.Hour), SkipSubscription: true})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(s.UnmappedRegistrars, "OTHER REGISTRAR LIMITED") || !strings.Contains(strings.Join(s.Report(), " "), "registrar mapping nahi") {
		t.Fatalf("after mapping %v", s.UnmappedRegistrars)
	}
}

// Anumaanit listing date beetne par listed (sync ke status refresh me).
func TestIntegrationEstimatedListingMakesListed(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := tx.Exec(ctx, "delete from public.nse_holidays"); err != nil {
		t.Skip("nse_holidays nahi (migration 20261210000100)")
	}
	nse := newFake(t)
	nse.holidays = []eipo.Holiday{{Date: "25-12-2026", Desc: "X", Segments: []eipo.Text{"IPO"}}}
	if _, err := Run(ctx, tx, nse, Options{Now: runAt, SkipSubscription: true}); err != nil {
		t.Fatal(err)
	}
	id := IPOID("nse", "GAMMATECH", day("2026-12-04"))
	var est time.Time
	if err := tx.QueryRow(ctx, "select est_listing_date from public.ipos where id = $1::uuid", id).Scan(&est); err != nil {
		t.Fatal(err)
	}
	before := day(est.Format("2006-01-02")).AddDate(0, 0, -1)
	for _, c := range []struct {
		at   time.Time
		want string
	}{{before, "closed"}, {day(est.Format("2006-01-02")), "listed"}} {
		s, err := Run(ctx, tx, newFake(t), Options{Now: c.at.Add(10 * time.Hour), SkipSubscription: true})
		if err != nil {
			t.Fatal(err)
		}
		if st := one[string](t, tx, "select status from public.ipos where id = $1::uuid", id); st != c.want {
			t.Fatalf("%s: %s, want %s (%v)", DateString(c.at), st, c.want, s.StatusChanges)
		}
	}
}

func TestIntegrationDryRunWritesNoSnapshots(t *testing.T) {

	ctx := context.Background()
	tx := begin(t, connect(t))
	s, err := Run(ctx, tx, newFake(t), Options{Now: runAt, DryRun: true})
	if err != nil || s.Snapshots != 2 || s.Created != 3 {
		t.Fatalf("%v %s", err, s.Line())
	}
	if n := one[int](t, tx, "select count(*)::int from public.ipo_subscription_snapshots where captured_at = $1", runAt); n != 0 {
		t.Fatal("dry-run ne snapshot likha")
	}
}

func TestIntegrationLockedMeansNoNSE(t *testing.T) {
	ctx := context.Background()
	other := begin(t, connect(t))
	if _, err := other.Exec(ctx, "select pg_advisory_xact_lock($1::bigint)", LockKey); err != nil {
		t.Fatal(err)
	}
	tx := begin(t, connect(t))
	nse := newFake(t)
	if _, err := Run(ctx, tx, nse, Options{Now: runAt}); !errors.Is(err, ErrLocked) || nse.logins != 0 {
		t.Fatalf("err=%v logins=%d", err, nse.logins)
	}
}

// estimatesOK: har haal ke IPO ki est_* tareekhein Holidays.Estimates jaisi.
func estimatesOK(t *testing.T, tx pgx.Tx, h Holidays) int {
	t.Helper()
	rows, err := tx.Query(context.Background(), `select symbol, close_date, est_allotment_date, est_listing_date
		from public.ipos where close_date >= date '2026-12-08' - 20`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var sym string
		var c time.Time
		var a, l *time.Time
		if err := rows.Scan(&sym, &c, &a, &l); err != nil {
			t.Fatal(err)
		}
		wa, wl := h.Estimates(day(c.Format("2006-01-02")))
		if a == nil || l == nil || a.Format("2006-01-02") != DateString(wa) || l.Format("2006-01-02") != DateString(wl) {
			t.Fatalf("%s close %s: est %v %v, want %s %s", sym, c.Format("2006-01-02"), a, l, DateString(wa), DateString(wl))
		}
		n++
	}
	return n
}

func TestIntegrationHolidaysAndEstimates(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := tx.Exec(ctx, "delete from public.nse_holidays"); err != nil {
		t.Skip("nse_holidays nahi (migration 20261210000100)")
	}
	nse := newFake(t)
	nse.holidays = []eipo.Holiday{
		{Date: "14-12-2026", Desc: "A", Segments: []eipo.Text{"IPO", "DEBT"}},
		{Date: "15-12-2026", Desc: "B", Segments: []eipo.Text{"DEBT"}},
		{Date: "31-02-2026", Desc: "bad", Segments: []eipo.Text{"IPO"}},
	}
	s, err := Run(ctx, tx, nse, Options{Now: runAt, SkipSubscription: true})
	if err != nil {
		t.Fatal(err)
	}
	if nse.holCalls != 1 || s.HolidaysFetched != 2 || s.HolidaysBad != 1 || s.EstimatesChanged == 0 {
		t.Fatalf("%+v calls %d", s, nse.holCalls)
	}
	h := HolidaysFrom(nse.holidays)
	if n := estimatesOK(t, tx, h); n == 0 {
		t.Fatal("koi IPO check nahi hua")
	}

	// Usi din dobara: NSE holidays nahi, kuch nahi badla.
	nse2 := newFake(t)
	s, err = Run(ctx, tx, nse2, Options{Now: runAt.Add(3 * time.Hour), SkipSubscription: true})
	if err != nil || nse2.holCalls != 0 || s.EstimatesChanged != 0 {
		t.Fatalf("same day: %v calls %d %+v", err, nse2.holCalls, s)
	}

	// Agle din NSE fail: sync chalta hai, purani chhuttiyan, anumaan wahi.
	nse3 := newFake(t)
	nse3.holErr = &eipo.Error{Op: "holidaymaster", Msg: "HTTP 500"}
	s, err = Run(ctx, tx, nse3, Options{Now: runAt.Add(24 * time.Hour), SkipSubscription: true})
	if err != nil || nse3.holCalls != 1 || !s.HolidaysFailed || s.EstimatesSkipped {
		t.Fatalf("fail: %v %+v", err, s)
	}
	estimatesOK(t, tx, h)

	// Naya jawab: 14 ki chhutti hati -> anumaan badle, range me purani row delete.
	nse4 := newFake(t)
	nse4.holidays = []eipo.Holiday{{Date: "25-12-2026", Desc: "X", Segments: []eipo.Text{"IPO"}}}
	s, err = Run(ctx, tx, nse4, Options{Now: runAt.Add(48 * time.Hour), SkipSubscription: true})
	if err != nil || s.HolidaysFetched != 1 {
		t.Fatalf("refetch: %v %+v", err, s)
	}
	if n := one[int](t, tx, "select count(*)::int from public.nse_holidays"); n != 1 {
		t.Fatalf("old holidays not replaced: %d", n)
	}
	estimatesOK(t, tx, HolidaysFrom(nse4.holidays))
}

func TestIntegrationNoHolidaysNoEstimates(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := tx.Exec(ctx, "delete from public.nse_holidays"); err != nil {
		t.Skip("nse_holidays nahi (migration 20261210000100)")
	}
	nse := newFake(t)
	nse.holErr = &eipo.Error{Op: "holidaymaster", Msg: "HTTP 503"}
	s, err := Run(ctx, tx, nse, Options{Now: runAt, SkipSubscription: true})
	if err != nil || !s.HolidaysFailed || !s.EstimatesSkipped {
		t.Fatalf("%v %+v", err, s)
	}
	if n := one[int](t, tx, "select count(*)::int from public.ipos where est_listing_date is not null"); n != 0 {
		t.Fatalf("bina chhuttiyon ke anumaan bhare: %d", n)
	}
}

// SQL (statusExpr) aur Go (StatusNow) har case me ek jaise.
func TestIntegrationStatusSQLMatchesGo(t *testing.T) {
	ctx := context.Background()
	conn := connect(t)
	type c struct {
		current                          string
		open, close, listing, est, today *time.Time
	}
	d := func(s string) *time.Time { v := day(s); return &v }
	cases := []c{}
	for _, cur := range []string{"upcoming", "open", "closed", "listed", "archived"} {
		for _, today := range []string{"2026-11-30", "2026-12-01", "2026-12-03", "2026-12-04", "2026-12-08", "2027-01-02", "2027-01-03"} {
			for _, l := range []*time.Time{nil, d("2026-12-08"), d("2026-12-10")} {
				for _, e := range []*time.Time{nil, d("2026-12-08")} {
					cases = append(cases, c{cur, d("2026-12-01"), d("2026-12-03"), l, e, d(today)})
				}
			}
		}
		cases = append(cases, c{cur, d("2026-12-01"), nil, nil, nil, d("2027-06-01")})
	}
	sqlText := `select ` + statusExpr + ` from (select $2::text as status, $3::date as open_date, $4::date as close_date,
		$5::date as listing_date, $6::date as est_listing_date) t`
	str := func(p *time.Time) any {
		if p == nil {
			return nil
		}
		return DateString(*p)
	}
	for _, k := range cases {
		var got string
		if err := conn.QueryRow(ctx, sqlText, DateString(*k.today), k.current, str(k.open), str(k.close), str(k.listing), str(k.est)).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := StatusNow(k.current, k.open, k.close, k.listing, k.est, *k.today); got != want {
			t.Fatalf("%s today %s listing %v est %v: SQL %s, Go %s", k.current, DateString(*k.today), str(k.listing), str(k.est), got, want)
		}
	}
}

// Khaali (ya sirf kharab) jawab: purani chhuttiyan rehti hain, aaj "liya" nahi mana jaata.
func TestIntegrationEmptyHolidayAnswerKeepsRows(t *testing.T) {
	ctx := context.Background()
	tx := begin(t, connect(t))
	if _, err := tx.Exec(ctx, "delete from public.nse_holidays"); err != nil {
		t.Skip("nse_holidays nahi (migration 20261210000100)")
	}
	nse := newFake(t)
	nse.holidays = []eipo.Holiday{{Date: "25-12-2026", Desc: "X", Segments: []eipo.Text{"IPO"}}}
	if _, err := Run(ctx, tx, nse, Options{Now: runAt, SkipSubscription: true}); err != nil {
		t.Fatal(err)
	}
	for i, answer := range [][]eipo.Holiday{nil, {{Date: "bad", Segments: []eipo.Text{"IPO"}}}} {
		empty := newFake(t)
		empty.holidays = answer
		now := runAt.Add(time.Duration(24*(i+1)) * time.Hour)
		s, err := Run(ctx, tx, empty, Options{Now: now, SkipSubscription: true})
		if err != nil || empty.holCalls != 1 || s.HolidaysFetched != 0 {
			t.Fatalf("%d: %v %+v", i, err, s)
		}
		if n := one[int](t, tx, "select count(*)::int from public.nse_holidays"); n != 1 {
			t.Fatalf("%d: holidays wiped: %d", i, n)
		}
		// Usi din agla sync dobara poochhe.
		again := newFake(t)
		if _, err := Run(ctx, tx, again, Options{Now: now.Add(time.Hour), SkipSubscription: true}); err != nil || again.holCalls != 1 {
			t.Fatalf("%d: retry same day: %v calls %d", i, err, again.holCalls)
		}
	}
}
