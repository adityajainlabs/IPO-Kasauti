package apply

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TEST_DATABASE_URL: sab migrations (20261213000000 tak: queue columns, ipo_settings join) lagi hon, aur user ko SET ROLE ipo_app ka
// haq ho (local superuser). Seed admin se; store ki saari queries ipo_app ke roop me.
func integrationStore(t *testing.T) (*PGStore, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	var ok bool
	if err := admin.QueryRow(ctx, `select to_regclass('public.ipo_settings') is not null and exists
		(select 1 from information_schema.columns where table_name = 'applications' and column_name = 'queued_for')`).Scan(&ok); err != nil || !ok {
		t.Skip("applications/ipo_settings/queue migrations not applied")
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
	_, err = admin.Exec(ctx, `insert into public.ipos (id, company_name, name_key, symbol, board, status, primary_source,
		open_date, close_date, needs_review) values ('11111111-1111-4111-8111-111111111111', 'Guj Victory', 'guj victory',
		'GUJVICTORY', 'mainboard', 'open', 'nse', current_date, current_date + 2, false) on conflict (id) do nothing`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		admin.Exec(ctx, `delete from public.application_events where application_id in (select id from public.applications where ipo_id = '11111111-1111-4111-8111-111111111111')`)
		admin.Exec(ctx, `delete from public.application_bids where application_id in (select id from public.applications where ipo_id = '11111111-1111-4111-8111-111111111111')`)
		admin.Exec(ctx, `delete from public.applications where ipo_id = '11111111-1111-4111-8111-111111111111'`)
		admin.Exec(ctx, `delete from public.ipos where id = '11111111-1111-4111-8111-111111111111'`)
	})
	return &PGStore{Pool: pool, Timeout: 5 * time.Second}, admin
}

