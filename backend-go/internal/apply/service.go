package apply

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

const (
	addTimeout       = 15 * time.Second
	fetchTimeout     = 10 * time.Second
	recheckEvery     = 30 * time.Second // ek application par fetch: 30s me ek
	notFoundFailedIn = 10 * time.Minute // pending + itni der NSE par nahi = failed
	perUserPerHour   = 60               // parivaar ke kai PAN x kai IPO ek saath
	listLimit        = 50
)

var idemKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// ApplyBody: POST /applications.
type ApplyBody struct {
	IPOID    string     `json:"ipo_id" format:"uuid" doc:"ipo_public ka id"`
	Bids     []BidInput `json:"bids" minItems:"1" maxItems:"3"`
	Investor Investor   `json:"investor"`
}

// Service: apply ka saara kaam. Nil = apply band.
type Service struct {
	Store          Store
	Saved          SavedStore // saved PANs on the account (nil = off)
	NSE            NSE
	Masters        Masters
	Keys           *Keys
	DryRun         bool
	Prefix         string
	MaxAmountPaise int64
	lastTick       atomic.Pointer[tickInfo]
	CancelEnabled  bool
	// CancelOnlySimple: NSE cancel sirf ek cut-off bid wali application ka.
	CancelOnlySimple bool
	// QueueEnabled: bidding samay ke bahar = "queued" (QUEUE_ENABLED). QueueBatch/QueueTickMax: sender.
	QueueEnabled bool
	QueueBatch   int
	QueueTickMax time.Duration
	Allowed      func(email string) bool
	Log          *slog.Logger
	Now          func() time.Time

	mu    sync.Mutex
	tries map[string][]time.Time

	// fetchErrSeen: application -> aakhri fetch-error event (wahi galti baar-baar na likhein).
	fetchErrMu   sync.Mutex
	fetchErrSeen map[string]fetchErrMark

	holMu sync.Mutex
	hol   nsecal.Holidays
	holAt time.Time

	sendMu sync.Mutex // ek waqt me ek queue tick
}

// QueuedMessage: queued application par app ko dikhane wala sandesh.
const QueuedMessage = "Bidding khulne par bheja jaayega; UPI mandate tab aayega"

const holidaysTTL = time.Hour

// holidays: nse_holidays, ghante bhar cache. nil = chhuttiyan pata nahi (queue nahi).
func (s *Service) holidays(ctx context.Context) (nsecal.Holidays, error) {
	s.holMu.Lock()
	defer s.holMu.Unlock()
	if s.hol != nil && s.now().Sub(s.holAt) < holidaysTTL {
		return s.hol, nil
	}
	h, err := s.Store.Holidays(ctx)
	if err != nil {
		return nil, err
	}
	s.hol, s.holAt = h, s.now()
	return h, nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.New(slog.DiscardHandler)
}

// CanApply: /me can_apply.
func (s *Service) CanApply(u auth.User) bool {
	return s != nil && s.Allowed != nil && s.Allowed(u.Email)
}

func errDisabled() *apierr.Error {
	return apierr.New(http.StatusForbidden, "apply_disabled", "IPO apply is not enabled for this account.", nil)
}

func errValidation(details []FieldError) *apierr.Error {
	return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.", details)
}

// allow: per user 60 nayi koshish ghante me (replay nahi gine jaate).
func (s *Service) allow(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tries == nil {
		s.tries = map[string][]time.Time{}
	}
	now := s.now()
	kept := s.tries[userID][:0]
	for _, t := range s.tries[userID] {
		if now.Sub(t) < time.Hour {
			kept = append(kept, t)
		}
	}
	if len(kept) >= perUserPerHour {
		s.tries[userID] = kept
		return false
	}
	s.tries[userID] = append(kept, now)
	return true
}

// SubmitResult: Replayed = wahi Idempotency-Key pehle aa chuki thi (naya order nahi).
type SubmitResult struct {
	App      *Application
	Replayed bool
}

