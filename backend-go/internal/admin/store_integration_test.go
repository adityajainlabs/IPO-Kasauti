package admin

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TEST_DATABASE_URL: local/disposable Postgres, sab migrations (20261212000000 tak) lagi hon, user ko
// SET ROLE ipo_app ka haq ho. Warna skip. admin_audit_log append-only hai: test ki audit rows rehti hain.
const itIPO = "33333333-3333-4333-8333-333333333333"

func integration(t *testing.T) (*PGStore, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	super, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(super.Close)
	var ok bool
	if err := super.QueryRow(ctx, `select to_regclass('public.ipo_settings') is not null`).Scan(&ok); err != nil || !ok {
		t.Skip("20261212000000 not applied")
	}
	if err := super.QueryRow(ctx, `select to_regclass('public.admin_users') is not null`).Scan(&ok); err != nil || !ok {
		t.Skip("20261215000000 not applied")
	}
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "set role ipo_app")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skip("cannot SET ROLE ipo_app: ", err)
	}
	if _, err := super.Exec(ctx, `insert into public.ipos (id, company_name, name_key, symbol, board, status,
		primary_source, open_date, close_date, needs_review) values ($1, 'Admin Test', 'admin test', 'ADMTEST',
		'mainboard', 'open', 'nse', current_date, current_date + 2, false) on conflict (id) do nothing`, itIPO); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		super.Exec(ctx, `delete from public.ipo_settings where ipo_id = $1`, itIPO) //nolint:errcheck
		super.Exec(ctx, `delete from public.ipos where id = $1`, itIPO)             //nolint:errcheck
	})
	return &PGStore{Pool: pool, Timeout: 5 * time.Second}, super
}

func latestAudit(t *testing.T, st *PGStore) AuditEntry {
	t.Helper()
	rows, err := st.Audit(context.Background(), 1)
	if err != nil || len(rows) != 1 {
		t.Fatal(err, len(rows))
	}
	return rows[0]
}

