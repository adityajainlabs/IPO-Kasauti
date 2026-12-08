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
}

func (f *fakeNSE) Login(context.Context) error { f.logins++; return nil }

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
	// SQL ka niyam Go ke Status jaisa: 31 din baad bina listing archived
	if _, err := tx.Exec(ctx, "update public.ipos set listing_date = null where id = $1::uuid", id); err != nil {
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
