package apply

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

func submitted(t *testing.T, nse *fakeNSE) (*Service, *fakeStore, *Application) {
	t.Helper()
	s, st, _ := newService(t, nse)
	s.CancelEnabled = true
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || r.App.Status != "submitted" {
		t.Fatal(err)
	}
	return s, st, r.App
}

func TestCancelDisabledByDefault(t *testing.T) {
	s, _, app := submitted(t, &fakeNSE{addFn: success})
	s.CancelEnabled = false
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "cancel_disabled" {
		t.Fatal(err)
	}
}

func TestCancelSuccessSendsOnce(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, app := submitted(t, nse)
	r, err := s.Cancel(context.Background(), alice, app.ID)
	if err != nil || r.Pending || r.App.Status != "cancelled" || nse.adds.Load() != 2 {
		t.Fatalf("%v %+v adds=%d", err, r, nse.adds.Load())
	}
	req := nse.last.Load()
	if req.Timestamp != "09-12-2026 11:00:05" || req.ApplicationNumber != app.Number || req.PAN.Reveal() != "ABCPE1234F" ||
		req.ClientBenID.Reveal() != "12345678" || len(req.Bids) != 2 {
		t.Fatalf("%+v", req)
	}
	for i, b := range req.Bids {
		if b.ActivityType != "cancel" || b.BidReferenceNumber != 2026120900000011+int64(i) {
			t.Fatalf("bid %d %+v", i, b)
		}
	}
	if req.Bids[0].Price != "" || req.Bids[1].Price != "150" {
		t.Fatal("price")
	}
	// Dobara: kuch nahi bhejta.
	if r, err := s.Cancel(context.Background(), alice, app.ID); err != nil || r.App.Status != "cancelled" || nse.adds.Load() != 2 {
		t.Fatal("second cancel sent again")
	}
	ev := strings.Join(st.events, "\n")
	if !strings.Contains(ev, "nse.cancel.response") {
		t.Fatal("event")
	}
	// Cancel ke baad ek hi verify fetch, uska event; investor values event me nahi.
	if nse.fetches.Load() != 1 || !strings.Contains(ev, `nse.cancel.verify {"no_records":true}`) {
		t.Fatalf("verify: fetches=%d\n%s", nse.fetches.Load(), ev)
	}
	if strings.Contains(ev, "ABCPE1234F") || strings.Contains(ev, "12345678") {
		t.Fatal("PII event me")
	}
	// Cancelled ke baad naya apply ho sakta hai.
	if _, err := s.Submit(context.Background(), alice, "key-00000002", body()); err != nil {
		t.Fatal(err)
	}
}

func TestCancelRejectedKeepsApplication(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, app := submitted(t, nse)
	nse.addFn = func(r *eipo.AddRequest) (*eipo.Transaction, error) {
		return &eipo.Transaction{Status: "failed", ReasonCode: eipo.NewNumber(91), Reason: "Market timings over"}, nil
	}
	_, err := s.Cancel(context.Background(), alice, app.ID)
	if apiCode(err) != "cancel_rejected" || !strings.Contains(err.Error(), "Market timings over") {
		t.Fatal(err)
	}
	a := st.apps[app.ID]
	if a.Status != "submitted" || a.CancelRequestedAt != nil {
		t.Fatalf("%s %v", a.Status, a.CancelRequestedAt)
	}
	// Jawab me hamari bid ab bhi success = cancel nahi hua.
	nse.addFn = func(r *eipo.AddRequest) (*eipo.Transaction, error) {
		return &eipo.Transaction{Status: "success", Bids: []eipo.Bid{{Status: "success", ActivityType: "new",
			BidReferenceNumber: eipo.NewNumber(2026120900000011)}}}, nil
	}
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "cancel_rejected" {
		t.Fatal(err)
	}
	// Application "success" par hamari bid "failed": cancel nahi hua, bid ka reason dikhe.
	nse.addFn = func(r *eipo.AddRequest) (*eipo.Transaction, error) {
		return &eipo.Transaction{Status: "success", Bids: []eipo.Bid{{Status: "failed", ActivityType: "cancel",
			BidReferenceNumber: eipo.NewNumber(2026120900000011), ReasonCode: eipo.NewNumber(26),
			Reason: "Cancellation of bid not allowed for issue GUJVICTORY"}}}, nil
	}
	_, err = s.Cancel(context.Background(), alice, app.ID)
	if apiCode(err) != "cancel_rejected" || !strings.Contains(err.Error(), "Cancellation of bid not allowed") ||
		st.apps[app.ID].Status != "submitted" || st.apps[app.ID].CancelRequestedAt != nil {
		t.Fatal(err)
	}
	if nse.fetches.Load() != 0 { // mana hone par verify fetch nahi
		t.Fatal("fetch after refused cancel")
	}
	nse.addFn = func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Kind: eipo.ErrRejected}
	}
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "cancel_not_sent" || st.apps[app.ID].CancelRequestedAt != nil {
		t.Fatal(err)
	}
}

