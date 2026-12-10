package apply

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Cancel ka niyam KAAM-CHALAU hai (NSE ke asli samples aane tak), isliye CANCEL_ENABLED ke peeche:
//   - transactions/add, wahi application number, pichhla nse_timestamp, har bid activityType
//     "cancel" + bidReferenceNumber. EK baar, kabhi dobara nahi.
//   - Request ka shape: eipo/testdata/cancel_request.json. Doc ke sample me cancel bid me sirf
//     quantity/atCutOff hain; hum bid ke apne price/amount bhi bhejte hain (field table me amount
//     optional nahi likha; chali hui add request me tha).
//   - NSE doc ke sample me cancel hui bid jawab me nahi aati. Isliye: jawab "success" aur hamari
//     koi bid jawab me "success" na bachi ho = cancelled.
//   - Pakka jawab na aaye: cancel_requested_at rehta hai; fetch me hamari koi bid na bache =
//     cancelled.

func errCancel(status int, code, msg string) *apierr.Error { return apierr.New(status, code, msg, nil) }

// CancelResult: Pending = NSE ka pakka jawab nahi (202).
type CancelResult struct {
	App     *Application
	Pending bool
}

// Cancel: queued = turant (NSE nahi). Warna apni submitted application, bidding window ke andar
// (CANCEL_ENABLED).
func (s *Service) Cancel(ctx context.Context, u auth.User, id string) (*CancelResult, error) {
	if s == nil || !s.CanApply(u) {
		return nil, errDisabled()
	}
	return s.cancel(ctx, u.ID, id)
}

// CancelFor: admin, user ki taraf se (user ka allowlist nahi dekhta). Niyam wahi jo Cancel ke.
func (s *Service) CancelFor(ctx context.Context, userID, id string) (pending bool, err error) {
	if s == nil {
		return false, errDisabled()
	}
	r, err := s.cancel(ctx, userID, id)
	if err != nil {
		return false, err
	}
	return r.Pending, nil
}

// RefreshFor: admin, kisi ki bhi application ko abhi NSE se taaza karo (30s me ek fetch). User ka
// GET sirf DB padhta hai; ye reconciler ki baari ka intezaar nahi karta.
func (s *Service) RefreshFor(ctx context.Context, userID, id string) error {
	app, err := s.Get(ctx, auth.User{ID: userID}, id)
	if err != nil {
		return err
	}
	if !s.DryRun && s.NSE != nil {
		s.reconcile(ctx, app)
	}
	return nil
}

// CancelNotSupportedMsg: CANCEL_ONLY_SIMPLE ne roka (app yahi dikhati hai).
const CancelNotSupportedMsg = "Is application ka cancel abhi app se nahi ho sakta, broker se sampark karein."