// Submit: validate -> DB me pending (commit) -> NSE add EK baar -> nateeja save.
func (s *Service) Submit(ctx context.Context, u auth.User, key string, body ApplyBody) (*SubmitResult, error) {
	if s == nil || !s.CanApply(u) {
		return nil, errDisabled()
	}
	if !idemKeyRe.MatchString(key) {
		return nil, errValidation([]FieldError{{Field: "Idempotency-Key", Code: "invalid_idempotency_key"}})
	}
	body.Investor = body.Investor.normalise()
	body.IPOID = strings.ToLower(strings.TrimSpace(body.IPOID))
	canonical, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Internal()
	}
	hash := s.Keys.RequestHash(canonical)

	// Pehle se ho to wahi (body alag = 422). Validation se pehle: window band hone par bhi replay chale.
	if r, err := s.replay(ctx, u.ID, key, hash); r != nil || err != nil {
		return r, err
	}
	if !s.allow(u.ID) {
		return nil, apierr.New(http.StatusTooManyRequests, "rate_limited", "Too many applications. Try again later.", nil)
	}
	if errs := body.Investor.validate(); len(errs) > 0 {
		return nil, errValidation(errs)
	}
	ipo, err := s.Store.IPO(ctx, body.IPOID)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, errValidation([]FieldError{{Field: "ipo_id", Code: "unknown_ipo"}})
	case err != nil:
		return nil, s.dbErr(ctx, "ipo lookup", err)
	}
	// IPO ka override prefix, warna default. Galat ho to NSE/DB se pehle hi saaf 500.
	prefix := s.Prefix
	if ipo.Prefix != nil {
		prefix = *ipo.Prefix
	}
	series := ipo.Series && !s.DryRun // dry run series ke number kharch nahi karta
	if !series && !ValidPrefix(prefix) {
		return nil, s.numberErr(ctx, ipo.ID, prefix)
	}
	m, err := s.Masters.Get(ctx, ipo.Symbol)
	if err != nil {
		s.log().WarnContext(ctx, "apply: ipomaster unavailable", nseErr(err)...)
		return nil, apierr.ServiceUnavailable("NSE IPO data is unavailable right now. Try again shortly.", nil)
	}
	if m == nil || ipo.Symbol == "" {
		return nil, errValidation([]FieldError{{Field: "ipo_id", Code: "not_open_on_nse"}})
	}
	plan, queuedFor, err := s.plan(ctx, m, body.Bids)
	if err != nil {
		return nil, err
	}
	queued := !queuedFor.IsZero()

	id, err := newUUID()
	if err != nil {
		return nil, apierr.Internal()
	}
	invJSON, err := json.Marshal(body.Investor)
	if err != nil {
		return nil, apierr.Internal()
	}
	enc, err := s.Keys.Seal(id, invJSON)
	if err != nil {
		return nil, apierr.Internal()
	}
	n := NewApplication{
		ID: id, UserID: u.ID, IPOID: ipo.ID, Symbol: plan.Symbol, CaCode: plan.CaCode, AmountPaise: plan.AmountPaise,
		IdemKey: key, RequestHash: hash, InvestorEnc: enc, PANLast4: body.Investor.PAN[6:],
		PANHMAC: s.Keys.PANHash(body.Investor.PAN), UPIMasked: maskUPI(body.Investor.UPI), DryRun: s.DryRun,
		Prefix: prefix, Series: series, Bids: plan.Bids,
		Event: map[string]any{"symbol": plan.Symbol, "ca_code": plan.CaCode, "amount": paiseRupees(plan.AmountPaise),
			"bids": planEvent(plan.Bids), "dry_run": s.DryRun},
		Queued: queued, QueuedFor: queuedFor,
	}
	if queued {
		n.Event["queued_for"] = nsecal.Key(queuedFor)
	}
	app, err := s.Store.Create(ctx, n)
	switch {
	case errors.Is(err, ErrDuplicateKey): // saath-saath aayi do requests: doosri replay
		if r, err := s.replay(ctx, u.ID, key, hash); r != nil || err != nil {
			return r, err
		}
		return nil, apierr.Internal()
	case errors.Is(err, ErrActiveExists):
		return nil, apierr.New(http.StatusConflict, "application_exists",
			"An application for this IPO with this PAN is already active.", nil)
	case errors.Is(err, ErrNumberUnavailable):
		return nil, s.numberErr(ctx, ipo.ID, prefix)
	case err != nil:
		return nil, s.dbErr(ctx, "create", err)
	}

	if series && bidRemark(app, 1) != app.Number {
		s.log().WarnContext(ctx, "number series exhausted, used prefix", "ipo_id", ipo.ID)
	}
	if queued {
		// NSE ko abhi kuch nahi; sender bidding din par bhejega.
		return &SubmitResult{App: app}, nil
	}
	s.send(ctx, app, addRequest(app, body.Investor, plan.Bids))
	return s.reload(ctx, u.ID, app)
}

