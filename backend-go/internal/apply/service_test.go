package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

// --- nakli store (DB constraints jaisa) ---

type fakeStore struct {
	mu     sync.Mutex
	apps   map[string]*Application
	keys   map[string]string // user|key -> id
	pans   map[string][]byte
	ipos   map[string]IPORef
	events []string
	// ipoClosed: IPO band hue grace se zyada ho gaya (asli store me ipo_public.close_date).
	ipoClosed map[string]bool
	// eventHTTP: kind -> aakhri http_status column.
	eventHTTP map[string]int
	blobs     [][]byte
	enc       map[string][]byte
	seq       int64
	series    []string // IPO ki series ke bache number (asli store ka ipo_settings.series_next)
	// hol: nse_holidays (nil = table khaali). holErr: DB galti.
	hol    nsecal.Holidays
	holErr error
	// dueCalls: DueQueued kitni baar (batch).
	dueCalls int
}

func newFakeStore() *fakeStore {
	return &fakeStore{apps: map[string]*Application{}, enc: map[string][]byte{}, keys: map[string]string{}, pans: map[string][]byte{},
		ipos: map[string]IPORef{"11111111-1111-4111-8111-111111111111": {ID: "11111111-1111-4111-8111-111111111111", Symbol: "GUJVICTORY"}},
		hol:  nsecal.Holidays{}}
}

func (f *fakeStore) IPO(_ context.Context, id string) (*IPORef, error) {
	if r, ok := f.ipos[id]; ok {
		return &r, nil
	}
	return nil, ErrNotFound
}

func (f *fakeStore) copy(a *Application) *Application {
	c := *a
	c.Bids = append([]StoredBid(nil), a.Bids...)
	return &c
}

func (f *fakeStore) FindByKey(_ context.Context, user, key string) (*Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.keys[user+"|"+key]; ok {
		return f.copy(f.apps[id]), nil
	}
	return nil, nil
}

func active(a *Application) bool {
	return !a.DryRun && (a.Status == "pending" || a.Status == "submitted" || a.Status == "queued" || a.Status == "submitting")
}