func (s *Service) cancel(ctx context.Context, userID, id string) (*CancelResult, error) {
	app, err := s.Store.Get(ctx, userID, strings.ToLower(id))
	if errors.Is(err, ErrNotFound) {
		return nil, apierr.NotFound("Application not found.")
	}
	if err != nil {
		return nil, s.dbErr(ctx, "get", err)
	}
	// Queue me (NSE ko nahi gayi): turant, bina NSE, CANCEL_ENABLED ke bina.
	switch app.Status {
	case "queued":
		ok, err := s.Store.CancelQueued(ctx, app.ID)
		if err != nil {
			return nil, s.dbErr(ctx, "cancel queued", err)
		}
		if !ok { // isi beech sender le gaya
			return nil, errCancel(http.StatusConflict, "cannot_cancel", "This application is being sent to NSE right now. Try again in a minute.")
		}
		fresh, err := s.Store.Get(ctx, userID, app.ID)
		if err != nil {
			return nil, s.dbErr(ctx, "get", err)
		}
		return &CancelResult{App: fresh}, nil
	case "submitting":
		return nil, errCancel(http.StatusConflict, "cannot_cancel", "This application is being sent to NSE right now. Try again in a minute.")
	}
	if !s.CancelEnabled {
		return nil, errCancel(http.StatusForbidden, "cancel_disabled", "Cancelling applications is not enabled yet.")
	}
	switch {
	case app.Status == "cancelled":
		return &CancelResult{App: app}, nil
	case app.Status != "submitted":
		return nil, errCancel(http.StatusConflict, "cannot_cancel", "Only a submitted application can be cancelled.")
	case app.CancelRequestedAt != nil:
		// Pehle bheja ja chuka, jawab pakka nahi: dobara NAHI, sirf fetch.
		if s.reconcile(ctx, app) {
			if fresh, err := s.Store.Get(ctx, userID, app.ID); err == nil {
				app = fresh
			}
		}
		return &CancelResult{App: app, Pending: app.Status != "cancelled"}, nil
	}
	// CANCEL_ONLY_SIMPLE: NSE par sirf ek cut-off bid ka cancel parkha hua hai (2026-12-09).
	if s.CancelOnlySimple && !(len(app.Bids) == 1 && app.Bids[0].AtCutOff) {
		return nil, errCancel(http.StatusUnprocessableEntity, "cancel_not_supported", CancelNotSupportedMsg)
	}
	if app.NSETimestamp == nil {
		return nil, errCancel(http.StatusConflict, "cannot_cancel", "This application cannot be cancelled yet.")
	}
	var bids []eipo.BidRequest
	for _, b := range app.Bids {
		if b.RefNo == nil || b.Status == nil || *b.Status != "success" {
			continue // NSE par jo bid lagi hi nahi use cancel nahi
		}
		br := eipo.BidRequest{ActivityType: "cancel", BidReferenceNumber: *b.RefNo, Quantity: b.Quantity,
			AtCutOff: b.AtCutOff, Amount: formatPaise(b.AmountPaise), Remark: bidRemark(app, int(b.No))}
		if !b.AtCutOff && b.PricePaise != nil {
			br.Price = formatPaise(*b.PricePaise)
		}
		bids = append(bids, br)
	}
	if len(bids) == 0 {
		return nil, errCancel(http.StatusConflict, "cannot_cancel", "This application has no bids to cancel.")
	}

	m, err := s.Masters.Get(ctx, app.Symbol)
	if err != nil {
		s.log().WarnContext(ctx, "cancel: ipomaster unavailable", nseErr(err)...)
		return nil, apierr.ServiceUnavailable("NSE IPO data is unavailable right now. Try again shortly.", nil)
	}
	if m == nil {
		return nil, errValidation([]FieldError{{Field: "id", Code: "not_open_on_nse"}})
	}
	if code := windowError(m, app.CaCode, s.now()); code != "" {
		return nil, errValidation([]FieldError{{Field: "id", Code: code}})
	}

	enc, err := s.Store.InvestorEnc(ctx, userID, app.ID)
	if err != nil {
		return nil, s.dbErr(ctx, "investor", err)
	}
	plain, err := s.Keys.Open(app.ID, enc)
	if err != nil {
		s.log().ErrorContext(ctx, "investor_enc open failed", "application_id", app.ID)
		return nil, apierr.Internal()
	}
	var inv Investor
	if err := json.Unmarshal(plain, &inv); err != nil {
		return nil, apierr.Internal()
	}

	// Pehle durable nishan, phir NSE.
	now := s.now()
	if err := s.Store.SetCancelRequested(ctx, app.ID, &now); err != nil {
		return nil, s.dbErr(ctx, "cancel requested", err)
	}
	s.event(ctx, app.ID, "nse.cancel.request", 0, map[string]any{"bids": len(bids)})

	req := &eipo.AddRequest{
		Symbol: app.Symbol, ApplicationNumber: app.Number, Category: "IND", Timestamp: *app.NSETimestamp,
		ClientName: eipo.NewSensitive(inv.ClientName), Depository: inv.Depository, DPID: eipo.NewSensitive(inv.DPID),
		ClientBenID: eipo.NewSensitive(inv.ClientBenID), PAN: eipo.NewSensitive(inv.PAN), UPI: eipo.NewSensitive(inv.UPI),
		Bids: bids,
	}
	bg := context.WithoutCancel(ctx)
	nctx, cancel := context.WithTimeout(bg, addTimeout)
	defer cancel()
	t, err := s.NSE.AddTransaction(nctx, req)
	switch {
	case err == nil:
		s.event(bg, app.ID, "nse.cancel.response", 200, transactionEvent(t))
		bidReason, bidFailed := cancelBidFailed(t, app.Bids)
		if !t.Succeeded() || bidFailed || bidsLeft(t, app.Bids) {
			// NSE ne mana kiya: application waisi hi.
			_ = s.Store.SetCancelRequested(bg, app.ID, nil)
			s.log().WarnContext(bg, "eipo cancel refused by NSE", "application_id", app.ID,
				"nse_reason_code", t.ReasonCode.Raw(), "nse_reason", eipo.CleanReason(string(t.Reason)))
			msg := "NSE did not cancel the application."
			if r := reasonOf(string(t.Reason)); r != nil {
				msg += " " + *r
			}
			if bidReason != "" && !strings.Contains(msg, bidReason) {
				msg += " " + bidReason
			}
			return nil, errCancel(http.StatusConflict, "cancel_rejected", msg)
		}
		o := outcomeFrom(t, app.Bids)
		o.Status = "cancelled"
		if err := s.Store.SaveOutcome(bg, app.ID, o, s.now()); err != nil {
			s.log().ErrorContext(bg, "save cancel failed", "application_id", app.ID, "error_type", errType(err))
		}
		s.log().InfoContext(bg, "eipo cancel accepted by NSE", "application_id", app.ID)
		s.verifyCancel(bg, app)
	case eipo.NotSent(err) || errors.Is(err, eipo.ErrRejected):
		_ = s.Store.SetCancelRequested(bg, app.ID, nil)
		d := nseDiag(err)
		d["not_sent"] = eipo.NotSent(err)
		s.event(bg, app.ID, "nse.cancel.rejected", nseHTTP(err), d)
		s.log().WarnContext(bg, "eipo cancel rejected", append([]any{"application_id", app.ID}, nseErr(err)...)...)
		return nil, errCancel(http.StatusServiceUnavailable, "cancel_not_sent", "NSE could not take the cancel request. Try again.")
	default:
		s.event(bg, app.ID, "nse.cancel.unknown", nseHTTP(err), nseDiag(err))
		s.log().WarnContext(bg, "eipo cancel outcome unknown", append([]any{"application_id", app.ID}, nseErr(err)...)...)
	}
	fresh, err := s.Store.Get(bg, userID, app.ID)
	if err != nil {
		return &CancelResult{App: app, Pending: true}, nil
	}
	return &CancelResult{App: fresh, Pending: fresh.Status != "cancelled"}, nil
}