func TestCancelUnknownThenFetchConfirms(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, app := submitted(t, nse)
	nse.addFn = func(*eipo.AddRequest) (*eipo.Transaction, error) {
		return nil, &eipo.Error{Op: "add", Kind: eipo.ErrUnknownOutcome}
	}
	r, err := s.Cancel(context.Background(), alice, app.ID)
	if err != nil || !r.Pending || r.App.Status != "submitted" || r.App.CancelRequestedAt == nil || nse.adds.Load() != 2 {
		t.Fatalf("%v %+v", err, r)
	}
	// NSE par ab koi bid nahi bachi.
	nse.fetchFn = func() ([]eipo.Transaction, error) {
		return []eipo.Transaction{{ApplicationNumber: eipo.Text(app.Number), Status: "success"}}, nil
	}
	s.Now = func() time.Time { return openTime.Add(time.Minute) }
	r, err = s.Cancel(context.Background(), alice, app.ID)
	if err != nil || r.Pending || r.App.Status != "cancelled" || nse.adds.Load() != 2 || nse.fetches.Load() != 1 {
		t.Fatalf("%v %+v adds=%d", err, r, nse.adds.Load())
	}
	_ = st
}

func TestCancelRules(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, app := submitted(t, nse)
	if _, err := s.Cancel(context.Background(), bob, app.ID); apiCode(err) != "not_found" {
		t.Fatal("other user", err)
	}
	s.Now = func() time.Time { return openTime.Add(72 * time.Hour) }
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "validation_error" {
		t.Fatal("window", err)
	}
	s.Now = func() time.Time { return openTime }
	st.apps[app.ID].Status = "pending"
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "cannot_cancel" {
		t.Fatal(err)
	}
	st.apps[app.ID].Status, st.apps[app.ID].NSETimestamp = "submitted", nil
	if _, err := s.Cancel(context.Background(), alice, app.ID); apiCode(err) != "cannot_cancel" || nse.adds.Load() != 1 {
		t.Fatal(err)
	}
}