func (f *fakeStore) Create(_ context.Context, n NewApplication) (*Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.keys[n.UserID+"|"+n.IdemKey]; ok {
		return nil, ErrDuplicateKey
	}
	for id, a := range f.apps {
		if active(a) && !n.DryRun && a.IPOID == n.IPOID && bytes.Equal(f.pans[id], n.PANHMAC) {
			return nil, ErrActiveExists
		}
	}
	num, fromSeries := "", n.Series && len(f.series) > 0
	if fromSeries {
		num, f.series = f.series[0], f.series[1:]
	} else {
		f.seq++
		var err error
		if num, err = applicationNumber(n.Prefix, f.seq); err != nil {
			return nil, err
		}
	}
	a := &Application{ID: n.ID, UserID: n.UserID, IPOID: n.IPOID, Symbol: n.Symbol, Number: num, CaCode: n.CaCode,
		Status: "pending", DryRun: n.DryRun, AmountPaise: n.AmountPaise, PANLast4: n.PANLast4, UPIMasked: n.UPIMasked,
		RequestHash: n.RequestHash, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if n.Queued {
		y, m, d := n.QueuedFor.In(eipo.IST).Date()
		qf := time.Date(y, m, d, 0, 0, 0, 0, time.UTC) // pgx date jaisa
		a.Status, a.QueuedFor = "queued", &qf
	}
	for _, b := range n.Bids {
		sb := StoredBid{No: int16(b.No), Quantity: b.Quantity, AtCutOff: b.AtCutOff, AmountPaise: b.AmountPaise,
			Remark: newRemark(num, fromSeries, b.No)}
		if !b.AtCutOff {
			p := b.PricePaise
			sb.PricePaise = &p
		}
		a.Bids = append(a.Bids, sb)
	}
	f.apps[n.ID], f.keys[n.UserID+"|"+n.IdemKey], f.pans[n.ID] = a, n.ID, n.PANHMAC
	f.blobs = append(f.blobs, n.InvestorEnc)
	f.enc[n.ID] = n.InvestorEnc
	ev, _ := json.Marshal(n.Event)
	kind := "application.created "
	if n.Queued {
		kind = "application.queued "
	}
	f.events = append(f.events, kind+string(ev))
	return f.copy(a), nil
}

func (f *fakeStore) SaveOutcome(_ context.Context, id string, o Outcome, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	a.Status, a.NSEStatus, a.NSEReason, a.NSECheckedAt = o.Status, o.NSEStatus, o.NSEReason, &at
	if o.DPVerStatus != nil {
		a.DPVerStatus = o.DPVerStatus
	}
	if o.UPIPaymentStatus != nil {
		a.UPIPaymentStatus = o.UPIPaymentStatus
	}
	if o.UPIAmtBlockedPaise != nil {
		a.UPIAmtBlockedPaise = o.UPIAmtBlockedPaise
	}
	if o.NSETimestamp != nil {
		a.NSETimestamp = o.NSETimestamp
	}
	for _, b := range o.Bids {
		for i := range a.Bids {
			if a.Bids[i].No == b.No {
				a.Bids[i].RefNo, a.Bids[i].Status = b.RefNo, b.Status
			}
		}
	}
	return nil
}

func (f *fakeStore) InvestorEnc(_ context.Context, user, id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a, ok := f.apps[id]; ok && a.UserID == user {
		return f.enc[id], nil
	}
	return nil, ErrNotFound
}

func (f *fakeStore) SetCancelRequested(_ context.Context, id string, at *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.apps[id].CancelRequestedAt = at
	return nil
}

func (f *fakeStore) SaveAllotment(_ context.Context, id string, qty, price *int64, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	if qty != nil {
		a.AllottedQuantity, a.AllotmentPaise = qty, price
	}
	a.AllotmentCheckedAt = &at
	return nil
}

func (f *fakeStore) PendingForReconcile(_ context.Context, now time.Time, limit int) ([]PendingRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var list []*Application
	for _, a := range f.apps {
		if !f.ipoClosed[a.IPOID] && reconcileDue(a.Status, a.DryRun, a.UPIPaymentStatus, sentOrCreated(a), a.NSECheckedAt, a.CancelRequestedAt, now) {
			list = append(list, a)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		// asli SQL: nse_checked_at nulls first, phir bhejne ka samay, phir id
		ci, cj := list[i].NSECheckedAt, list[j].NSECheckedAt
		if (ci == nil) != (cj == nil) {
			return ci == nil
		}
		if ci != nil && !ci.Equal(*cj) {
			return ci.Before(*cj)
		}
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.Before(list[j].CreatedAt)
		}
		return list[i].ID < list[j].ID
	})
	out := []PendingRef{}
	for _, a := range list {
		if len(out) == limit {
			break
		}
		out = append(out, PendingRef{ID: a.ID, UserID: a.UserID})
	}
	return out, nil
}

func (f *fakeStore) SavePayStatus(_ context.Context, id string, status int32, blocked *int64, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	a.UPIPaymentStatus, a.NSECheckedAt = &status, &at
	if blocked != nil {
		a.UPIAmtBlockedPaise = blocked
	}
	return nil
}

func (f *fakeStore) Touch(_ context.Context, id string, at time.Time) error {

	f.mu.Lock()
	defer f.mu.Unlock()
	f.apps[id].NSECheckedAt = &at
	return nil
}

func (f *fakeStore) Get(_ context.Context, user, id string) (*Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a, ok := f.apps[id]; ok && a.UserID == user {
		return f.copy(a), nil
	}
	return nil, ErrNotFound
}

func (f *fakeStore) List(_ context.Context, user string, _ int) ([]Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Application
	for _, a := range f.apps {
		if a.UserID == user {
			out = append(out, *f.copy(a))
		}
	}
	return out, nil
}

func (f *fakeStore) AddEvent(_ context.Context, _ string, kind string, hs int, p map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.Marshal(p)
	f.events = append(f.events, kind+" "+string(b))
	if f.eventHTTP == nil {
		f.eventHTTP = map[string]int{}
	}
	f.eventHTTP[kind] = hs
	return nil
}

// --- nakli NSE ---