func TestIntegrationStoreLifecycle(t *testing.T) {
	st, admin := integrationStore(t)
	ctx := context.Background()
	k, _ := NewKeys(testKey)

	ipo, err := st.IPO(ctx, ipoID)
	if err != nil || ipo.Symbol != "GUJVICTORY" {
		t.Fatal(err)
	}
	if _, err := st.IPO(ctx, "22222222-1111-4111-8111-111111111111"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	newApp := func(user, key string, dry bool, pan string) NewApplication {
		id, _ := newUUID()
		enc, _ := k.Seal(id, []byte(`{"pan":"`+pan+`"}`))
		return NewApplication{ID: id, UserID: user, IPOID: ipoID, Symbol: "GUJVICTORY", CaCode: "RETAIL",
			AmountPaise: 2940000, IdemKey: key, RequestHash: k.RequestHash([]byte(key)), InvestorEnc: enc,
			PANLast4: pan[6:], PANHMAC: k.PANHash(pan), UPIMasked: "in***@okhdfc", DryRun: dry, Prefix: "TST",
			Bids: []PlanBid{{No: 1, Quantity: 98, AtCutOff: true, EffPaise: 15200, AmountPaise: 1489600},
				{No: 2, Quantity: 196, PricePaise: 15000, EffPaise: 15000, AmountPaise: 2940000}},
			Event: map[string]any{"symbol": "GUJVICTORY"}}
	}

	a, err := st.Create(ctx, newApp(alice.ID, "key-int-0001", false, "ABCPE1234F"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "pending" || a.AmountPaise != 2940000 || len(a.Number) != 16 || a.Number[:3] != "TST" ||
		len(a.Bids) != 2 || a.Bids[0].PricePaise != nil || *a.Bids[1].PricePaise != 15000 {
		t.Fatalf("%+v", a)
	}
	if _, err := st.Create(ctx, newApp(alice.ID, "key-int-0001", false, "ABCPE9999F")); !errors.Is(err, ErrDuplicateKey) {
		t.Fatal("dup key:", err)
	}
	// Wahi user, parivaar ka doosra PAN, wahi IPO: chalta hai (20261216000000).
	if _, err := st.Create(ctx, newApp(alice.ID, "key-int-0002", false, "ABCPE9999F")); err != nil {
		t.Fatal("same user, other PAN:", err)
	}
	if _, err := st.Create(ctx, newApp(bob.ID, "key-int-0003", false, "ABCPE1234F")); !errors.Is(err, ErrActiveExists) {
		t.Fatal("same PAN:", err)
	}
	// Dry run row asli ko nahi rokti.
	if _, err := st.Create(ctx, newApp(alice.ID, "key-int-0004", true, "ABCPE1234F")); err != nil {
		t.Fatal("dry run blocked:", err)
	}

	got, err := st.FindByKey(ctx, alice.ID, "key-int-0001")
	if err != nil || got.ID != a.ID || string(got.RequestHash) != string(k.RequestHash([]byte("key-int-0001"))) {
		t.Fatal(err)
	}
	if none, err := st.FindByKey(ctx, bob.ID, "key-int-0001"); none != nil || err != nil {
		t.Fatal("other user's key")
	}

	ok, ref, code, reason, flag, blocked := "success", int64(2026120900000011), int32(0), "theek", "S", int64(2940000)
	upi := int32(100)
	ts := "09-12-2026 11:00:00"
	now := time.Now().Truncate(time.Microsecond)
	if err := st.SaveOutcome(ctx, a.ID, Outcome{Status: "submitted", NSEStatus: &ok, NSEReasonCode: &code, NSEReason: &reason,
		DPVerStatus: &flag, UPIPaymentStatus: &upi, UPIAmtBlockedPaise: &blocked, NSETimestamp: &ts,
		Bids: []BidOutcome{{No: 2, RefNo: &ref, Status: &ok}}}, now); err != nil {
		t.Fatal(err)
	}
	got, err = st.Get(ctx, alice.ID, a.ID)
	if err != nil || got.Status != "submitted" || *got.DPVerStatus != "S" || *got.UPIAmtBlockedPaise != 2940000 ||
		*got.Bids[1].RefNo != ref || *got.Bids[1].Status != "success" || got.Bids[0].Status != nil || !got.NSECheckedAt.Equal(now) {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := st.Get(ctx, bob.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("other user")
	}
	list, err := st.List(ctx, alice.ID, 50)
	if err != nil || len(list) != 3 || len(list[0].Bids) != 2 {
		t.Fatalf("%v %d", err, len(list))
	}
	if err := st.Touch(ctx, a.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddEvent(ctx, a.ID, "nse.add.response", 200, map[string]any{"status": "success"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddEvent(ctx, "", "callback.unknown", 0, map[string]any{}); err != nil {
		t.Fatal(err)
	}

	// Cancel ke helpers.
	if enc, err := st.InvestorEnc(ctx, alice.ID, a.ID); err != nil || len(enc) < 29 {
		t.Fatal("investor enc", err)
	}
	if _, err := st.InvestorEnc(ctx, bob.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("investor enc other user")
	}
	if err := st.SetCancelRequested(ctx, a.ID, &now); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Get(ctx, alice.ID, a.ID); got.CancelRequestedAt == nil || !got.CancelRequestedAt.Equal(now) {
		t.Fatal("cancel requested")
	}
	cancelled := "cancelled"
	if err := st.SaveOutcome(ctx, a.ID, Outcome{Status: cancelled}, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCancelRequested(ctx, a.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Get(ctx, alice.ID, a.ID); got.Status != "cancelled" || got.CancelRequestedAt != nil {
		t.Fatal("cancelled")
	}

	// Allotment.
	q, p := int64(98), int64(15200)
	if err := st.SaveAllotment(ctx, a.ID, nil, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAllotment(ctx, a.ID, &q, &p, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Get(ctx, alice.ID, a.ID); got.AllottedQuantity == nil || *got.AllottedQuantity != 98 || *got.AllotmentPaise != 15200 || !got.AllotmentCheckedAt.Equal(now) {
		t.Fatal("allotment")
	}

	// cmd/allotment ka JobDB (ipo_app).
	conn, err := st.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Release)
	job := JobDB{Conn: conn.Conn()}
	if _, err := admin.Exec(ctx, `delete from public.eipo_job_state where name = 'allotment_window'`); err != nil {
		t.Fatal(err)
	}
	if lt, lr, err := job.JobState(ctx); err != nil || lt != nil || lr != nil {
		t.Fatal("job state", err)
	}
	if ok, err := job.Claim(ctx, now); err != nil || !ok {
		t.Fatal("claim", err)
	}
	if ok, _ := job.Claim(ctx, now.Add(10*time.Minute)); ok {
		t.Fatal("claimed again within 15 min")
	}
	if ok, _ := job.Claim(ctx, now.Add(15*time.Minute)); !ok {
		t.Fatal("claim after 15 min")
	}
	if err := job.SaveLastTo(ctx, now); err != nil {
		t.Fatal(err)
	}
	if lt, _, _ := job.JobState(ctx); lt == nil || !lt.Equal(now) {
		t.Fatal("last_to")
	}
	b2 := newApp(bob.ID, "key-int-0005", false, "ABCPE7777F")
	b2.IPOID = ipoID
	if _, err := admin.Exec(ctx, `update public.applications set status = 'failed' where id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	sub, err := st.Create(ctx, b2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `update public.applications set status = 'submitted' where id = $1`, sub.ID); err != nil {
		t.Fatal(err)
	}
	if o, err := job.OldestOpen(ctx); err != nil || o == nil {
		t.Fatal("oldest", err)
	}
	price := int64(15200)
	if mine, err := job.ApplyAllotment(ctx, "GUJVICTORY", sub.Number, 98, &price, now); err != nil || !mine {
		t.Fatal("apply allotment", err)
	}
	if mine, _ := job.ApplyAllotment(ctx, "GUJVICTORY", "NOTOURS00000001", 98, &price, now); mine {
		t.Fatal("other application matched")
	}
	if got, _ := st.Get(ctx, bob.ID, sub.ID); got.AllottedQuantity == nil || *got.AllottedQuantity != 98 {
		t.Fatal("allotment not saved")
	}

	// Callbacks.
	if id, err := st.FindByNumber(ctx, "GUJVICTORY", sub.Number); err != nil || id != sub.ID {
		t.Fatal("find by number", err)
	}
	if _, err := st.FindByNumber(ctx, "OTHER", sub.Number); !errors.Is(err, ErrNotFound) {
		t.Fatal("symbol must match")
	}
	fc, rs := "E12", "nahi mila"
	if err := st.UpdateDP(ctx, sub.ID, "F", &fc, &rs); err != nil {
		t.Fatal(err)
	}
	st100, blk := int32(100), int64(1489600)
	if err := st.UpdatePay(ctx, sub.ID, &st100, &blk, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Get(ctx, bob.ID, sub.ID); *got.DPVerStatus != "F" || *got.DPVerFailCode != "E12" || *got.UPIPaymentStatus != 100 || *got.UPIAmtBlockedPaise != 1489600 {
		t.Fatal("callback updates")
	}

	// investor_enc saaf PAN nahi; events me bhi nahi.
	var blob []byte
	var events int
	admin.QueryRow(ctx, `select investor_enc from public.applications where id = $1`, a.ID).Scan(&blob)
	admin.QueryRow(ctx, `select count(*) from public.application_events where application_id = $1 and payload::text like '%ABCPE%'`, a.ID).Scan(&events)
	if p, err := k.Open(a.ID, blob); err != nil || string(p) != `{"pan":"ABCPE1234F"}` || events != 0 {
		t.Fatal("encryption/events")
	}
}

// PendingForReconcile: saare users ki asli pending, since ke baad, purani pehle, limit tak.
func TestIntegrationPendingForReconcile(t *testing.T) {
	st, admin := integrationStore(t)
	ctx := context.Background()
	k, _ := NewKeys(testKey)
	mk := func(user, key, pan string, dry bool) *Application {
		id, _ := newUUID()
		enc, _ := k.Seal(id, []byte(`{"pan":"`+pan+`"}`))
		a, err := st.Create(ctx, NewApplication{ID: id, UserID: user, IPOID: ipoID, Symbol: "GUJVICTORY", CaCode: "RETAIL",
			AmountPaise: 1489600, IdemKey: key, RequestHash: k.RequestHash([]byte(key)), InvestorEnc: enc,
			PANLast4: pan[6:], PANHMAC: k.PANHash(pan), UPIMasked: "in***@okhdfc", DryRun: dry, Prefix: "TST",
			Bids:  []PlanBid{{No: 1, Quantity: 98, AtCutOff: true, EffPaise: 15200, AmountPaise: 1489600}},
			Event: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	alicePending := mk(alice.ID, "key-rec-0001", "ABCPE1111F", false)
	bobPending := mk(bob.ID, "key-rec-0002", "ABCPE2222F", false)
	dry := mk(alice.ID, "key-rec-0003", "ABCPE3333F", true)
	ids := func(refs []PendingRef) map[string]bool {
		m := map[string]bool{}
		for _, r := range refs {
			m[r.ID] = true
		}
		return m
	}
	now := time.Now()
	// Kabhi jaanch nahi hui: dono asli pending due hain, dry run kabhi nahi.
	refs, err := st.PendingForReconcile(ctx, now, 500)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(refs); !got[alicePending.ID] || !got[bobPending.ID] || got[dry.ID] {
		t.Fatalf("%+v", refs)
	}
	set := func(id, sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, "update public.applications set "+sql+" where id = $1", id); err != nil {
			t.Fatal(err)
		}
	}
	// Abhi jaanch hui (taaza application): 100s tak nahi, uske baad phir.
	set(alicePending.ID, "nse_checked_at = now()")
	refs, _ = st.PendingForReconcile(ctx, now, 500)
	if ids(refs)[alicePending.ID] {
		t.Fatal("abhi jaanchi hui dobara aayi")
	}
	refs, _ = st.PendingForReconcile(ctx, now.Add(3*time.Minute), 500)
	if !ids(refs)[alicePending.ID] {
		t.Fatal("3 min baad nahi aayi")
	}
	// Purani (1 ghanta) submitted, mandate abhi nahi: har 10 min. 5 min pehle jaanchi = nahi, 11 min = haan.
	set(bobPending.ID, "status = 'submitted', created_at = now() - interval '1 hour', nse_checked_at = now() - interval '5 minutes'")
	refs, _ = st.PendingForReconcile(ctx, now, 500)
	if ids(refs)[bobPending.ID] {
		t.Fatal("5 min pehle jaanchi hui submitted aayi")
	}
	refs, _ = st.PendingForReconcile(ctx, now.Add(6*time.Minute), 500)
	if !ids(refs)[bobPending.ID] {
		t.Fatal("submitted 11 min baad nahi aayi (15 min wali seema ab nahi)")
	}
	// Payment final (100 = block): ab kabhi nahi.
	set(bobPending.ID, "upi_payment_status = 100")
	refs, _ = st.PendingForReconcile(ctx, now.Add(time.Hour), 500)
	if ids(refs)[bobPending.ID] {
		t.Fatal("payment final ke baad bhi aayi")
	}
	if refs, _ = st.PendingForReconcile(ctx, now.Add(time.Hour), 1); len(refs) != 1 {
		t.Fatalf("limit %+v", refs)
	}
}

// Series: number ek-ek karke, wahi remark me; khatam hone par prefix; nayi range purane number ke baad se.
func TestIntegrationSeriesNumbers(t *testing.T) {
	st, admin := integrationStore(t)
	ctx := context.Background()
	var has bool
	if err := admin.QueryRow(ctx, `select exists (select 1 from information_schema.columns
		where table_name = 'ipo_settings' and column_name = 'series_next')`).Scan(&has); err != nil || !has {
		t.Skip("20261214000000 not applied")
	}
	k, _ := NewKeys(testKey)
	if _, err := admin.Exec(ctx, `insert into public.ipo_settings (ipo_id, series_prefix, series_width, series_start,
		series_end, series_next, updated_by) values ($1, 'ZZS', 9, 1, 2, 1, 'test@example.com')
		on conflict (ipo_id) do update set series_prefix = 'ZZS', series_width = 9, series_start = 1, series_end = 2, series_next = 1`, ipoID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(context.Background(), `delete from public.ipo_settings where ipo_id = $1`, ipoID) }) //nolint:errcheck
	if ipo, err := st.IPO(ctx, ipoID); err != nil || !ipo.Series {
		t.Fatal(err, ipo)
	}
	create := func(i int, series bool) *Application {
		t.Helper()
		id, _ := newUUID()
		pan := "ABCPE000" + string(rune('0'+i)) + "F"
		key := "key-series-000" + string(rune('0'+i))
		enc, _ := k.Seal(id, []byte(`{}`))
		a, err := st.Create(ctx, NewApplication{ID: id, UserID: "cccccccc-0000-4000-8000-00000000000" + string(rune('0'+i)),
			IPOID: ipoID, Symbol: "GUJVICTORY", CaCode: "RETAIL", AmountPaise: 1489600, IdemKey: key,
			RequestHash: k.RequestHash([]byte(key)), InvestorEnc: enc, PANLast4: pan[6:], PANHMAC: k.PANHash(pan),
			UPIMasked: "in***@okhdfc", Prefix: "TST", Series: series,
			Bids:  []PlanBid{{No: 1, Quantity: 98, AtCutOff: true, EffPaise: 15200, AmountPaise: 1489600}},
			Event: map[string]any{"symbol": "GUJVICTORY"}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := create(1, true); a.Number != "ZZS000000001" || a.Bids[0].Remark != "ZZS000000001" {
		t.Fatalf("%q %q", a.Number, a.Bids[0].Remark)
	}
	// Series false (dry run): series ka number kharch nahi.
	if a := create(2, false); a.Number[:3] != "TST" || a.Bids[0].Remark != "b1" {
		t.Fatalf("%q %q", a.Number, a.Bids[0].Remark)
	}
	if a := create(3, true); a.Number != "ZZS000000002" {
		t.Fatal(a.Number)
	}
	// Khatam: prefix + sequence.
	if a := create(4, true); a.Number[:3] != "TST" || len(a.Number) != 16 || a.Bids[0].Remark != "b1" {
		t.Fatalf("%q %q", a.Number, a.Bids[0].Remark)
	}
}