func TestCancelDryRun(t *testing.T) {
	s, _, _ := newService(t, nil)
	s.NSE, s.DryRun, s.CancelEnabled = &DryRunNSE{Now: func() time.Time { return openTime }}, true, true
	r, _ := s.Submit(context.Background(), alice, "key-00000001", body())
	c, err := s.Cancel(context.Background(), alice, r.App.ID)
	if err != nil || c.App.Status != "cancelled" || !c.App.DryRun {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestHTTPCancel(t *testing.T) {
	s, _, app := submitted(t, &fakeNSE{addFn: success})
	_, api := humatest.New(t)
	g := huma.NewGroup(api, "/api/v1")
	auth.Protect(api, g, func() *auth.Verifier { return nil }, &auth.DevLogin{Token: strings.Repeat("d", 40), User: alice})
	RegisterCancel(g, func() *Service { return s })
	authz := "Authorization: Bearer " + strings.Repeat("d", 40)
	resp := api.Post("/api/v1/applications/"+app.ID+"/cancel", authz)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"status":"cancelled"`) {
		t.Fatal(resp.Code, resp.Body.String())
	}
	if resp := api.Post("/api/v1/applications/"+ipoID+"/cancel", authz); resp.Code != 404 {
		t.Fatal(resp.Code)
	}
}

// Admin refresh: GET NSE nahi chhoota, RefreshFor turant fetch karta hai.
func TestRefreshForFetchesNow(t *testing.T) {
	nse := &fakeNSE{}
	s, st, _ := newService(t, nse)
	a := pendingApp(st, 1, 5*time.Minute, func(a *Application) { a.Status = "submitted" })
	nse.fetchFn = func() ([]eipo.Transaction, error) {
		return []eipo.Transaction{{ApplicationNumber: eipo.Text(a.Number), Status: "success", DPVerStatusFlag: "S"}}, nil
	}
	if err := s.RefreshFor(context.Background(), alice.ID, a.ID); err != nil || nse.fetches.Load() != 1 {
		t.Fatal(err, nse.fetches.Load())
	}
	if got := st.apps[a.ID]; got.Status != "submitted" || got.DPVerStatus == nil || *got.DPVerStatus != "S" {
		t.Fatalf("%+v", got)
	}
}

// NSE par cancel hui application: reconciler har 20 min UPI haal dekhta hai jab tak block chhoote
// (110) ya 2 din beet jaayein. Status "cancelled" hi rehta hai; API me payment_state "released".
func TestCancelledWatchedUntilReleased(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, app := submitted(t, nse)
	flag := int32(100)
	tx := func() ([]eipo.Transaction, error) {
		return []eipo.Transaction{{ApplicationNumber: eipo.Text(app.Number), Status: "success",
			UPIPaymentStatusFlag: eipo.NewNumber(float64(flag)), UPIAmtBlocked: eipo.NewNumber(0),
			Bids: []eipo.Bid{{ActivityType: "cancel", Status: "success", BidReferenceNumber: eipo.NewNumber(2026120900000011)}}}}, nil
	}
	nse.fetchFn = tx
	if r, err := s.Cancel(context.Background(), alice, app.ID); err != nil || r.App.Status != "cancelled" {
		t.Fatal(err)
	}
	base := nse.fetches.Load() // cancel ke baad ka verify fetch
	at := func(d time.Duration) *Application {
		t.Helper()
		s.Now = func() time.Time { return openTime.Add(d) }
		if _, _, err := s.ReconcileTick(context.Background()); err != nil {
			t.Fatal(err)
		}
		a, err := s.Get(context.Background(), alice, app.ID)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	state := func(a *Application) string {
		if v := View(a); v.NSE.PaymentState != nil {
			return *v.NSE.PaymentState
		}
		return ""
	}
	// 10 min: abhi baari nahi. 20 min: fetch, 100 (blocked). 30 min: baari nahi.
	if a := at(10 * time.Minute); nse.fetches.Load() != base || a.Status != "cancelled" {
		t.Fatalf("10m: fetches %d", nse.fetches.Load()-base)
	}
	if a := at(20 * time.Minute); nse.fetches.Load() != base+1 || state(a) != PayBlocked || a.Status != "cancelled" {
		t.Fatalf("20m: fetches %d state %q", nse.fetches.Load()-base, state(a))
	}
	if at(30 * time.Minute); nse.fetches.Load() != base+1 {
		t.Fatal("30m: har 20 min se zyada fetch")
	}
	// 40 min: NSE 110 deta hai -> released, status cancelled, bids waise hi; uske baad fetch band.
	flag = 110
	a := at(40 * time.Minute)
	if nse.fetches.Load() != base+2 || state(a) != PayReleased || a.Status != "cancelled" {
		t.Fatalf("40m: fetches %d state %q status %s", nse.fetches.Load()-base, state(a), a.Status)
	}
	if at(3 * time.Hour); nse.fetches.Load() != base+2 {
		t.Fatal("released ke baad bhi fetch")
	}

	// 2 din ki seema: 110 kabhi na aaye to 48h ke baad fetch band.
	st.mu.Lock()
	blocked := int32(100)
	st.apps[app.ID].UPIPaymentStatus = &blocked
	st.mu.Unlock()
	flag = 100
	if at(47 * time.Hour); nse.fetches.Load() != base+3 {
		t.Fatal("47h: fetch hona tha")
	}
	if at(49 * time.Hour); nse.fetches.Load() != base+3 {
		t.Fatal("49h: 2 din ke baad fetch")
	}
}

// releaseDue ke niyam: queue me cancel (NSE nahi gayi), mandate fail, dry run = kabhi nahi.
func TestReleaseDueRules(t *testing.T) {
	now := openTime.Add(time.Hour)
	req, old := openTime, openTime.Add(-30*time.Minute)
	p := func(v int32) *int32 { return &v }
	for name, c := range map[string]struct {
		dry  bool
		upi  *int32
		req  *time.Time
		want bool
	}{
		"blocked":         {false, p(100), &req, true},
		"mandate pending": {false, nil, &req, true},
		"released":        {false, p(110), &req, false},
		"mandate failed":  {false, p(31), &req, false},
		"queue cancel":    {false, p(100), nil, false},
		"dry run":         {true, p(100), &req, false},
	} {
		if got := reconcileDue("cancelled", c.dry, c.upi, openTime, &old, c.req, now); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	recent := now.Add(-5 * time.Minute)
	if reconcileDue("cancelled", false, p(100), openTime, &recent, &req, now) {
		t.Error("5 min pehle dekha tha: abhi nahi")
	}
}

// CANCEL_ONLY_SIMPLE: sirf ek cut-off bid wali application NSE par cancel hoti hai; baaki par
// 422 aur NSE ko kuch nahi jaata.
func TestCancelOnlySimple(t *testing.T) {
	one := func(b BidInput) ApplyBody { x := body(); x.Bids = []BidInput{b}; return x }
	for name, tc := range map[string]struct {
		body ApplyBody
		ok   bool
	}{
		"ek cut-off bid":      {one(BidInput{Quantity: 98, AtCutOff: true}), true},
		"ek limit bid":        {one(BidInput{Quantity: 98, Price: price(150)}), false},
		"do bids (cut-off+1)": {body(), false},
	} {
		t.Run(name, func(t *testing.T) {
			nse := &fakeNSE{addFn: success}
			s, _, _ := newService(t, nse)
			s.CancelEnabled, s.CancelOnlySimple = true, true
			r, err := s.Submit(context.Background(), alice, "key-00000001", tc.body)
			if err != nil || r.App.Status != "submitted" {
				t.Fatalf("submit: %v", err)
			}
			c, err := s.Cancel(context.Background(), alice, r.App.ID)
			if tc.ok {
				if err != nil || c.App.Status != "cancelled" || nse.adds.Load() != 2 {
					t.Fatalf("%v adds=%d", err, nse.adds.Load())
				}
				return
			}
			var e *apierr.Error
			if !errors.As(err, &e) || e.GetStatus() != http.StatusUnprocessableEntity || e.Code() != "cancel_not_supported" ||
				!strings.Contains(e.Error(), "broker se sampark karein") {
				t.Fatalf("%v", err)
			}
			if nse.adds.Load() != 1 {
				t.Fatalf("NSE ko cancel gaya: adds=%d", nse.adds.Load())
			}
			// Application jaisi thi waisi: dobara bhi wahi jawab.
			if _, err := s.Cancel(context.Background(), alice, r.App.ID); apiCode(err) != "cancel_not_supported" {
				t.Fatal(err)
			}
		})
	}
}

// Queue wali application (NSE ko gayi hi nahi) par guard nahi lagta.
func TestCancelOnlySimpleOffKeepsOldRule(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, _, app := submitted(t, nse) // do bids
	s.CancelOnlySimple = false
	if r, err := s.Cancel(context.Background(), alice, app.ID); err != nil || r.App.Status != "cancelled" {
		t.Fatal(err)
	}
}