type fakeNSE struct {
	adds    atomic.Int32
	fetches atomic.Int32
	addFn   func(*eipo.AddRequest) (*eipo.Transaction, error)
	fetchFn func() ([]eipo.Transaction, error)
	// fetchCtxFn: fetchFn jaisa, par ctx ke saath (background loop ke shutdown tests).
	fetchCtxFn func(ctx context.Context) ([]eipo.Transaction, error)
	allotFn    func() ([]eipo.Allotment, error)
	allots     atomic.Int32
	last       atomic.Pointer[eipo.AddRequest] // aakhri add (kai goroutine likh sakte hain)
	gate       chan struct{}
}

func (n *fakeNSE) AddTransaction(_ context.Context, r *eipo.AddRequest) (*eipo.Transaction, error) {
	n.adds.Add(1)
	n.last.Store(r)
	if n.gate != nil {
		<-n.gate
	}
	return n.addFn(r)
}

func (n *fakeNSE) FetchAllotment(context.Context, string, string) ([]eipo.Allotment, error) {
	n.allots.Add(1)
	if n.allotFn == nil {
		return nil, nil
	}
	return n.allotFn()
}

func (n *fakeNSE) FetchTransactions(ctx context.Context, _, _ string) ([]eipo.Transaction, error) {
	n.fetches.Add(1)
	if n.fetchCtxFn != nil {
		return n.fetchCtxFn(ctx)
	}

	if n.fetchFn == nil {
		return nil, eipo.ErrNoRecords // asli NSE jaisa: nahi mili
	}

	return n.fetchFn()
}

func success(r *eipo.AddRequest) (*eipo.Transaction, error) {
	t := &eipo.Transaction{ApplicationNumber: eipo.Text(r.ApplicationNumber), Status: "success", DPVerStatusFlag: "P", Timestamp: "09-12-2026 11:00:05"}
	for i, b := range r.Bids {
		if b.ActivityType == "cancel" {
			continue
		}
		t.Bids = append(t.Bids, eipo.Bid{Remark: eipo.Text(b.Remark), Status: "success",
			BidReferenceNumber: eipo.NewNumber(float64(2026120900000011 + i))})
	}
	return t, nil
}

type fileLike map[string]*eipo.IPOMaster

func (m fileLike) Get(_ context.Context, s string) (*eipo.IPOMaster, error) { return m[s], nil }

const ipoID = "11111111-1111-4111-8111-111111111111"

var (
	alice = auth.User{ID: "aaaaaaaa-0000-4000-8000-000000000001", Email: "alice@gmail.com"}
	bob   = auth.User{ID: "bbbbbbbb-0000-4000-8000-000000000002", Email: "bob@gmail.com"}
)

func newService(t *testing.T, nse *fakeNSE) (*Service, *fakeStore, *bytes.Buffer) {
	t.Helper()
	k, _ := NewKeys(testKey)
	st := newFakeStore()
	logs := &bytes.Buffer{}
	now := openTime
	return &Service{Store: st, NSE: nse, Masters: fileLike{"GUJVICTORY": master(t, gujJSON)}, Keys: k,
		Prefix: "KAS", MaxAmountPaise: 500000 * 100, Allowed: func(p string) bool { return p == alice.Email || p == bob.Email },
		Log: slog.New(slog.NewTextHandler(logs, nil)), Now: func() time.Time { return now }}, st, logs
}

