package apply

import (
	"context"
	"sync"
	"time"
)

// Background reconcile: API process me har ReconcileEvery, haal ki (ReconcileWindow) pending
// applications ko transactions/fetch se pakka karna. Ek tick me zyada se zyada ReconcileBatch;
// har application par wahi reconcile (30s me ek fetch, "failed" sirf saaf "No Records Found" par).
// NSE fetch limit 25/s; client ka limiter 20/s rakhta hai. Dry run me band.

const (
	ReconcileEvery       = 2 * time.Minute
	ReconcileWindow      = 15 * time.Minute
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
	refs, err := s.Store.PendingForReconcile(ctx, s.now().Add(-ReconcileWindow), ReconcileBatch)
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
