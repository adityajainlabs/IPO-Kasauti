package ipos

// Asli PostgreSQL, sirf TEST_DATABASE_URL set ho to (local/disposable DB, production kabhi nahi).
// Saari migrations pehle se lagi hon aur URL ka role rows daal sake aur SET ROLE ipo_api kar sake
// (local superuser). Har test ek transaction me: seed, phir SET LOCAL ROLE ipo_api (taaki views ke
// asli grants jaanche jaayein), phir repository, aakhir me ROLLBACK. DB me kuch nahi bachta.
// DB me pehle se rows hon to bhi chalega: sirf seed ki hui ids ka kram dekha jaata hai.

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Seed ids: "ffff..." prefix taaki asli data se na takraayein.
var seedIDs = []string{
	"ffffffff-0000-4000-8000-000000000001", // open, mainboard, 1 Dec
	"ffffffff-0000-4000-8000-000000000002", // open, sme, 3 Dec
	"ffffffff-0000-4000-8000-000000000003", // upcoming, mainboard, 20 Dec
	"ffffffff-0000-4000-8000-000000000004", // closed, mainboard, 1 Nov
	"ffffffff-0000-4000-8000-000000000005", // closed, sme, 15 Nov
	"ffffffff-0000-4000-8000-000000000006", // open, needs_review: hidden
}