// tickGet: ek reconcile tick (NSE fetch yahin hota hai), phir alice ka GET.
func tickGet(t *testing.T, s *Service, id string) *Application {
	t.Helper()
	if _, _, err := s.ReconcileTick(context.Background()); err != nil {
		t.Fatal(err)
	}
	a, err := s.Get(context.Background(), alice, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func body() ApplyBody {
	return ApplyBody{IPOID: ipoID, Bids: []BidInput{{Quantity: 98, AtCutOff: true}, {Quantity: 196, Price: price(150)}},
		Investor: goodInvestor()}
}

func apiCode(err error) string {
	var e *apierr.Error
	if errors.As(err, &e) {
		return e.Code()
	}
	return "?"
}

func TestSubmitSuccessSendsOnceAndMasks(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, logs := newService(t, nse)
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil {
		t.Fatal(err)
	}
	if r.App.Status != "submitted" || r.Replayed || nse.adds.Load() != 1 || r.App.CaCode != "RETAIL" {
		t.Fatalf("%+v adds=%d", r.App, nse.adds.Load())
	}
	if r.App.Number != "KAS0000000000001" || nse.last.Load().ApplicationNumber != r.App.Number || nse.last.Load().PAN.Reveal() != "ABCPE1234F" {
		t.Fatal("request")
	}
	if b := nse.last.Load().Bids; b[0].Price != "" || b[0].Amount != "14896" || b[1].Price != "150" || b[1].Remark != "b2" {
		t.Fatalf("bids %+v", b)
	}
	if *r.App.Bids[1].RefNo != 2026120900000012 {
		t.Fatal("ref")
	}
	v, _ := json.Marshal(View(r.App))
	all := string(v) + strings.Join(st.events, "\n") + logs.String() + string(bytes.Join(st.blobs, nil))
	for _, secret := range []string{"ABCPE1234F", "investor.name@okhdfc", "12345678", "IN301234", "Test Investor"} {
		if strings.Contains(all, secret) {
			t.Fatalf("%q leaked", secret)
		}
	}
	if !strings.Contains(string(v), `"pan_masked":"XXXXXX234F"`) || !strings.Contains(string(v), `"bid_reference_number":"2026120900000012"`) {
		t.Fatal(string(v))
	}
}

func TestSubmitIdempotency(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, _, _ := newService(t, nse)
	ctx := context.Background()
	first, _ := s.Submit(ctx, alice, "key-00000001", body())
	// Baad me window band ho jaaye tab bhi replay.
	s.Now = func() time.Time { return openTime.Add(72 * time.Hour) }
	again, err := s.Submit(ctx, alice, "key-00000001", body())
	if err != nil || !again.Replayed || again.App.ID != first.App.ID || nse.adds.Load() != 1 {
		t.Fatalf("%v %+v", err, again)
	}
	changed := body()
	changed.Bids[1].Quantity = 294
	if _, err := s.Submit(ctx, alice, "key-00000001", changed); apiCode(err) != "idempotency_key_reused" {
		t.Fatal(err)
	}
	if _, err := s.Submit(ctx, alice, "bad key", body()); apiCode(err) != "validation_error" {
		t.Fatal(err)
	}
}

func TestSubmitConcurrentSameKeyOneAdd(t *testing.T) {
	nse := &fakeNSE{addFn: success, gate: make(chan struct{})}
	s, _, _ := newService(t, nse)
	var wg sync.WaitGroup
	results := make([]*SubmitResult, 5)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], _ = s.Submit(context.Background(), alice, "key-00000009", body())
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(nse.gate)
	wg.Wait()
	if nse.adds.Load() != 1 {
		t.Fatalf("adds = %d", nse.adds.Load())
	}
	for _, r := range results {
		if r == nil || r.App.Number != "KAS0000000000001" {
			t.Fatal("all callers get the same application")
		}
	}
}

func TestSubmitUnknownOutcomeStaysPendingThenFetch(t *testing.T) {
	nse := &fakeNSE{addFn: func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Msg: "timeout", Kind: eipo.ErrUnknownOutcome}
	}}
	s, st, _ := newService(t, nse)
	r, err := s.Submit(context.Background(), alice, "key-00000002", body())
	if err != nil || r.App.Status != "pending" || nse.adds.Load() != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	// 10s baad: 30s ka gap nahi hua, fetch nahi.
	s.Now = func() time.Time { return openTime.Add(10 * time.Second) }
	if a := tickGet(t, s, r.App.ID); a.Status != "pending" || nse.fetches.Load() != 0 {
		t.Fatal("fetched too early")
	}
	nse.fetchFn = func() ([]eipo.Transaction, error) {
		t, _ := success(&eipo.AddRequest{ApplicationNumber: r.App.Number,
			Bids: []eipo.BidRequest{{Remark: "b1"}, {Remark: "b2"}}})
		return []eipo.Transaction{*t}, nil
	}
	// GET khud NSE fetch nahi karta: sirf reconciler.
	s.Now = func() time.Time { return openTime.Add(2 * time.Minute) }
	if a, _ := s.Get(context.Background(), alice, r.App.ID); a.Status != "pending" || nse.fetches.Load() != 0 {
		t.Fatal("GET ne NSE fetch kiya")
	}
	a := tickGet(t, s, r.App.ID)
	if a.Status != "submitted" || nse.fetches.Load() != 1 || nse.adds.Load() != 1 {
		t.Fatalf("%s fetches=%d adds=%d", a.Status, nse.fetches.Load(), nse.adds.Load())
	}
	if !strings.Contains(strings.Join(st.events, "\n"), "nse.add.unknown") {
		t.Fatal("event")
	}
}

