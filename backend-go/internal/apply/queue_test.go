package apply

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

// --- fake store: queue methods (DB ki shartein atomic, f.mu ke andar) ---

func sentOrCreated(a *Application) time.Time {
	if a.SentAt != nil {
		return *a.SentAt
	}
	return a.CreatedAt
}

func dayKey(t *time.Time) string { return t.Format("2006-01-02") }

func (f *fakeStore) DueQueued(_ context.Context, day time.Time, after QueueCursor, limit int) ([]QueuedRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var list []*Application
	for _, a := range f.apps {
		if a.Status == "queued" && dayKey(a.QueuedFor) <= nsecal.Key(day) {
			if after.ID == "" || a.CreatedAt.After(after.CreatedAt) || (a.CreatedAt.Equal(after.CreatedAt) && a.ID > after.ID) {
				list = append(list, a)
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.Before(list[j].CreatedAt)
		}
		return list[i].ID < list[j].ID
	})
	out := []QueuedRef{}
	for _, a := range list {
		if len(out) == limit {
			break
		}
		out = append(out, QueuedRef{ID: a.ID, UserID: a.UserID, CreatedAt: a.CreatedAt})
	}
	f.dueCalls++
	return out, nil
}

func (f *fakeStore) CountDueQueued(_ context.Context, day time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.apps {
		if a.Status == "queued" && dayKey(a.QueuedFor) <= nsecal.Key(day) {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) ClaimQueued(_ context.Context, id string, at time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	if a == nil || a.Status != "queued" {
		return false, nil
	}
	a.Status, a.SentAt = "submitting", &at
	return true, nil
}

func (f *fakeStore) FailQueued(_ context.Context, id, code string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	if a == nil || (a.Status != "queued" && a.Status != "submitting") {
		return false, nil
	}
	a.Status, a.FailCode = "failed", &code
	f.events = append(f.events, "queue.failed "+code)
	return true, nil
}

func (f *fakeStore) Requeue(_ context.Context, id string, day time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a := f.apps[id]; a != nil && a.Status == "queued" {
		y, m, d := day.In(eipo.IST).Date()
		qf := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		a.QueuedFor = &qf
	}
	return nil
}

func (f *fakeStore) MarkPending(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a := f.apps[id]; a != nil && a.Status == "submitting" {
		a.Status = "pending"
	}
	return nil
}

func (f *fakeStore) SweepSubmitting(_ context.Context, before time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.apps {
		if a.Status == "submitting" && a.SentAt != nil && a.SentAt.Before(before) {
			a.Status = "pending"
			n++
		}
	}
	return n, nil
}

// --- helpers ---

// queueOne: 8 Dec (bidding se pehle) queued application banao; Now phir tick ke samay par.
func queued(t *testing.T, s *Service, u auth.User, key string, b ApplyBody) *Application {
	t.Helper()
	prev := s.Now
	tm := istAt("2026-12-08 12:00")
	s.Now = func() time.Time { return tm }
	r, err := s.Submit(context.Background(), u, key, b)
	s.Now = prev
	if err != nil || r.App.Status != "queued" {
		t.Fatal(err)
	}
	return r.App
}

func setNow(s *Service, v string) {
	tm := istAt(v)
	s.Now = func() time.Time { return tm }
}

// --- tests ---

func TestQueueTickWaitsForStartPlusOneMinute(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	for _, now := range []string{"2026-12-08 23:00", "2026-12-09 09:00", "2026-12-09 10:00"} {
		setNow(s, now)
		qs, err := s.QueueTick(context.Background())
		if err != nil || nse.adds.Load() != 0 || st.apps[app.ID].Status != "queued" || qs.Sent != 0 {
			t.Fatalf("%s: %v %+v", now, err, qs)
		}
	}
	setNow(s, "2026-12-09 10:01")
	qs, err := s.QueueTick(context.Background())
	if err != nil || qs.Sent != 1 || qs.Remaining != 0 || nse.adds.Load() != 1 {
		t.Fatalf("%v %+v", err, qs)
	}
	a := st.apps[app.ID]
	if a.Status != "submitted" || a.SentAt == nil || nse.last.Load().ApplicationNumber != app.Number || nse.last.Load().PAN.Reveal() != "ABCPE1234F" {
		t.Fatalf("%+v", a)
	}
	// Dobara tick: kuch nahi.
	if qs, _ := s.QueueTick(context.Background()); qs.Sent != 0 || nse.adds.Load() != 1 {
		t.Fatal("sent twice")
	}
}

// 250 queued, batch 100: ek tick me sab, har ek ka add theek ek baar.
func TestQueueTick250InOneTick(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	s.QueueBatch = 100
	s.Allowed = func(string) bool { return true }
	var mu sync.Mutex
	perNumber := map[string]int{}
	nse.addFn = func(r *eipo.AddRequest) (*eipo.Transaction, error) {
		mu.Lock()
		perNumber[r.ApplicationNumber]++
		mu.Unlock()
		return success(r)
	}
	for i := 0; i < 250; i++ {
		u := auth.User{ID: fmt.Sprintf("cccccccc-0000-4000-8000-%012d", i), Email: "u@gmail.com"}
		b := bodyWithPAN(fmt.Sprintf("ABCPE%04dF", i))
		queued(t, s, u, fmt.Sprintf("key-%08d", i), b)
	}
	setNow(s, "2026-12-09 10:05")
	qs, err := s.QueueTick(context.Background())
	if err != nil || qs.Sent != 250 || qs.Failed != 0 || qs.Remaining != 0 {
		t.Fatalf("%v %+v", err, qs)
	}
	if nse.adds.Load() != 250 || len(perNumber) != 250 {
		t.Fatalf("adds %d numbers %d", nse.adds.Load(), len(perNumber))
	}
	for n, c := range perNumber {
		if c != 1 {
			t.Fatalf("%s sent %d times", n, c)
		}
	}
	if st.dueCalls < 3 {
		t.Fatalf("batches %d", st.dueCalls)
	}
	for _, a := range st.apps {
		if a.Status != "submitted" {
			t.Fatal(a.Status)
		}
	}
}

// Do API instance (do Service, ek DB): claim se ek application ek hi baar.
func TestQueueClaimOnce(t *testing.T) {
	s1, st, nse := queueService(t, "2026-12-08 12:00")
	s1.Allowed = func(string) bool { return true }
	for i := 0; i < 40; i++ {
		u := auth.User{ID: fmt.Sprintf("dddddddd-0000-4000-8000-%012d", i), Email: "u@gmail.com"}
		queued(t, s1, u, fmt.Sprintf("key-%08d", i), bodyWithPAN(fmt.Sprintf("ABCPE%04dF", i)))
	}
	s2 := &Service{Store: st, NSE: nse, Masters: s1.Masters, Keys: s1.Keys, Prefix: "KAS",
		MaxAmountPaise: s1.MaxAmountPaise, QueueEnabled: true, QueueBatch: 7}
	s1.QueueBatch = 5
	setNow(s1, "2026-12-09 10:05")
	s2.Now = s1.Now
	var wg sync.WaitGroup
	for _, s := range []*Service{s1, s2, s1, s2} {
		wg.Add(1)
		go func(s *Service) {
			defer wg.Done()
			if _, err := s.QueueTick(context.Background()); err != nil {
				t.Error(err)
			}
		}(s)
	}
	wg.Wait()
	if nse.adds.Load() != 40 {
		t.Fatalf("adds %d, want 40", nse.adds.Load())
	}
}

// Ek hi Service me doosra tick chalte tick ke beech shuru nahi hota.
func TestQueueTickBusy(t *testing.T) {
	s, _, nse := queueService(t, "2026-12-08 12:00")
	queued(t, s, alice, "key-00000001", body())
	setNow(s, "2026-12-09 10:05")
	nse.gate = make(chan struct{})
	done := make(chan QueueStats)
	go func() { qs, _ := s.QueueTick(context.Background()); done <- qs }()
	for nse.adds.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	if qs, _ := s.QueueTick(context.Background()); !qs.Busy {
		t.Fatal("second tick ran")
	}
	close(nse.gate)
	if qs := <-done; qs.Sent != 1 {
		t.Fatalf("%+v", qs)
	}
}

// Taaza ipomaster me price band badla: failed + price_band_changed, NSE nahi.
func TestQueuePriceBandChangedFails(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body()) // cut-off 98 + 196 @150
	m := master(t, gujJSON)
	m.MinPrice, m.MaxPrice, m.CutoffPrice = eipo.NewNumber(140), eipo.NewNumber(148), eipo.NewNumber(148)
	s.Masters = fileLike{"GUJVICTORY": m}
	setNow(s, "2026-12-09 10:05")
	qs, err := s.QueueTick(context.Background())
	if err != nil || qs.Failed != 1 || nse.adds.Load() != 0 {
		t.Fatalf("%v %+v", err, qs)
	}
	a := st.apps[app.ID]
	if a.Status != "failed" || a.FailCode == nil || *a.FailCode != "price_band_changed" || *View(a).FailCode != "price_band_changed" {
		t.Fatalf("%+v", a)
	}

	// Sirf cut-off price badla (band ke andar): amount badla = bhi fail.
	s2, st2, nse2 := queueService(t, "2026-12-08 12:00")
	b := body()
	b.Bids = []BidInput{{Quantity: 98, AtCutOff: true}}
	app2 := queued(t, s2, alice, "key-00000001", b)
	m2 := master(t, gujJSON)
	m2.CutoffPrice = eipo.NewNumber(151)
	s2.Masters = fileLike{"GUJVICTORY": m2}
	setNow(s2, "2026-12-09 10:05")
	if qs, _ := s2.QueueTick(context.Background()); qs.Failed != 1 || nse2.adds.Load() != 0 || *st2.apps[app2.ID].FailCode != "price_band_changed" {
		t.Fatalf("%+v", qs)
	}
}

func TestQueueIPOGoneFromNSE(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	s.Masters = fileLike{}
	setNow(s, "2026-12-09 10:05")
	if qs, _ := s.QueueTick(context.Background()); qs.Failed != 1 || nse.adds.Load() != 0 || *st.apps[app.ID].FailCode != "ipo_not_on_nse" {
		t.Fatal(qs)
	}
}

// Server poora din band raha (10 Dec ki queue, 11 ko shaam): aakhri din bhi nikal gaya = failed;
// beech ka din = agle din ke liye requeue.
func TestQueueMissedDay(t *testing.T) {
	s, st, _ := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	setNow(s, "2026-12-09 18:00")
	if qs, _ := s.QueueTick(context.Background()); qs.Waiting != 1 || dayKey(st.apps[app.ID].QueuedFor) != "2026-12-10" {
		t.Fatalf("%+v %s", qs, dayKey(st.apps[app.ID].QueuedFor))
	}
	setNow(s, "2026-12-11 18:00")
	if qs, _ := s.QueueTick(context.Background()); qs.Failed != 1 || *st.apps[app.ID].FailCode != "bidding_closed" {
		t.Fatal(qs)
	}
}

func TestQueueNoSendOnHoliday(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	st.hol = nsecal.Holidays{"2026-12-09": true}
	s.hol = nil // cache
	setNow(s, "2026-12-09 11:00")
	if _, err := s.QueueTick(context.Background()); err != nil || nse.adds.Load() != 0 || st.apps[app.ID].Status != "queued" {
		t.Fatal(err)
	}
}

// NSE ka jawab pakka nahi: submitting -> pending (reconcile dekhega, sent_at se).
func TestQueueUnknownOutcomeIsPending(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	nse.addFn = func(*eipo.AddRequest) (*eipo.Transaction, error) { return nil, errors.New("timeout") }
	setNow(s, "2026-12-09 10:05")
	if qs, _ := s.QueueTick(context.Background()); qs.Sent != 1 {
		t.Fatal(qs)
	}
	a := st.apps[app.ID]
	if a.Status != "pending" || a.SentAt == nil || !a.SentAt.Equal(istAt("2026-12-09 10:05")) {
		t.Fatalf("%+v", a)
	}
	// Reconcile ki 10 min wali seema sent_at se (created_at kal ka hai): 5 min baad failed nahi.
	nse.fetchFn = nil
	setNow(s, "2026-12-09 10:10")
	s.reconcile(context.Background(), a)
	if st.apps[app.ID].Status != "pending" {
		t.Fatal("failed too early (created_at used)")
	}
	refs, _ := st.PendingForReconcile(context.Background(), istAt("2026-12-09 10:00"), 50)
	if len(refs) != 1 {
		t.Fatal("background reconcile must see it (sent_at)")
	}
}

func TestQueueSweepsStuckSubmitting(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	app := queued(t, s, alice, "key-00000001", body())
	sent := istAt("2026-12-09 10:02")
	st.apps[app.ID].Status, st.apps[app.ID].SentAt = "submitting", &sent // sender beech me ruka
	setNow(s, "2026-12-09 10:08")
	qs, _ := s.QueueTick(context.Background())
	if qs.Swept != 1 || st.apps[app.ID].Status != "pending" || nse.adds.Load() != 0 {
		t.Fatalf("%+v", qs)
	}
}

func TestQueueDryRun(t *testing.T) {
	s, st, _ := queueService(t, "2026-12-08 12:00")
	s.DryRun, s.NSE = true, &DryRunNSE{}
	app := queued(t, s, alice, "key-00000001", body())
	setNow(s, "2026-12-09 10:05")
	if qs, err := s.QueueTick(context.Background()); err != nil || qs.Sent != 1 {
		t.Fatal(err, qs)
	}
	a := st.apps[app.ID]
	if a.Status != "submitted" || !a.DryRun || !strings.Contains(*a.NSEReason, "DRY RUN") {
		t.Fatalf("%+v", a)
	}
}

// Tick ki samay-seema: context khatam = bachi hui agli tick me.
func TestQueueTickMax(t *testing.T) {
	s, st, nse := queueService(t, "2026-12-08 12:00")
	s.Allowed = func(string) bool { return true }
	for i := 0; i < 3; i++ {
		u := auth.User{ID: fmt.Sprintf("eeeeeeee-0000-4000-8000-%012d", i), Email: "u@gmail.com"}
		queued(t, s, u, fmt.Sprintf("key-%08d", i), bodyWithPAN(fmt.Sprintf("ABCPE%04dF", i)))
	}
	setNow(s, "2026-12-09 10:05")
	s.QueueTickMax = 50 * time.Millisecond
	nse.addFn = func(r *eipo.AddRequest) (*eipo.Transaction, error) {
		time.Sleep(80 * time.Millisecond)
		return success(r)
	}
	qs, _ := s.QueueTick(context.Background())
	if qs.Sent != 1 || qs.Remaining != 2 {
		t.Fatalf("%+v", qs)
	}
	s.QueueTickMax = time.Minute
	if qs, _ := s.QueueTick(context.Background()); qs.Sent != 2 || qs.Remaining != 0 || nse.adds.Load() != 3 {
		t.Fatalf("%+v", qs)
	}
	_ = st
}
