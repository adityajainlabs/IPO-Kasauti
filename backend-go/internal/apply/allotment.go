package apply

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// allotmentRecheck: ek application par allotment/fetch 5 min me ek baar (NSE: 10/s per session).
const allotmentRecheck = 5 * time.Minute

// AllotmentView: GET /applications/{id}/allotment.
type AllotmentView struct {
	Status           string     `json:"status" enum:"allotted,not_allotted,not_available" doc:"not_available = NSE ke paas abhi nateeja nahi"`
	AllottedQuantity *int64     `json:"allotted_quantity" nullable:"true"`
	Price            *float64   `json:"price" nullable:"true"`
	Amount           *float64   `json:"amount" nullable:"true" doc:"allotted_quantity x price"`
	CheckedAt        *time.Time `json:"checked_at" nullable:"true"`
	DryRun           bool       `json:"dry_run" doc:"true = nakli nateeja (NSE ko nahi poocha)"`
}

// allotmentView: saved columns se.
func allotmentView(a *Application) AllotmentView {
	v := AllotmentView{Status: "not_available", CheckedAt: a.AllotmentCheckedAt, DryRun: a.DryRun}
	if a.AllottedQuantity == nil {
		return v
	}
	v.AllottedQuantity = a.AllottedQuantity
	v.Status = "not_allotted"
	if *a.AllottedQuantity > 0 {
		v.Status = "allotted"
	}
	if a.AllotmentPaise != nil {
		p := paiseRupees(*a.AllotmentPaise)
		amt := paiseRupees(*a.AllotmentPaise * *a.AllottedQuantity)
		v.Price, v.Amount = &p, &amt
	}
	return v
}

// Allotment: apni submitted application ka nateeja. NSE allotment/fetch (5 min me ek baar), save.
// Mil chuka nateeja dobara nahi poocha jaata.
func (s *Service) Allotment(ctx context.Context, u auth.User, id string) (*AllotmentView, error) {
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
	if app.Status != "submitted" {
		return nil, apierr.New(http.StatusConflict, "no_allotment", "Only a submitted application has an allotment.", nil)
	}
	now := s.now()
	if app.AllottedQuantity != nil || (app.AllotmentCheckedAt != nil && now.Sub(*app.AllotmentCheckedAt) < allotmentRecheck) {
		v := allotmentView(app)
		return &v, nil
	}

	var qty, price *int64
	if app.DryRun {
		// Nakli: pehli bid poori allot, usi bid ke bhav par. NSE ko kuch nahi.
		if len(app.Bids) > 0 && app.Bids[0].Quantity > 0 {
			q, p := app.Bids[0].Quantity, app.Bids[0].AmountPaise/app.Bids[0].Quantity
			qty, price = &q, &p
		}
	} else {
		bg := context.WithoutCancel(ctx)
		fctx, cancel := context.WithTimeout(bg, fetchTimeout)
		defer cancel()
		rows, err := s.NSE.FetchAllotment(fctx, app.Symbol, app.Number)
		if err != nil {
			s.log().WarnContext(bg, "eipo allotment fetch failed", append([]any{"application_id", app.ID}, nseErr(err)...)...)
			return nil, apierr.ServiceUnavailable("Allotment could not be checked right now. Try again later.", nil)
		}
		for i := range rows {
			if string(rows[i].ApplicationNumber) == app.Number {
				qty, price = allotmentValues(&rows[i])
				break
			}
		}
		s.event(bg, app.ID, "nse.allotment.fetch", 200, map[string]any{"found": qty != nil, "allotted_quantity": qty})
	}
	if err := s.Store.SaveAllotment(context.WithoutCancel(ctx), app.ID, qty, price, now); err != nil {
		return nil, s.dbErr(ctx, "save allotment", err)
	}
	app.AllottedQuantity, app.AllotmentPaise, app.AllotmentCheckedAt = qty, price, &now
	v := allotmentView(app)
	return &v, nil
}

// allotmentValues: NSE row -> (quantity, price paise). Galat quantity = nil (nateeja nahi maana).
func allotmentValues(r *eipo.Allotment) (*int64, *int64) {
	q, ok := r.AllotedQuantity.Int64()
	if !ok || q < 0 {
		return nil, nil
	}
	var price *int64
	if p, ok := numberPaise(r.Price); ok {
		price = &p
	}
	return &q, price
}