// cancelBidFailed: jawab me hamari koi bid "failed" hai (application "success" ho tab bhi cancel
// nahi maana jaata). reason = us bid ka NSE reason (saaf kiya hua).
func cancelBidFailed(t *eipo.Transaction, ours []StoredBid) (reason string, failed bool) {
	refs := map[int64]bool{}
	for _, b := range ours {
		if b.RefNo != nil {
			refs[*b.RefNo] = true
		}
	}
	for _, rb := range t.Bids {
		ref, ok := rb.BidReferenceNumber.Int64()
		if ok && refs[ref] && strings.EqualFold(strings.TrimSpace(string(rb.Status)), "failed") {
			if r := reasonOf(string(rb.Reason)); r != nil {
				return *r, true
			}
			return "", true
		}
	}
	return "", false
}

// verifyCancel: cancel "success" ke baad EK transactions/fetch (sirf padhna); jawab ka masked roop
// application_events me (nse.cancel.verify), taaki NSE par bid ka asli haal dikhe. Row nahi badalta.
func (s *Service) verifyCancel(ctx context.Context, app *Application) {
	if s.DryRun || app.DryRun {
		return
	}
	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	rows, err := s.NSE.FetchTransactions(fctx, app.Symbol, app.Number)
	switch {
	case errors.Is(err, eipo.ErrNoRecords):
		s.event(ctx, app.ID, "nse.cancel.verify", 200, map[string]any{"no_records": true})
	case err != nil:
		s.event(ctx, app.ID, "nse.cancel.verify", nseHTTP(err), nseDiag(err))
	default:
		d := map[string]any{"rows": len(rows), "found": false}
		for i := range rows {
			if string(rows[i].ApplicationNumber) == app.Number {
				d = transactionEvent(&rows[i])
				d["found"], d["bids_left"] = true, bidsLeft(&rows[i], app.Bids)
			}
		}
		s.event(ctx, app.ID, "nse.cancel.verify", 200, d)
	}
}

// bidsLeft: NSE jawab me hamari koi bid ab bhi "success" hai (yaani cancel nahi hui).
func bidsLeft(t *eipo.Transaction, ours []StoredBid) bool {
	refs := map[int64]bool{}
	for _, b := range ours {
		if b.RefNo != nil {
			refs[*b.RefNo] = true
		}
	}
	for _, rb := range t.Bids {
		ref, ok := rb.BidReferenceNumber.Int64()
		if ok && refs[ref] && strings.EqualFold(strings.TrimSpace(string(rb.Status)), "success") &&
			!strings.EqualFold(string(rb.ActivityType), "cancel") {
			return true
		}
	}
	return false
}
