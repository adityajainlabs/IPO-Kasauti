package apply

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

// Queue sender: API process me har QueueEvery. Ek tick me queue (queued_for <= aaj) khaali hone tak
// batch-dar-batch (QueueBatch rows per DB query), sab eipo client ke add rate limiter ke andar,
// kul QueueTickMax tak; bachi agli tick me. Ek waqt me ek hi tick (sendMu). Kai API instance hon
// to bhi ek application ek hi baar jaati hai: claim (queued -> submitting) atomic hai.
//
// Har application: bidding din + category start + 1 min ke baad hi. Bhejne se pehle taaza ipomaster
// se poori jaanch dobara; koi badlaav (price band, category, amount) = failed + fail_code, NSE nahi.
// Phir wahi NSE add EK baar + pending/reconcile wala niyam. Dry run me DryRunNSE.

const (
	QueueEvery          = time.Minute
	defaultQueueBatch   = 100
	defaultQueueTickMax = 10 * time.Minute
	// stuckSubmitting: itni der submitting = sender beech me ruka; pending karke reconcile ko do.
	stuckSubmitting = 5 * time.Minute
)

// QueueStats: ek tick ka saar (log me; PAN/UPI nahi).
type QueueStats struct {
	Sent      int // NSE ko gayi (jawab kuch bhi)
	Failed    int // bhejne se pehle fail (fail_code)
	Waiting   int // abhi samay nahi / ipomaster nahi mila: agli tick
	Swept     int // atki submitting -> pending
	Remaining int // tick ke baad bhi queue me (queued_for <= aaj)
	Busy      bool
}

func (q QueueStats) any() bool {
	return q.Sent+q.Failed+q.Waiting+q.Swept+q.Remaining > 0
}

type queueOutcome int

const (
	queueWaiting queueOutcome = iota
	queueSent
	queueFailed
	queueSkipped // koi aur le gaya / status badal gaya
)

// QueueTick: ek tick. Doosra tick chal raha ho to turant Busy.
func (s *Service) QueueTick(ctx context.Context) (st QueueStats, err error) {
	if s == nil || s.Store == nil || s.NSE == nil {
		return st, nil
	}
	if !s.sendMu.TryLock() {
		st.Busy = true
		return st, nil
	}
	defer s.sendMu.Unlock()

	max := s.QueueTickMax
	if max <= 0 {
		max = defaultQueueTickMax
	}
	batch := s.QueueBatch
	if batch <= 0 {
		batch = defaultQueueBatch
	}
	ctx, cancel := context.WithTimeout(ctx, max)
	defer cancel()

	now := s.now()
	today := nsecal.Day(now)
	if st.Swept, err = s.Store.SweepSubmitting(ctx, now.Add(-stuckSubmitting)); err != nil {
		return st, err
	}
	defer func() {
		// Tick ke baad kitni bachi (alag chhota context: tick ka samay khatam ho chuka ho sakta hai).
		cctx, ccancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer ccancel()
		if n, err := s.Store.CountDueQueued(cctx, today); err == nil {
			st.Remaining = n
		}
	}()

	h, err := s.holidays(ctx)
	if err != nil {
		return st, err
	}
	if h == nil {
		s.log().WarnContext(ctx, "queue: nse_holidays unavailable, nothing sent")
		return st, nil
	}
	if !h.IsWorkingDay(today) {
		return st, nil
	}
	if r, ok := s.Masters.(Refresher); ok {
		if err := r.Refresh(ctx); err != nil {
			s.log().WarnContext(ctx, "queue: ipomaster refresh failed, nothing sent", nseErr(err)...)
			return st, nil
		}
	}

	var cursor QueueCursor
	for ctx.Err() == nil {
		refs, err := s.Store.DueQueued(ctx, today, cursor, batch)
		if err != nil {
			return st, err
		}
		if len(refs) == 0 {
			break
		}
		for _, r := range refs {
			if ctx.Err() != nil {
				break
			}
			switch s.sendQueued(ctx, r, h) {
			case queueSent:
				st.Sent++
			case queueFailed:
				st.Failed++
			case queueWaiting:
				st.Waiting++
			}
		}
		last := refs[len(refs)-1]
		cursor = QueueCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		if len(refs) < batch {
			break
		}
	}
	return st, nil
}

