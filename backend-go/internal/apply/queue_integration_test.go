package apply

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Asli Postgres par queue ke store methods (TEST_DATABASE_URL, warna skip).
func TestIntegrationQueueStore(t *testing.T) {
	st, _ := integrationStore(t)
	ctx := context.Background()
	k, _ := NewKeys(testKey)
	day := istAt("2026-12-09 00:00")

	mk := func(user, key, pan string) NewApplication {
		id, _ := newUUID()
		enc, _ := k.Seal(id, []byte(`{"pan":"`+pan+`"}`))
		return NewApplication{ID: id, UserID: user, IPOID: ipoID, Symbol: "GUJVICTORY", CaCode: "RETAIL",
			AmountPaise: 1489600, IdemKey: key, RequestHash: k.RequestHash([]byte(key)), InvestorEnc: enc,
			PANLast4: pan[6:], PANHMAC: k.PANHash(pan), UPIMasked: "in***@okhdfc", Prefix: "QUE",
			Bids:   []PlanBid{{No: 1, Quantity: 98, AtCutOff: true, EffPaise: 15200, AmountPaise: 1489600}},
			Event:  map[string]any{"queued_for": "2026-12-09"},
			Queued: true, QueuedFor: day}
	}
	a, err := st.Create(ctx, mk(alice.ID, "key-que-0001", "ABCPE1234F"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "queued" || a.QueuedFor == nil || a.QueuedFor.Format("2006-01-02") != "2026-12-09" {
		t.Fatalf("%+v", a)
	}
	// Queued bhi "ek PAN, ek IPO me ek chalti" me gini jaati hai (doosra user, wahi PAN).
	if _, err := st.Create(ctx, mk(bob.ID, "key-que-0002", "ABCPE1234F")); !errors.Is(err, ErrActiveExists) {
		t.Fatal(err)
	}
	refs, err := st.DueQueued(ctx, day, QueueCursor{}, 10)
	if err != nil || len(refs) == 0 {
		t.Fatal(err, refs)
	}
	if n, err := st.CountDueQueued(ctx, day.AddDate(0, 0, -1)); err != nil || n != 0 {
		t.Fatal("not due yesterday", n, err)
	}
	now := time.Now()
	if ok, err := st.ClaimQueued(ctx, a.ID, now); !ok || err != nil {
		t.Fatal("claim", err)
	}
	if ok, _ := st.ClaimQueued(ctx, a.ID, now); ok {
		t.Fatal("claimed twice")
	}
	if ok, _ := st.CancelQueued(ctx, a.ID); ok {
		t.Fatal("cancel after claim")
	}
	if err := st.MarkPending(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if refs, _ := st.PendingForReconcile(ctx, now.Add(-time.Minute), 50); !containsRef(refs, a.ID) {
		t.Fatal("reconcile by sent_at")
	}
	if ok, _ := st.FailQueued(ctx, a.ID, "price_band_changed"); ok {
		t.Fatal("pending is not queued/submitting")
	}

	b, err := st.Create(ctx, mk(bob.ID, "key-que-0003", "ABCPF1234G"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Requeue(ctx, b.ID, day.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.FailQueued(ctx, b.ID, "price_band_changed"); !ok || err != nil {
		t.Fatal(err)
	}
	if g, _ := st.Get(ctx, bob.ID, b.ID); g.Status != "failed" || *g.FailCode != "price_band_changed" ||
		g.QueuedFor.Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("%+v", g)
	}
	c, err := st.Create(ctx, mk(bob.ID, "key-que-0004", "ABCPF1234G"))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.CancelQueued(ctx, c.ID); !ok || err != nil {
		t.Fatal(err)
	}
	if _, err := st.Holidays(ctx); err != nil {
		t.Fatal("ipo_app nse_holidays SELECT:", err)
	}
}

func containsRef(refs []PendingRef, id string) bool {
	for _, r := range refs {
		if r.ID == id {
			return true
		}
	}
	return false
}