func integrationTx(t *testing.T) pgx.Tx {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL could not be parsed")
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec // app jaisa
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %T", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	var ok bool
	if err := conn.QueryRow(ctx, "select to_regclass('public.ipo_subscription_latest') is not null").Scan(&ok); err != nil || !ok {
		t.Skip("schema nahi laga (ipo_subscription_latest nahi)")
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	seed := []struct {
		id, status, board, open string
		review                  bool
	}{
		{seedIDs[0], "open", "mainboard", "2026-12-01", false},
		{seedIDs[1], "open", "sme", "2026-12-03", false},
		{seedIDs[2], "upcoming", "mainboard", "2026-12-20", false},
		{seedIDs[3], "closed", "mainboard", "2026-11-01", false},
		{seedIDs[4], "closed", "sme", "2026-11-15", false},
		{seedIDs[5], "open", "mainboard", "2026-12-02", true},
	}
	for i, s := range seed {
		_, err := tx.Exec(ctx, `insert into public.ipos (id, company_name, name_key, symbol, board, status,
			primary_source, price_min, price_max, lot_size, min_bid_quantity, open_date, close_date, needs_review)
			values ($1::uuid, $2, $2, $3, $4, $5, 'nse', 95, 100.50, 148,
			        case when $4 = 'sme' then 296 end, $6::date, $6::date + 2, $7)`,
			s.id, "Seed Co "+string(rune('A'+i)), "SEED"+string(rune('A'+i)), s.board, s.status, s.open, s.review)
		if err != nil {
			t.Fatalf("seed ipos: %v", err)
		}
	}
	// IPO 1: do snapshots; latest view me sirf naya dikhe.
	_, err = tx.Exec(ctx, `insert into public.ipo_subscription_snapshots
		(ipo_id, captured_at, category, sub_category, quantity, bid_count) values
		($1::uuid, '2026-12-08 10:00+05:30', 'RETAIL', 'IND', 100, 1),
		($1::uuid, '2026-12-08 12:00+05:30', 'RETAIL', 'IND', 900, 9),
		($1::uuid, '2026-12-08 12:00+05:30', 'QIB', '', 50, 2),
		($2::uuid, '2026-12-08 12:00+05:30', 'QIB', '', 70, 3)`, seedIDs[0], seedIDs[5])
	if err != nil {
		t.Fatalf("seed snapshots: %v", err)
	}
	// registrar: ek mapped (chhote akshar + space bhi chale), ek bina mapping.
	if _, err := tx.Exec(ctx, `update public.ipos set registrar = case id when $1::uuid then ' karvy ' else 'NEWREG' end
		where id in ($1::uuid, $2::uuid)`, seedIDs[0], seedIDs[1]); err != nil {
		t.Fatalf("seed registrar: %v", err)
	}
	// Anumaan: seed 0 sirf est; seed 1 me asli allotment_date est se jeetti hai.
	if _, err := tx.Exec(ctx, `update public.ipos set est_allotment_date = date '2026-12-04', est_listing_date = date '2026-12-08'
		where id in ($1::uuid, $2::uuid)`, seedIDs[0], seedIDs[1]); err != nil {
		t.Fatalf("seed est: %v", err)
	}
	if _, err := tx.Exec(ctx, `update public.ipos set allotment_date = date '2026-12-05' where id = $1::uuid`, seedIDs[1]); err != nil {
		t.Fatalf("seed allotment: %v", err)
	}
	if _, err := tx.Exec(ctx, "set local role ipo_api"); err != nil {
		t.Skipf("SET ROLE ipo_api nahi hua (role nahi ya haq nahi): %T", err)
	}
	return tx
}

func onlySeeded(items []IPOSummary) []string {
	out := []string{}
	for _, it := range items {
		if slices.Contains(seedIDs, it.ID) {
			out = append(out, it.ID)
		}
	}
	return out
}

func TestIntegrationListOrderFiltersAndHidden(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()

	items, err := repo.List(ctx, ListParams{Statuses: DefaultStatuses, Fetch: 1000})
	if err != nil {
		t.Fatal(err)
	}
	// open ASC (1, 2), upcoming (3), closed DESC (5 then 4). 6 hidden (needs_review).
	want := []string{seedIDs[0], seedIDs[1], seedIDs[2], seedIDs[4], seedIDs[3]}
	if got := onlySeeded(items); !slices.Equal(got, want) {
		t.Fatalf("order\n got %v\nwant %v", got, want)
	}
	for _, it := range items {
		if it.ID == seedIDs[0] {
			if it.PriceMax == nil || string(*it.PriceMax) != "100.50" || *it.LotSize != 148 ||
				it.OpenDate.String() != "2026-12-01" || it.CloseDate.String() != "2026-12-03" || it.MinBidQuantity != nil {
				t.Fatalf("row %+v", it)
			}
		}
	}

	items, err = repo.List(ctx, ListParams{Statuses: []string{"closed"}, Board: "sme", Fetch: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if got := onlySeeded(items); !slices.Equal(got, []string{seedIDs[4]}) {
		t.Fatalf("filter got %v", got)
	}
}

func TestIntegrationKeysetPagination(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()
	filter := FilterHash(DefaultStatuses, "", "")

	var all []IPOSummary
	var after *Cursor
	for page := 0; page < 1000; page++ {
		items, err := repo.List(ctx, ListParams{Statuses: DefaultStatuses, After: after, Fetch: 2})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, items...)
		if len(items) < 2 {
			break
		}
		c := CursorAfter(items[len(items)-1], filter)
		after = &c
	}
	want := []string{seedIDs[0], seedIDs[1], seedIDs[2], seedIDs[4], seedIDs[3]}
	if got := onlySeeded(all); !slices.Equal(got, want) {
		t.Fatalf("paged\n got %v\nwant %v", got, want)
	}
	seen := map[string]bool{}
	for _, it := range all {
		if seen[it.ID] {
			t.Fatalf("duplicate %s across pages", it.ID)
		}
		seen[it.ID] = true
	}
}

func TestIntegrationDetail(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()

	d, err := repo.Get(ctx, seedIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if sme, err := repo.Get(ctx, seedIDs[1]); err != nil || sme.MinBidQuantity == nil || *sme.MinBidQuantity != 296 {
		t.Fatalf("sme min_bid_quantity: %v %v", sme, err)
	}
	if d.RegistrarName == nil || *d.RegistrarName != "KFin Technologies" || *d.Registrar != " karvy " {
		t.Fatalf("registrar_name %v", d.RegistrarName)
	}
	if sme, _ := repo.Get(ctx, seedIDs[1]); sme.RegistrarName == nil || *sme.RegistrarName != "NEWREG" {
		t.Fatal("unmapped registrar must show the code")
	}
	if d, _ := repo.Get(ctx, seedIDs[2]); d.RegistrarName != nil || d.ExpectedAllotmentDate != nil || d.ExpectedListingDate != nil {
		t.Fatal("no registrar / no estimate: null")
	}
	if d.ExpectedAllotmentDate == nil || d.ExpectedAllotmentDate.String() != "2026-12-04" || d.ExpectedListingDate.String() != "2026-12-08" || d.AllotmentDate != nil {
		t.Fatalf("estimates %v %v", d.ExpectedAllotmentDate, d.ExpectedListingDate)
	}
	if sme, _ := repo.Get(ctx, seedIDs[1]); sme.ExpectedAllotmentDate.String() != "2026-12-05" || sme.ExpectedListingDate.String() != "2026-12-08" {
		t.Fatalf("actual date must win: %v", sme.ExpectedAllotmentDate)
	}
	items, err := repo.List(ctx, ListParams{Statuses: DefaultStatuses, Fetch: 1000})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.ID == seedIDs[0] && (it.RegistrarName == nil || *it.RegistrarName != "KFin Technologies" ||
			it.ExpectedListingDate == nil || it.ExpectedListingDate.String() != "2026-12-08") {

			t.Fatal("list registrar_name")
		}
	}
	if d.CompanyName != "Seed Co A" || d.ISIN != nil || d.IssueType != "unknown" || d.UpdatedAt.IsZero() {
		t.Fatalf("detail %+v", d)
	}
	if _, offset := d.UpdatedAt.Zone(); offset != 5*3600+1800 {
		t.Fatalf("updated_at not in IST: %v", d.UpdatedAt)
	}
	for _, missing := range []string{seedIDs[5], "ffffffff-0000-4000-8000-0000000000ff"} {
		if _, err := repo.Get(ctx, missing); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", missing, err)
		}
	}
}

func TestIntegrationSubscription(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()

	rows, err := repo.Subscription(ctx, seedIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Category != "QIB" || rows[0].SubCategory != nil ||
		rows[1].Category != "RETAIL" || *rows[1].SubCategory != "IND" || rows[1].Quantity != 900 || rows[1].BidCount != 9 {
		t.Fatalf("rows %+v", rows)
	}

	rows, err = repo.Subscription(ctx, seedIDs[1]) // IPO hai, data nahi
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("empty: %v %v", rows, err)
	}
	// needs_review IPO ka data view me nahi, aur IPO khud bhi nahi: 404.
	if _, err := repo.Subscription(ctx, seedIDs[5]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden: %v", err)
	}
}

func TestIntegrationIPOAPICannotReadTables(t *testing.T) {
	tx := integrationTx(t)
	_, err := tx.Exec(context.Background(), "select 1 from public.ipos limit 1")
	if err == nil {
		t.Fatal("ipo_api must not read the ipos table")
	}
}

func TestIntegrationSearch(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()
	all := slices.Clone(Statuses)
	find := func(q string, statuses []string) []string {
		t.Helper()
		items, err := repo.List(ctx, ListParams{Statuses: statuses, Query: q, Fetch: 1000})
		if err != nil {
			t.Fatal(err)
		}
		return onlySeeded(items)
	}
	if got := find("seed co b", all); !slices.Equal(got, []string{seedIDs[1]}) {
		t.Fatalf("name: %v", got)
	}
	if got := find("seedd", all); !slices.Equal(got, []string{seedIDs[3]}) {
		t.Fatalf("symbol: %v", got)
	}
	if got := find("SEED", []string{"closed"}); !slices.Equal(got, []string{seedIDs[4], seedIDs[3]}) {
		t.Fatalf("with status: %v", got)
	}
	if got := find("seed co f", all); len(got) != 0 {
		t.Fatalf("needs_review row visible: %v", got)
	}
	// % aur _ literal hain, wildcard nahi.
	if got := find("seed%", all); len(got) != 0 {
		t.Fatalf("%% wildcard: %v", got)
	}
	if got := find("seed_co", all); len(got) != 0 {
		t.Fatalf("_ wildcard: %v", got)
	}
}

func TestIntegrationCalendar(t *testing.T) {
	tx := integrationTx(t)
	repo := NewPGRepository(tx, 5*time.Second, nil)
	ctx := context.Background()
	ids := func(from, to Date) []string {
		t.Helper()
		ps, err := repo.Calendar(ctx, from, to)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, p := range ps {
			if slices.Contains(seedIDs, p.ID) {
				out = append(out, p.ID)
			}
		}
		slices.Sort(out)
		return out
	}
	want := []string{seedIDs[0], seedIDs[1]}
	slices.Sort(want)
	// 2026-12-02: sirf hidden (needs_review) seed 5 ka open; 04 = seed 0 ka est allotment; 05 = seed 1 ki asli allotment.
	if got := ids(NewDate(2026, 12, 4), NewDate(2026, 12, 5)); !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := ids(NewDate(2026, 12, 2), NewDate(2026, 12, 2)); len(got) != 0 {
		t.Fatalf("hidden IPO in calendar: %v", got)
	}
	ps, _ := repo.Calendar(ctx, NewDate(2026, 12, 8), NewDate(2026, 12, 8)) // seed 0/1 ki est listing
	cal := BuildCalendar(NewDate(2026, 12, 8), NewDate(2026, 12, 8), ps)
	n := 0
	for _, d := range cal.Days {
		for _, e := range d.Events {
			if e.Event == "expected_listing" && slices.Contains(seedIDs, e.IPOID) {
				n++
			}
		}
	}
	if n != 2 {
		t.Fatalf("expected_listing events %d: %+v", n, cal.Days)
	}
}
