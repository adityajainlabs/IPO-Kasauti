package apply

import (
	"context"
	"fmt"

	"sync/atomic"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// pendingApp: seedha fake store me ek pending application (created = openTime + age).
func pendingApp(st *fakeStore, n int, age time.Duration, mod func(*Application)) *Application {
	st.mu.Lock()
	defer st.mu.Unlock()
	a := &Application{ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", n), UserID: alice.ID, Symbol: "GUJVICTORY",
		Number: fmt.Sprintf("KAS%013d", n), Status: "pending", CreatedAt: openTime.Add(-age)}
	if mod != nil {
		mod(a)
	}
	st.apps[a.ID] = a
	return a
}

func status(st *fakeStore, id string) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.apps[id].Status
}

func TestReconcileTickBatchAndOrder(t *testing.T) {
	nse := &fakeNSE{} // default fetch = No Records Found
	s, st, _ := newService(t, nse)
	// 60 pending, 14m..(14m-59s) purani; sab 10 min se upar: No Records = failed.
	for i := 0; i < 60; i++ {
		pendingApp(st, i, 14*time.Minute-time.Duration(i)*time.Second, nil)
	}
	old := pendingApp(st, 100, 16*time.Minute, nil)                                      // 15 min se purani: ab bhi dekhi jaati hai, sabse pehle
	dry := pendingApp(st, 101, 12*time.Minute, func(a *Application) { a.DryRun = true }) // dry run
	sub := pendingApp(st, 102, 12*time.Minute, func(a *Application) { a.Status = "submitted" })
	checked, settled, err := s.ReconcileTick(context.Background())
	if err != nil || checked != ReconcileBatch || settled != ReconcileBatch || nse.fetches.Load() != ReconcileBatch {
		t.Fatalf("checked %d settled %d fetches %d err %v", checked, settled, nse.fetches.Load(), err)
	}
	// Purani pehle: old + 0..48 failed, 49..59 agle tick ke liye pending.
	id := func(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
	if status(st, old.ID) != "failed" || status(st, id(48)) != "failed" || status(st, id(49)) != "pending" {
		t.Fatal("order")
	}
	if status(st, dry.ID) != "pending" || status(st, sub.ID) != "submitted" {
		t.Fatal("dry run / submitted touched")
	}
}

// Zaroori niyam: "failed" SIRF saaf "No Records Found" par. Baaki har galti = pending.
func TestReconcileFailedOnlyOnNoRecords(t *testing.T) {
	cases := map[string]func() ([]eipo.Transaction, error){
		"network": func() ([]eipo.Transaction, error) { return nil, &eipo.Error{Op: "fetch", Msg: "network"} },
		"timeout": func() ([]eipo.Transaction, error) { return nil, context.DeadlineExceeded },
		"5xx":     func() ([]eipo.Transaction, error) { return nil, &eipo.Error{Op: "fetch", Msg: "HTTP 502"} },
		"429": func() ([]eipo.Transaction, error) {
			return nil, &eipo.Error{Op: "fetch", Msg: "HTTP 429", Kind: eipo.ErrRateLimited}
		},
		"login": func() ([]eipo.Transaction, error) {
			return nil, &eipo.Error{Op: "login", Msg: "failed", Kind: eipo.ErrAuth}
		},
		"not json": func() ([]eipo.Transaction, error) {
			return nil, &eipo.Error{Op: "fetch", Msg: "jawab JSON object nahi tha"}
		},
		"success, empty": func() ([]eipo.Transaction, error) { return []eipo.Transaction{}, nil },
		"success, other number": func() ([]eipo.Transaction, error) {
			return []eipo.Transaction{{ApplicationNumber: "KAS9999999999999", Status: "success"}}, nil
		},
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			nse := &fakeNSE{fetchFn: fn}
			s, st, _ := newService(t, nse)
			a := pendingApp(st, 1, 12*time.Minute, nil)
			for tick := 0; tick < 3; tick++ { // har tick 2 min baad, 15 min tak
				s.Now = func() time.Time { return openTime.Add(time.Duration(tick) * ReconcileEvery) }
				if _, _, err := s.ReconcileTick(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if got := status(st, a.ID); got != "pending" {
				t.Fatalf("%s: %s, want pending", name, got)
			}
			if nse.fetches.Load() == 0 {
				t.Fatal("fetch nahi hua")
			}
			// User ka GET bhi wahi niyam.
			s.Now = func() time.Time { return openTime.Add(10 * time.Minute) }
			if got, _ := s.Get(context.Background(), alice, a.ID); got.Status != "pending" {
				t.Fatalf("GET: %s", got.Status)
			}
		})
	}
	t.Run("no records", func(t *testing.T) {
		nse := &fakeNSE{fetchFn: func() ([]eipo.Transaction, error) { return nil, eipo.ErrNoRecords }}
		s, st, _ := newService(t, nse)
		young := pendingApp(st, 1, 5*time.Minute, nil)
		a := pendingApp(st, 2, 12*time.Minute, nil)
		if _, settled, _ := s.ReconcileTick(context.Background()); settled != 1 {
			t.Fatalf("settled %d", settled)
		}
		if status(st, a.ID) != "failed" || status(st, young.ID) != "pending" { // 10 min se kam: abhi nahi
			t.Fatal("no records")
		}
	})
}

func TestReconcilerOffInDryRun(t *testing.T) {
	nse := &fakeNSE{}
	s, st, _ := newService(t, nse)
	s.DryRun = true
	pendingApp(st, 1, 12*time.Minute, nil)
	stop := s.StartReconciler(time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	stop()
	if c, _, _ := s.ReconcileTick(context.Background()); c != 0 || nse.fetches.Load() != 0 {
		t.Fatal("dry run me reconcile")
	}
	var nilSvc *Service
	nilSvc.StartReconciler(time.Millisecond)()
}

func TestReconcilerStopsCleanly(t *testing.T) {
	started := make(chan struct{}, 1)
	var finished atomic.Bool
	nse := &fakeNSE{fetchCtxFn: func(ctx context.Context) ([]eipo.Transaction, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done() // shutdown tak atka fetch
		finished.Store(true)
		return nil, ctx.Err()
	}}
	s, st, _ := newService(t, nse)
	a := pendingApp(st, 1, 12*time.Minute, nil)
	stop := s.StartReconciler(5 * time.Millisecond)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("tick nahi chala")
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stop atka")
	}
	if !finished.Load() {
		t.Fatal("stop ne fetch ke khatam hone ka intezaar nahi kiya")
	}
	n := nse.fetches.Load()
	time.Sleep(30 * time.Millisecond)
	if nse.fetches.Load() != n {
		t.Fatal("stop ke baad fetch")
	}
	if status(st, a.ID) != "pending" {
		t.Fatal("ruka hua fetch failed nahi karta")
	}
	stop() // dobara bulana safe
}

// Submitted application: UPI payment ka final haal aane tak dekhte raho (15 min ki seema nahi),
// taaza par har ~2 min, purani par har 10 min; final (100) ke baad ya IPO band hone par nahi.
func TestReconcileWatchesSubmittedUntilPaymentFinal(t *testing.T) {
	flag := eipo.Number{} // abhi NSE ne payment status nahi diya
	var app *Application
	nse := &fakeNSE{}
	nse.fetchFn = func() ([]eipo.Transaction, error) {
		return []eipo.Transaction{{ApplicationNumber: eipo.Text(app.Number), Status: "success", DPVerStatusFlag: "S",
			UPIPaymentStatusFlag: flag, UPIAmtBlocked: eipo.NewNumber(14896),
			Bids: []eipo.Bid{{Status: "success", BidReferenceNumber: eipo.NewNumber(2026120900119489)}}}}, nil
	}
	s, st, _ := newService(t, nse)
	app = pendingApp(st, 1, 0, func(a *Application) {
		a.Status, a.IPOID = "submitted", "ipo-1"
		a.Bids = []StoredBid{{No: 1, Quantity: 98, AtCutOff: true}}
	})
	tick := func(d time.Duration) int32 {
		t.Helper()
		s.Now = func() time.Time { return openTime.Add(d) }
		if _, _, err := s.ReconcileTick(context.Background()); err != nil {
			t.Fatal(err)
		}
		return nse.fetches.Load()
	}
	get := func() ApplicationView {
		a, err := s.Get(context.Background(), alice, app.ID)
		if err != nil {
			t.Fatal(err)
		}
		return View(a)
	}
	if tick(2*time.Minute) != 1 || tick(3*time.Minute) != 1 || tick(4*time.Minute) != 2 { // taaza: 100s me ek
		t.Fatalf("fresh: fetches=%d", nse.fetches.Load())
	}
	if v := get(); v.Status != "submitted" || *v.NSE.PaymentState != PayMandatePending || nse.fetches.Load() != 2 {
		t.Fatalf("%+v", v.NSE)
	}
	// 30 min ke baad: har 10 min (40 par, 45 par nahi, 51 par haan). 15 min wali seema nahi.
	if tick(40*time.Minute) != 3 || tick(45*time.Minute) != 3 || tick(51*time.Minute) != 4 {
		t.Fatalf("slow: fetches=%d", nse.fetches.Load())
	}
	// IPO band (grace ke baad): nahi. Wapas khula: phir.
	st.ipoClosed = map[string]bool{"ipo-1": true}
	if tick(3*time.Hour) != 4 {
		t.Fatal("band IPO par fetch")
	}
	st.ipoClosed = nil
	// Investor ne mandate approve kiya: 100. Row me aata hai, GET "blocked" dikhata hai, phir fetch band.
	flag = eipo.NewNumber(100)
	if tick(4*time.Hour) != 5 {
		t.Fatal("fetch nahi hua")
	}
	v := get()
	if v.Status != "submitted" || *v.NSE.PaymentState != PayBlocked || *v.NSE.UPIPaymentStatus != 100 ||
		*v.NSE.UPIAmountBlocked != 14896 || *v.NSE.DPVerification != "success" {
		t.Fatalf("%+v", v.NSE)
	}
	if tick(5*time.Hour) != 5 || tick(30*time.Hour) != 5 {
		t.Fatal("final ke baad bhi fetch")
	}
}

func TestPaymentState(t *testing.T) {
	p := func(v int32) *int32 { return &v }
	for flag, want := range map[int32]string{0: PayMandatePending, 10: PayMandatePending, 100: PayBlocked, 110: PayReleased,
		1: PayFailed, 11: PayFailed, 12: PayFailed, 13: PayFailed, 21: PayFailed, 22: PayFailed, 31: PayFailed, 999: PayMandatePending} {
		if got := PaymentState(p(flag)); got != want || paymentFinal(p(flag)) != (want != PayMandatePending) {
			t.Errorf("%d: %s, want %s", flag, got, want)
		}
	}
	if PaymentState(nil) != PayMandatePending || paymentFinal(nil) {
		t.Error("nil")
	}
	// payment_state sirf asli submitted par.
	for _, a := range []*Application{{Status: "pending"}, {Status: "failed"}, {Status: "submitted", DryRun: true}} {
		if View(a).NSE.PaymentState != nil {
			t.Errorf("%s dry=%v: payment_state", a.Status, a.DryRun)
		}
	}
}