// plan: bids ki jaanch + bidding window. Queue chalu ho aur window band ho to agle bidding din ki
// tareekh (queuedFor); zero = abhi bhejo. Queue band / chhuttiyan pata nahi = purana 422.
func (s *Service) plan(ctx context.Context, m *eipo.IPOMaster, bids []BidInput) (*Plan, time.Time, error) {
	rules := Rules{MaxAmountPaise: s.MaxAmountPaise}
	if !s.QueueEnabled {
		plan, errs := Validate(m, bids, s.now(), rules)
		if len(errs) > 0 {
			return nil, time.Time{}, errValidation(errs)
		}
		return plan, time.Time{}, nil
	}
	plan, errs := validateBids(m, bids, rules)
	if len(errs) > 0 {
		return nil, time.Time{}, errValidation(errs)
	}
	now := s.now()
	code := windowError(m, plan.CaCode, now)
	if code == "" {
		return plan, time.Time{}, nil
	}
	h, err := s.holidays(ctx)
	if err != nil || h == nil {
		s.log().WarnContext(ctx, "queue: nse_holidays unavailable, not queueing", "db_error", err != nil)
		return nil, time.Time{}, errValidation([]FieldError{{Field: "ipo_id", Code: code}})
	}
	d := QueueDecision(m, plan.CaCode, now, h)
	switch {
	case d.Code != "":
		return nil, time.Time{}, errValidation([]FieldError{{Field: "ipo_id", Code: d.Code}})
	case d.SendNow:
		return plan, time.Time{}, nil
	}
	return plan, d.QueuedFor, nil
}

// addRequest: NSE transactions/add (activity new) ki request.
func addRequest(app *Application, inv Investor, bids []PlanBid) *eipo.AddRequest {
	req := &eipo.AddRequest{
		Symbol: app.Symbol, ApplicationNumber: app.Number, Category: "IND",
		ClientName: eipo.NewSensitive(inv.ClientName), Depository: inv.Depository,
		DPID: eipo.NewSensitive(inv.DPID), ClientBenID: eipo.NewSensitive(inv.ClientBenID),
		PAN: eipo.NewSensitive(inv.PAN), UPI: eipo.NewSensitive(inv.UPI),
	}
	for _, b := range bids {
		br := eipo.BidRequest{ActivityType: "new", Quantity: b.Quantity, AtCutOff: b.AtCutOff,
			Amount: formatPaise(b.AmountPaise), Remark: bidRemark(app, b.No)}
		if !b.AtCutOff {
			br.Price = formatPaise(b.PricePaise)
		}
		req.Bids = append(req.Bids, br)
	}
	return req
}

// send: NSE add EK baar. Client chala jaaye to bhi nateeja save ho (WithoutCancel).
func (s *Service) send(ctx context.Context, app *Application, req *eipo.AddRequest) {
	bg := context.WithoutCancel(ctx)
	nctx, cancel := context.WithTimeout(bg, addTimeout)
	defer cancel()
	t, err := s.NSE.AddTransaction(nctx, req)
	now := s.now()
	var o Outcome
	switch {
	case err == nil:
		o = outcomeFrom(t, app.Bids)
		s.event(bg, app.ID, "nse.add.response", 200, transactionEvent(t))
	case eipo.NotSent(err) || errors.Is(err, eipo.ErrRejected):
		// Pakka: order NSE par nahi laga. User dobara apply kar sakta hai.
		reason := "NSE ne application nahi li"
		if eipo.NotSent(err) {
			reason = "NSE tak nahi pahunchi"
		}
		o = Outcome{Status: "failed", NSEReason: &reason}
		d := nseDiag(err)
		d["not_sent"] = eipo.NotSent(err)
		s.event(bg, app.ID, "nse.add.rejected", nseHTTP(err), d)
		s.log().WarnContext(bg, "eipo add rejected", append([]any{"application_id", app.ID}, nseErr(err)...)...)
	default:
		// Pata nahi: pending rehne do, fetch se pakka hoga. Dobara add KABHI nahi.
		s.event(bg, app.ID, "nse.add.unknown", nseHTTP(err), nseDiag(err))
		s.log().WarnContext(bg, "eipo add outcome unknown", append([]any{"application_id", app.ID}, nseErr(err)...)...)
		if err := s.Store.Touch(bg, app.ID, now); err != nil {
			s.log().ErrorContext(bg, "touch failed", "application_id", app.ID, "error_type", errType(err))
		}
		return
	}
	if err := s.Store.SaveOutcome(bg, app.ID, o, now); err != nil {
		// Row pending rehti hai; reconcile baad me theek karega.
		s.log().ErrorContext(bg, "save outcome failed", "application_id", app.ID, "error_type", errType(err))
	}
}

