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

func TestReconcileTickWindowBatchAndOrder(t *testing.T) {
	nse := &fakeNSE{} // default fetch = No Records Found
	s, st, _ := newService(t, nse)
	// 60 pending, 14m..(14m-59s) purani; sab 10 min se upar: No Records = failed.
	for i := 0; i < 60; i++ {
		pendingApp(st, i, 14*time.Minute-time.Duration(i)*time.Second, nil)
	}
	old := pendingApp(st, 100, 16*time.Minute, nil)                                      // window ke bahar
	dry := pendingApp(st, 101, 12*time.Minute, func(a *Application) { a.DryRun = true }) // dry run
	sub := pendingApp(st, 102, 12*time.Minute, func(a *Application) { a.Status = "submitted" })
	checked, settled, err := s.ReconcileTick(context.Background())
	if err != nil || checked != ReconcileBatch || settled != ReconcileBatch || nse.fetches.Load() != ReconcileBatch {
		t.Fatalf("checked %d settled %d fetches %d err %v", checked, settled, nse.fetches.Load(), err)
	}
	// Purani pehle: 0..49 failed, 50..59 agle tick ke liye pending.
	id := func(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
	if status(st, id(0)) != "failed" || status(st, id(49)) != "failed" || status(st, id(50)) != "pending" {
		t.Fatal("order")
	}
	if status(st, old.ID) != "pending" || status(st, dry.ID) != "pending" || status(st, sub.ID) != "submitted" {
		t.Fatal("outside window / dry run / submitted touched")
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