// sendQueued: ek queued application. Claim ke baad hi NSE.
func (s *Service) sendQueued(ctx context.Context, r QueuedRef, h nsecal.Holidays) queueOutcome {
	app, err := s.Store.Get(ctx, r.UserID, r.ID)
	if err != nil || app.Status != "queued" {
		return queueSkipped
	}
	m, err := s.Masters.Get(ctx, app.Symbol)
	if err != nil {
		s.log().WarnContext(ctx, "queue: ipomaster unavailable, waiting", append([]any{"application_id", app.ID}, nseErr(err)...)...)
		return queueWaiting
	}
	if m == nil {
		return s.failQueued(ctx, app.ID, "ipo_not_on_nse")
	}
	now := s.now()
	d := QueueDecision(m, app.CaCode, now, h)
	switch {
	case d.Code != "":
		return s.failQueued(ctx, app.ID, d.Code)
	case !d.SendNow:
		// Aaj abhi khula nahi, ya aaj ka din nikal gaya (jaise server band tha): agla din.
		if app.QueuedFor == nil || nsecal.Key(d.QueuedFor) != app.QueuedFor.Format("2006-01-02") {
			if err := s.Store.Requeue(ctx, app.ID, d.QueuedFor); err != nil {
				s.log().ErrorContext(ctx, "queue: requeue failed", "application_id", app.ID, "error_type", errType(err))
			}
		}
		return queueWaiting
	}
	if at, ok := SendAt(m, app.CaCode, now); ok && now.Before(at) {
		return queueWaiting // khulte hi nahi: start + 1 min
	}

	ok, err := s.Store.ClaimQueued(ctx, app.ID, now)
	if err != nil {
		s.log().ErrorContext(ctx, "queue: claim failed", "application_id", app.ID, "error_type", errType(err))
		return queueWaiting
	}
	if !ok {
		return queueSkipped
	}
	inv, err := s.investor(ctx, app)
	if err != nil {
		return s.failQueued(ctx, app.ID, "investor_unreadable")
	}
	if errs := inv.validate(); len(errs) > 0 {
		return s.failQueued(ctx, app.ID, errs[0].Code)
	}
	plan, code := s.recheck(m, app)
	if code != "" {
		return s.failQueued(ctx, app.ID, code)
	}
	app.SentAt = &now
	s.send(ctx, app, addRequest(app, inv, plan.Bids))
	// Jawab pakka na hua ho to submitting -> pending (reconcile). Pakka hua ho to no-op.
	if err := s.Store.MarkPending(context.WithoutCancel(ctx), app.ID); err != nil {
		s.log().ErrorContext(ctx, "queue: mark pending failed", "application_id", app.ID, "error_type", errType(err))
	}
	return queueSent
}

// recheck: taaza ipomaster se bids dobara. Badla hua amount/category = fail (UPI mandate ka amount
// chupchaap nahi badalta).
func (s *Service) recheck(m *eipo.IPOMaster, app *Application) (*Plan, string) {
	bids := make([]BidInput, 0, len(app.Bids))
	for _, b := range app.Bids {
		bi := BidInput{Quantity: b.Quantity, AtCutOff: b.AtCutOff}
		if !b.AtCutOff && b.PricePaise != nil {
			p := float64(*b.PricePaise) / 100
			bi.Price = &p
		}
		bids = append(bids, bi)
	}
	plan, errs := validateBids(m, bids, Rules{MaxAmountPaise: s.MaxAmountPaise})
	if len(errs) > 0 {
		for _, e := range errs {
			switch e.Code {
			case "outside_price_band", "not_on_tick", "invalid_price", "ipo_master_incomplete":
				return nil, "price_band_changed"
			}
		}
		return nil, errs[0].Code
	}
	if plan.CaCode != app.CaCode {
		return nil, "category_changed"
	}
	if plan.AmountPaise != app.AmountPaise || len(plan.Bids) != len(app.Bids) {
		return nil, "price_band_changed"
	}
	for i, b := range plan.Bids {
		if b.AmountPaise != app.Bids[i].AmountPaise {
			return nil, "price_band_changed"
		}
	}
	return plan, ""
}

func (s *Service) investor(ctx context.Context, app *Application) (Investor, error) {
	var inv Investor
	enc, err := s.Store.InvestorEnc(ctx, app.UserID, app.ID)
	if err != nil {
		return inv, err
	}
	plain, err := s.Keys.Open(app.ID, enc)
	if err != nil {
		s.log().ErrorContext(ctx, "investor_enc open failed", "application_id", app.ID)
		return inv, err
	}
	err = json.Unmarshal(plain, &inv)
	return inv, err
}

func (s *Service) failQueued(ctx context.Context, id, code string) queueOutcome {
	ok, err := s.Store.FailQueued(context.WithoutCancel(ctx), id, code)
	if err != nil {
		s.log().ErrorContext(ctx, "queue: fail update failed", "application_id", id, "error_type", errType(err))
		return queueWaiting
	}
	if !ok {
		return queueSkipped
	}
	s.log().InfoContext(ctx, "queue: application failed before NSE", "application_id", id, "fail_code", code)
	return queueFailed
}

// StartQueueSender: background loop (dry run me bhi). stop() loop band karke uske khatam hone tak
// rukta hai.
func (s *Service) StartQueueSender(every time.Duration) (stop func()) {
	if s == nil || !s.QueueEnabled || s.NSE == nil || every <= 0 {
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
				st, err := s.QueueTick(ctx)
				switch {
				case err != nil && ctx.Err() == nil:
					s.log().WarnContext(ctx, "queue sender: db error", "error_type", errType(err))
				case st.any():
					s.log().InfoContext(ctx, "queue sender", "sent", st.Sent, "failed", st.Failed,
						"waiting", st.Waiting, "swept", st.Swept, "remaining", st.Remaining)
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