func (s *Service) replay(ctx context.Context, userID, key string, hash []byte) (*SubmitResult, error) {
	old, err := s.Store.FindByKey(ctx, userID, key)
	if err != nil {
		return nil, s.dbErr(ctx, "find key", err)
	}
	if old == nil {
		return nil, nil
	}
	if subtle.ConstantTimeCompare(old.RequestHash, hash) != 1 {
		return nil, apierr.New(http.StatusUnprocessableEntity, "idempotency_key_reused",
			"This Idempotency-Key was already used with a different request.", nil)
	}
	return &SubmitResult{App: old, Replayed: true}, nil
}

func (s *Service) reload(ctx context.Context, userID string, app *Application) (*SubmitResult, error) {
	fresh, err := s.Store.Get(context.WithoutCancel(ctx), userID, app.ID)
	if err != nil {
		return &SubmitResult{App: app}, nil // order DB me hai; purana haal lautao
	}
	return &SubmitResult{App: fresh}, nil
}

// Get: sirf apni application, DB se. NSE fetch yahan nahi hota: background reconciler (aur NSE ke
// callbacks) row ko taaza rakhte hain.
func (s *Service) Get(ctx context.Context, u auth.User, id string) (*Application, error) {
	if s == nil {
		return nil, errDisabled()
	}
	app, err := s.Store.Get(ctx, u.ID, strings.ToLower(id))
	if errors.Is(err, ErrNotFound) {
		return nil, apierr.NotFound("Application not found.")
	}
	if err != nil {
		return nil, s.dbErr(ctx, "get", err)
	}
	return app, nil
}

// upi: apni application ka poora UPI ID (investor_enc se). Na khule to nil: app masked dikhata hai.
// Sirf jawab me jaata hai; log/event me kabhi nahi.
func (s *Service) upi(ctx context.Context, u auth.User, app *Application) *string {
	enc, err := s.Store.InvestorEnc(ctx, u.ID, app.ID)
	if err != nil {
		return nil
	}
	plain, err := s.Keys.Open(app.ID, enc)
	if err != nil {
		s.log().ErrorContext(ctx, "investor_enc open failed", "application_id", app.ID)
		return nil
	}
	var inv Investor
	if json.Unmarshal(plain, &inv) != nil || inv.UPI == "" {
		return nil
	}
	return &inv.UPI
}

// List: apni aakhri 50.
func (s *Service) List(ctx context.Context, u auth.User) ([]Application, error) {
	if s == nil {
		return nil, errDisabled()
	}
	apps, err := s.Store.List(ctx, u.ID, listLimit)
	if err != nil {
		return nil, s.dbErr(ctx, "list", err)
	}
	return apps, nil
}

// reconcile: true = row badli.
func (s *Service) reconcile(ctx context.Context, app *Application) bool {
	return s.reconcileCtx(ctx, app, false)
}

