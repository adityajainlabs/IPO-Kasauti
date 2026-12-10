package apply

import (
	"context"
	"sync"
	"time"
)

// Background reconcile: API process me har ReconcileEvery. Pending (nateeja pata nahi) aur submitted
// (UPI payment ka final haal abhi nahi) applications ko transactions/fetch se taaza karna, IPO band
// hone tak; kab kiski baari, ye reconcileDue (payment.go). GET par NSE fetch nahi hota, yahi ek jagah
// hai. Ek tick me zyada se zyada ReconcileBatch, sabse purani jaanch pehle (= 25 fetch/minute tak);
// "failed" sirf saaf "record nahi mila" par.
// NSE fetch limit 25/s; client ka limiter 20/s rakhta hai. Dry run me band.

const (
	ReconcileEvery       = 2 * time.Minute
	ReconcileBatch       = 50
	reconcileTickTimeout = 90 * time.Second
)

// ReconcileTick: ek tick. checked = jin applications ko dekha (fetch hua ya throttle se ruka).
func (s *Service) ReconcileTick(ctx context.Context) (checked, settled int, err error) {
	if s == nil || s.DryRun || s.NSE == nil {
		return 0, 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, reconcileTickTimeout)
	defer cancel()
	refs, err := s.Store.PendingForReconcile(ctx, s.now(), ReconcileBatch)
	if err != nil {
		return 0, 0, err
	}
	for _, r := range refs {
		if ctx.Err() != nil {
			break
		}
		app, err := s.Store.Get(ctx, r.UserID, r.ID)
		if err != nil {
			continue
		}
		checked++
		if s.reconcileCtx(ctx, app, true) {
			settled++
		}
	}
	return checked, settled, nil
}

// tickInfo: aakhri background reconcile tick (admin Jobs page).
type tickInfo struct {
	at               time.Time
	checked, settled int
}

// LastReconcileTick: aakhri safal background tick. ok=false = is process me abhi tak koi nahi.
func (s *Service) LastReconcileTick() (at time.Time, checked, settled int, ok bool) {
	if s == nil {
		return time.Time{}, 0, 0, false
	}
	t := s.lastTick.Load()
	if t == nil {
		return time.Time{}, 0, 0, false
	}
	return t.at, t.checked, t.settled, true
}

// StartReconciler: background loop. stop() loop band karta hai aur uske khatam hone tak rukta
// hai (beech ka fetch context ke saath ruk jaata hai). Dry run / every <= 0 = kuch nahi.
func (s *Service) StartReconciler(every time.Duration) (stop func()) {
	if s == nil || s.DryRun || s.NSE == nil || every <= 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				checked, settled, err := s.ReconcileTick(ctx)
				if err == nil {
					s.lastTick.Store(&tickInfo{at: s.now(), checked: checked, settled: settled})
				}
				switch {
				case err != nil && ctx.Err() == nil:
					s.log().WarnContext(ctx, "background reconcile: db error", "error_type", errType(err))
				case checked > 0:
					s.log().InfoContext(ctx, "background reconcile", "checked", checked, "settled", settled)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
}