func TestIntegrationPrefixAudit(t *testing.T) {
	st, super := integration(t)
	ctx := context.Background()
	ab := "AB"

	s, changed, err := st.SetPrefix(ctx, itIPO, &ab, "boss@gmail.com")
	if err != nil || !changed || *s.Prefix != "AB" || *s.UpdatedBy != "boss@gmail.com" {
		t.Fatal(err, changed)
	}
	e := latestAudit(t, st)
	if e.AdminEmail != "boss@gmail.com" || e.Action != "ipo.prefix.insert" || e.OldValue != nil || *e.NewValue != "AB" || *e.IPOID != itIPO {
		t.Fatalf("%+v", e)
	}
	// Wahi value: kuch nahi likha.
	if _, changed, err := st.SetPrefix(ctx, itIPO, &ab, "boss@gmail.com"); err != nil || changed {
		t.Fatal(err, changed)
	}
	if latestAudit(t, st).ID != e.ID {
		t.Fatal("same value audited")
	}
	// Default par wapas.
	if _, changed, err := st.SetPrefix(ctx, itIPO, nil, "boss@gmail.com"); err != nil || !changed {
		t.Fatal(err)
	}
	if e := latestAudit(t, st); e.Action != "ipo.prefix.update" || *e.OldValue != "AB" || e.NewValue != nil {
		t.Fatalf("%+v", e)
	}
	ipos, err := st.ListIPOs(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, i := range ipos {
		found = found || (i.ID == itIPO && i.Override == nil && i.Real == 0)
	}
	if !found {
		t.Fatal("ipo not listed")
	}
	if _, _, err := st.SetPrefix(ctx, "44444444-4444-4444-8444-444444444444", &ab, "boss@gmail.com"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	// Table Editor jaisa (ipo_app nahi), updated_by na badla: 'db:<role>'.
	if _, err := super.Exec(ctx, `update public.ipo_settings set application_number_prefix = 'XY' where ipo_id = $1`, itIPO); err != nil {
		t.Fatal(err)
	}
	if e := latestAudit(t, st); !strings.HasPrefix(e.AdminEmail, "db:") || *e.NewValue != "XY" {
		t.Fatalf("%+v", e)
	}
	// DB check: galat prefix.
	if _, err := super.Exec(ctx, `update public.ipo_settings set application_number_prefix = 'ab' where ipo_id = $1`, itIPO); err == nil {
		t.Fatal("check constraint")
	}

	// Audit log append-only: ipo_app aur superuser dono ke liye.
	for name, db := range map[string]*pgxpool.Pool{"ipo_app": st.Pool, "super": super} {
		if _, err := db.Exec(ctx, `update public.admin_audit_log set action = 'x.y.z' where id = $1`, e.ID); err == nil {
			t.Fatal(name, "update allowed")
		}
		if _, err := db.Exec(ctx, `delete from public.admin_audit_log where id = $1`, e.ID); err == nil {
			t.Fatal(name, "delete allowed")
		}
	}
}

func TestIntegrationSeries(t *testing.T) {
	st, super := integration(t)
	ctx := context.Background()
	var has bool
	if err := super.QueryRow(ctx, `select exists (select 1 from information_schema.columns
		where table_name = 'ipo_settings' and column_name = 'series_next')`).Scan(&has); err != nil || !has {
		t.Skip("20261214000000 not applied")
	}
	sr, _ := ParseSeries("ZZT000000001", "ZZT000000003")
	cur, changed, err := st.SetSeries(ctx, itIPO, &sr, "boss@gmail.com")
	if err != nil || !changed || cur.Next != 1 {
		t.Fatal(err, changed, cur)
	}
	if a := latestAudit(t, st); a.Action != "ipo.series.insert" && a.Action != "ipo.series.update" ||
		a.NewValue == nil || *a.NewValue != "ZZT000000001-ZZT000000003" {
		t.Fatalf("%+v", a)
	}
	// Number allot hona (series_next badhna): na audit row, na updated_at.
	before := latestAudit(t, st).ID
	var at1, at2 time.Time
	super.QueryRow(ctx, `select updated_at from public.ipo_settings where ipo_id = $1`, itIPO).Scan(&at1) //nolint:errcheck
	if _, err := st.Pool.Exec(ctx, `update public.ipo_settings set series_next = series_next + 1 where ipo_id = $1`, itIPO); err != nil {
		t.Fatal(err)
	}
	super.QueryRow(ctx, `select updated_at from public.ipo_settings where ipo_id = $1`, itIPO).Scan(&at2) //nolint:errcheck
	if latestAudit(t, st).ID != before || !at1.Equal(at2) {
		t.Fatal("allotment ne audit/updated_at chheda")
	}
	// Wahi range dobara: Next nahi chhedta.
	cur, changed, err = st.SetSeries(ctx, itIPO, &sr, "boss@gmail.com")
	if err != nil || changed || cur.Next != 2 {
		t.Fatal(err, changed, cur)
	}
	ipos, err := st.ListIPOs(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, i := range ipos {
		if i.ID == itIPO {
			found = i.Series != nil && i.Series.Next == 2 && i.Series.End == 3
		}
	}
	if !found {
		t.Fatal("list me series nahi")
	}
	// Seema ke bahar next: DB check rokta hai.
	if _, err := st.Pool.Exec(ctx, `update public.ipo_settings set series_next = 9 where ipo_id = $1`, itIPO); err == nil {
		t.Fatal("series_next seema ke bahar chala gaya")
	}
	cur, changed, err = st.SetSeries(ctx, itIPO, nil, "boss@gmail.com")
	if err != nil || !changed || cur != nil {
		t.Fatal(err, changed, cur)
	}
	if a := latestAudit(t, st); a.Action != "ipo.series.update" || a.NewValue != nil {
		t.Fatalf("%+v", a)
	}
}

// Applications: filter, ginti, masked PAN, bids aur events; investor_enc kabhi bahar nahi.
func TestIntegrationApplications(t *testing.T) {
	st, super := integration(t)
	ctx := context.Background()
	const id = "55555555-5555-4555-8555-555555555555"
	clean := func() {
		super.Exec(ctx, `delete from public.application_events where application_id = $1`, id) //nolint:errcheck
		super.Exec(ctx, `delete from public.application_bids where application_id = $1`, id)   //nolint:errcheck
		super.Exec(ctx, `delete from public.applications where id = $1`, id)                   //nolint:errcheck
	}
	clean()
	t.Cleanup(clean)
	if _, err := super.Exec(ctx, `insert into public.applications (id, user_id, ipo_id, symbol, application_number, ca_code,
		status, amount, idempotency_key, request_hash, investor_enc, pan_last4, pan_hmac, upi_masked)
		values ($1, 'cccccccc-0000-4000-8000-000000000009', $2, 'ADMTEST', 'ZZADM00000000001', 'RETAIL', 'submitted', 14896,
		'key-admin-0001', decode(repeat('00', 32), 'hex'), decode(repeat('00', 40), 'hex'), '234F',
		decode(repeat('01', 32), 'hex'), 'in***@okhdfc')`, id, itIPO); err != nil {
		t.Fatal(err)
	}
	if _, err := super.Exec(ctx, `insert into public.application_bids (application_id, bid_no, quantity, at_cut_off, amount,
		bid_reference_number, remark) values ($1, 1, 98, true, 14896, 1234567890123456, 'ZZADM00000000001')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := super.Exec(ctx, `insert into public.application_events (application_id, kind, http_status, payload)
		values ($1, 'apply.sent', 200, '{"symbol":"ADMTEST"}')`, id); err != nil {
		t.Fatal(err)
	}

	apps, total, counts, err := st.ListApplications(ctx, AppFilter{IPOID: itIPO, Query: "adm0000", Limit: 10})
	if err != nil || total != 1 || len(apps) != 1 || counts["submitted"] != 1 {
		t.Fatal(err, total, len(apps), counts)
	}
	a := apps[0]
	if a.ApplicationNumber != "ZZADM00000000001" || a.PANMasked != "XXXXXX234F" || a.CompanyName != "Admin Test" ||
		a.Amount != 14896 || a.Quantity == nil || *a.Quantity != 98 {
		t.Fatalf("%+v", a)
	}
	// Status filter list ko chhanta hai, ginti ko nahi.
	apps, total, counts, err = st.ListApplications(ctx, AppFilter{IPOID: itIPO, Status: "failed", Limit: 10})
	if err != nil || total != 0 || len(apps) != 0 || counts["submitted"] != 1 {
		t.Fatal(err, total, len(apps), counts)
	}
	if apps, _, _, err = st.ListApplications(ctx, AppFilter{Query: "234f", Limit: 10, Offset: 0}); err != nil || len(apps) < 1 {
		t.Fatal("PAN last 4 search", err, len(apps))
	}

	d, err := st.GetApplication(ctx, id)
	if err != nil || len(d.Bids) != 1 || len(d.Events) != 1 || *d.Bids[0].BidReferenceNumber != "1234567890123456" ||
		d.Events[0].Payload["symbol"] != "ADMTEST" {
		t.Fatalf("%v %+v", err, d)
	}
	if _, err := st.GetApplication(ctx, itIPO); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing:", err)
	}

	// Users: admin_users view (20261215000000) se naam/email, user filter, audit row.
	const uid = "cccccccc-0000-4000-8000-000000000009"
	if _, err := super.Exec(ctx, `insert into auth.users (id, email, raw_user_meta_data) values ($1, 'asha.it@example.com',
		'{"full_name":"Asha Integration"}') on conflict (id) do nothing`, uid); err != nil {
		t.Skip("auth.users nahi likh sake: ", err)
	}
	t.Cleanup(func() { super.Exec(context.Background(), `delete from auth.users where id = $1`, uid) }) //nolint:errcheck
	apps, _, _, err = st.ListApplications(ctx, AppFilter{UserID: uid, Limit: 10})
	if err != nil || len(apps) != 1 || apps[0].UserEmail == nil || *apps[0].UserEmail != "asha.it@example.com" ||
		*apps[0].UserName != "Asha Integration" {
		t.Fatalf("user join: %v %+v", err, apps)
	}
	if apps, _, _, _ = st.ListApplications(ctx, AppFilter{UserID: itIPO, Limit: 10}); len(apps) != 0 {
		t.Fatal("user filter")
	}
	users, n, err := st.ListUsers(ctx, "asha.it", 10, 0)
	if err != nil || n != 1 || len(users) != 1 || users[0].Applications != 1 || users[0].Submitted != 1 || users[0].LastAppliedAt == nil {
		t.Fatalf("users: %v %d %+v", err, n, users)
	}
	if users, n, err = st.ListUsers(ctx, "nobody-like-this", 10, 0); err != nil || n != 0 || len(users) != 0 {
		t.Fatal("users empty:", err, n)
	}
	if err := st.LogAction(ctx, "admin@example.com", "application.cancel", itIPO, "ZZADM00000000001"); err != nil {
		t.Fatal(err)
	}
	log, _ := st.Audit(ctx, 1)
	if len(log) != 1 || log[0].Action != "application.cancel" || *log[0].NewValue != "ZZADM00000000001" {
		t.Fatalf("audit %+v", log)
	}
}