// reconcileCtx: cancelable = background loop (shutdown par fetch ruk jaaye); request wale
// reconcile me client ke jaane par bhi fetch poora hota hai.
func (s *Service) reconcileCtx(ctx context.Context, app *Application, cancelable bool) bool {
	if app.Status == "cancelled" {
		return s.reconcileRelease(ctx, app, cancelable)
	}
	if app.DryRun || (app.Status != "pending" && app.Status != "submitted") {
		return false
	}
	now := s.now()
	// Queue se aayi: NSE ko bhejne ka samay sent_at, created_at (kal) nahi.
	sent := app.CreatedAt
	if app.SentAt != nil {
		sent = *app.SentAt
	}
	last := sent
	if app.NSECheckedAt != nil {
		last = *app.NSECheckedAt
	}
	if now.Sub(last) < recheckEvery {
		return false
	}
	bg := context.WithoutCancel(ctx)
	fparent := bg
	if cancelable {
		fparent = ctx
	}
	fctx, cancel := context.WithTimeout(fparent, fetchTimeout)
	defer cancel()
	rows, err := s.NSE.FetchTransactions(fctx, app.Symbol, app.Number)

	// "failed" SIRF saaf "No Records Found" par. Network, timeout, 5xx, 429, login error,
	// samajh na aane wala jawab = pata nahi: pending rehti hai, agli baar phir dekhenge.
	noRecords := errors.Is(err, eipo.ErrNoRecords)
	if err != nil && !noRecords {
		s.log().WarnContext(bg, "eipo fetch failed", append([]any{"application_id", app.ID}, nseErr(err)...)...)
		s.fetchErrorEvent(bg, app.ID, err)
		return false
	}
	var t *eipo.Transaction
	for i := range rows {
		if string(rows[i].ApplicationNumber) == app.Number {
			t = &rows[i]
		}
	}
	var o Outcome
	switch {
	case t != nil:
		o = outcomeFrom(t, app.Bids)
		if app.Status == "submitted" {
			o.Status = "submitted" // fetch flags badalta hai, submitted wapas nahi jaata
		}
		if app.CancelRequestedAt != nil && !bidsLeft(t, app.Bids) {
			o.Status = "cancelled" // cancel bheja tha, ab koi bid nahi bachi
		}
		s.event(bg, app.ID, "nse.fetch.response", 200, transactionEvent(t))
	case noRecords && app.Status == "pending" && now.Sub(sent) >= notFoundFailedIn:
		reason := "NSE par application nahi mili"
		o = Outcome{Status: "failed", NSEReason: &reason}
		s.event(bg, app.ID, "nse.fetch.not_found", 0, map[string]any{})
	case !noRecords:
		// "success" jawab, par hamara number usme nahi: ajeeb, failed nahi karte.
		s.event(bg, app.ID, "nse.fetch.missing", 200, map[string]any{"rows": len(rows)})
		_ = s.Store.Touch(bg, app.ID, now)
		return false
	default:

		_ = s.Store.Touch(bg, app.ID, now)
		return false
	}
	if err := s.Store.SaveOutcome(bg, app.ID, o, now); err != nil {
		s.log().ErrorContext(bg, "save outcome failed", "application_id", app.ID, "error_type", errType(err))
		return false
	}
	return true
}

// reconcileRelease: NSE par cancel hui application ka UPI haal (block chhoota = 110). Sirf payment ka
// haal badalta hai; status "cancelled" aur bids waise hi. true = haal badla.
func (s *Service) reconcileRelease(ctx context.Context, app *Application, cancelable bool) bool {
	if app.DryRun || app.CancelRequestedAt == nil {
		return false
	}
	now := s.now()
	if app.NSECheckedAt != nil && now.Sub(*app.NSECheckedAt) < recheckEvery {
		return false
	}
	bg := context.WithoutCancel(ctx)
	fparent := bg
	if cancelable {
		fparent = ctx
	}
	fctx, cancel := context.WithTimeout(fparent, fetchTimeout)
	defer cancel()
	rows, err := s.NSE.FetchTransactions(fctx, app.Symbol, app.Number)
	if err != nil && !errors.Is(err, eipo.ErrNoRecords) {
		s.log().WarnContext(bg, "eipo fetch failed", append([]any{"application_id", app.ID}, nseErr(err)...)...)
		s.fetchErrorEvent(bg, app.ID, err)
		return false
	}
	var t *eipo.Transaction
	for i := range rows {
		if string(rows[i].ApplicationNumber) == app.Number {
			t = &rows[i]
		}
	}
	var flag *int32
	if t != nil {
		flag = int32Of(t.UPIPaymentStatusFlag)
	}
	if flag == nil || (app.UPIPaymentStatus != nil && *flag == *app.UPIPaymentStatus) {
		_ = s.Store.Touch(bg, app.ID, now) // kuch nahi badla: agli baari releaseEvery baad
		return false
	}
	var blocked *int64
	if p, ok := numberPaise(t.UPIAmtBlocked); ok {
		blocked = &p
	}
	s.event(bg, app.ID, "nse.fetch.response", 200, transactionEvent(t))
	if err := s.Store.SavePayStatus(bg, app.ID, *flag, blocked, now); err != nil {
		s.log().ErrorContext(bg, "save pay status failed", "application_id", app.ID, "error_type", errType(err))
		return false
	}
	return true
}