func TestPendingNotFoundOnNSEFailsAfterTenMinutes(t *testing.T) {
	nse := &fakeNSE{addFn: func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Kind: eipo.ErrUnknownOutcome}
	}}
	s, st, _ := newService(t, nse)
	r, _ := s.Submit(context.Background(), alice, "key-00000003", body())
	st.apps[r.App.ID].CreatedAt = openTime
	s.Now = func() time.Time { return openTime.Add(5 * time.Minute) }
	if a := tickGet(t, s, r.App.ID); a.Status != "pending" {
		t.Fatal(a.Status)
	}
	s.Now = func() time.Time { return openTime.Add(11 * time.Minute) }
	if a := tickGet(t, s, r.App.ID); a.Status != "failed" {
		t.Fatal(a.Status)
	}
	// failed ke baad naya apply ho sakta hai.
	nse.addFn = success
	if r2, err := s.Submit(context.Background(), alice, "key-00000004", body()); err != nil || r2.App.Status != "submitted" {
		t.Fatal(err)
	}
}

func TestSubmitRejectedAndPartial(t *testing.T) {
	nse := &fakeNSE{addFn: func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Msg: "HTTP 403", Kind: eipo.ErrRejected}
	}}
	s, _, _ := newService(t, nse)
	r, _ := s.Submit(context.Background(), alice, "key-00000005", body())
	if r.App.Status != "failed" {
		t.Fatal(r.App.Status)
	}
	nse.addFn = func(req *eipo.AddRequest) (*eipo.Transaction, error) {
		t, _ := success(req)
		t.Status, t.Bids[1].Status, t.Reason = "failed", "failed", "Bid rejected for PAN ABCPE1234F"
		return t, nil
	}
	r, _ = s.Submit(context.Background(), alice, "key-00000006", body())
	if r.App.Status != "pending" || strings.Contains(*r.App.NSEReason, "ABCPE1234F") {
		t.Fatalf("%s %s", r.App.Status, *r.App.NSEReason)
	}
	nse.addFn = func(req *eipo.AddRequest) (*eipo.Transaction, error) {
		t, _ := success(req)
		t.Status, t.Bids[0].Status, t.Bids[1].Status = "failed", "failed", "failed"
		return t, nil
	}
	// pending wali active hai: 409.
	if _, err := s.Submit(context.Background(), alice, "key-00000007", body()); apiCode(err) != "application_exists" {
		t.Fatal(err)
	}
}

func TestSubmitActivePerPANAndAccess(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, _, _ := newService(t, nse)
	ctx := context.Background()
	r, _ := s.Submit(ctx, alice, "key-00000001", body())
	// Wahi user, parivaar ka doosra PAN, wahi IPO: chalega (ek PAN, ek IPO hi seema hai).
	if r2, err := s.Submit(ctx, alice, "key-00000009", bodyWithPAN("ABCPF1234G")); err != nil || r2.App.ID == r.App.ID {
		t.Fatalf("same user, other PAN: %#v", err)
	}
	if _, err := s.Submit(ctx, bob, "key-00000001", body()); apiCode(err) != "application_exists" {
		t.Fatal("same PAN, other user", err)
	}
	if _, err := s.Get(ctx, bob, r.App.ID); apiCode(err) != "not_found" {
		t.Fatal("other user's application visible")
	}
	if _, err := s.Submit(ctx, auth.User{ID: "x", Email: "x@gmail.com"}, "key-00000001", body()); apiCode(err) != "apply_disabled" {
		t.Fatal(err)
	}
	var off *Service
	if _, err := off.Submit(ctx, alice, "key-00000001", body()); apiCode(err) != "apply_disabled" {
		t.Fatal(err)
	}
	b := body()
	b.Investor.PAN = "bad"
	if _, err := s.Submit(ctx, alice, "key-00000011", b); apiCode(err) != "validation_error" || nse.adds.Load() != 2 {
		t.Fatal(err)
	}
	b = body()
	b.IPOID = "22222222-1111-4111-8111-111111111111"
	if _, err := s.Submit(ctx, alice, "key-00000012", b); apiCode(err) != "validation_error" {
		t.Fatal(err)
	}
}

