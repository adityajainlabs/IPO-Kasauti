package apply

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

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