// fetchErrEvery: ek application par wahi fetch galti itni der me ek hi event (poll har kuch second).
const fetchErrEvery = 10 * time.Minute

type fetchErrMark struct {
	sig string
	at  time.Time
}

// fetchErrorEvent: transactions/fetch ki galti application_events me (nse.fetch.error): HTTP status,
// NSE status/reason/code, masked body ya transport error. Galti badle to turant, warna 10 min me ek.
func (s *Service) fetchErrorEvent(ctx context.Context, appID string, err error) {
	d := nseDiag(err)
	sig := fmt.Sprint(d["nse_error"], d["http_status"], d["nse_reason_code"], d["nse_reason"], d["transport_type"], d["error_type"])
	now := s.now()
	s.fetchErrMu.Lock()
	last, seen := s.fetchErrSeen[appID]
	if seen && last.sig == sig && now.Sub(last.at) < fetchErrEvery {
		s.fetchErrMu.Unlock()
		return
	}
	if s.fetchErrSeen == nil || len(s.fetchErrSeen) > 5000 {
		s.fetchErrSeen = map[string]fetchErrMark{} // seema: purane bhool jao
	}
	s.fetchErrSeen[appID] = fetchErrMark{sig: sig, at: now}
	s.fetchErrMu.Unlock()
	s.event(ctx, appID, "nse.fetch.error", nseHTTP(err), d)
}

func (s *Service) event(ctx context.Context, appID, kind string, status int, payload map[string]any) {
	if err := s.Store.AddEvent(ctx, appID, kind, status, payload); err != nil {
		s.log().ErrorContext(ctx, "event insert failed", "kind", kind, "error_type", errType(err))
	}
}

func (s *Service) dbErr(ctx context.Context, op string, err error) error {
	s.log().ErrorContext(ctx, "applications db error", "op", op, "error_type", errType(err))
	return apierr.DatabaseUnavailable()
}

// numberErr: application number nahi ban saka (prefix galat ya 16 se lamba). Order NSE ko nahi gaya.
func (s *Service) numberErr(ctx context.Context, ipoID, prefix string) error {
	s.log().ErrorContext(ctx, "application number unavailable", "ipo_id", ipoID, "prefix_len", len(prefix))
	return apierr.New(http.StatusInternalServerError, "application_number_unavailable",
		"An application number could not be created for this IPO. Nothing was sent to NSE. Contact support.", nil)
}

func errType(err error) string { return fmt.Sprintf("%T", err) }

func planEvent(bids []PlanBid) []map[string]any {
	out := make([]map[string]any, 0, len(bids))
	for _, b := range bids {
		out = append(out, map[string]any{"bid_no": b.No, "quantity": b.Quantity, "at_cut_off": b.AtCutOff,
			"price": paiseRupees(b.PricePaise), "amount": paiseRupees(b.AmountPaise)})
	}
	return out
}

// transactionEvent: NSE jawab ka masked roop (Transaction me investor fields hote hi nahi).
func transactionEvent(t *eipo.Transaction) map[string]any {
	bids := make([]map[string]any, 0, len(t.Bids))
	for _, b := range t.Bids {
		bids = append(bids, map[string]any{"activity_type": string(b.ActivityType), "remark": string(b.Remark), "status": string(b.Status),
			"reason_code": b.ReasonCode.Raw(), "reason": eipo.CleanReason(string(b.Reason)),
			"bid_reference_number": b.BidReferenceNumber.Raw()})
	}
	return map[string]any{"status": string(t.Status), "reason_code": t.ReasonCode.Raw(),
		"reason": eipo.CleanReason(string(t.Reason)), "dp_ver_status": string(t.DPVerStatusFlag),
		"upi_payment_status": t.UPIPaymentStatusFlag.Raw(), "timestamp": string(t.Timestamp), "bids": bids}
}