func TestSubmitRateLimit(t *testing.T) {
	nse := &fakeNSE{addFn: func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Kind: eipo.ErrRejected}
	}}
	s, _, _ := newService(t, nse)
	for i := range perUserPerHour {
		if _, err := s.Submit(context.Background(), alice, "key-1"+strconv.Itoa(1000000+i), body()); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := s.Submit(context.Background(), alice, "key-20000000", body()); apiCode(err) != "rate_limited" {
		t.Fatal(err)
	}
}

func TestDryRunNeverCallsNSE(t *testing.T) {
	s, _, _ := newService(t, nil)
	s.NSE, s.DryRun = &DryRunNSE{Now: func() time.Time { return openTime }}, true
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || r.App.Status != "submitted" || !r.App.DryRun || r.App.Bids[0].RefNo == nil {
		t.Fatalf("%v %+v", err, r)
	}
	// Dry run row asli application ko nahi rokti, aur reconcile nahi hoti.
	s.Now = func() time.Time { return openTime.Add(time.Hour) }
	if a, _ := s.Get(context.Background(), alice, r.App.ID); a.NSECheckedAt == nil || a.Status != "submitted" {
		t.Fatal("dry run")
	}
	// Galat field (lambi remark jaisi) Check se pakdi jaati hai.
	if _, err := (&DryRunNSE{}).AddTransaction(context.Background(), &eipo.AddRequest{Symbol: "x"}); err == nil {
		t.Fatal("check skipped")
	}
}

// HTTP: auth (dev login), status codes, headers.
func TestHTTPEndpoints(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, _, _ := newService(t, nse)
	_, api := humatest.New(t)
	g := huma.NewGroup(api, "/api/v1")
	auth.Protect(api, g, func() *auth.Verifier { return nil }, &auth.DevLogin{Token: strings.Repeat("d", 40), User: alice})
	Register(g, func() *Service { return s })
	authz := "Authorization: Bearer " + strings.Repeat("d", 40)

	resp := api.Post("/api/v1/applications", authz, "Idempotency-Key: key-00000001", body())
	if resp.Code != http.StatusCreated || !strings.Contains(resp.Body.String(), `"status":"submitted"`) {
		t.Fatal(resp.Code, resp.Body.String())
	}
	resp = api.Post("/api/v1/applications", authz, "Idempotency-Key: key-00000001", body())
	if resp.Code != http.StatusOK || resp.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatal(resp.Code)
	}
	if resp := api.Post("/api/v1/applications", "Idempotency-Key: key-00000001", body()); resp.Code != 503 {
		t.Fatal("no token, no verifier:", resp.Code)
	}
	if resp := api.Post("/api/v1/applications", "Authorization: Bearer "+strings.Repeat("e", 40), "Idempotency-Key: key-00000001", body()); resp.Code != 503 {
		t.Fatal("wrong dev token must not log in:", resp.Code)
	}
	if resp := api.Get("/api/v1/applications", authz); resp.Code != 200 || !strings.Contains(resp.Body.String(), "KAS0000000000001") {
		t.Fatal(resp.Code)
	}
	if resp := api.Get("/api/v1/applications/"+ipoID, authz); resp.Code != 404 {
		t.Fatal(resp.Code)
	}
	b := body()
	b.Investor.PAN = "ABCCE1234F"
	resp = api.Post("/api/v1/applications", authz, "Idempotency-Key: key-00000002", b)
	if resp.Code != 422 || strings.Contains(resp.Body.String(), "ABCCE") {
		t.Fatal(resp.Code, resp.Body.String())
	}
}

func (f *fakeStore) Holidays(context.Context) (nsecal.Holidays, error) { return f.hol, f.holErr }

func (f *fakeStore) CancelQueued(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.apps[id]
	if a == nil || a.Status != "queued" {
		return false, nil
	}
	a.Status = "cancelled"
	f.events = append(f.events, "application.queue_cancelled")
	return true, nil
}
