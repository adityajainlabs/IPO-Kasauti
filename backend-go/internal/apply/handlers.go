package apply

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

// NSEView: NSE ka jawab, app ke liye.
type NSEView struct {
	Status           *string    `json:"status" nullable:"true" doc:"success | failed (NSE)"`
	ReasonCode       *int32     `json:"reason_code" nullable:"true"`
	Reason           *string    `json:"reason" nullable:"true"`
	DPVerification   *string    `json:"dp_verification" nullable:"true" doc:"pending | success | failed (dpVerStatusFlag P/S/F)"`
	DPVerFailCode    *string    `json:"dp_ver_fail_code" nullable:"true"`
	DPVerReason      *string    `json:"dp_ver_reason" nullable:"true"`
	UPIPaymentStatus *int32     `json:"upi_payment_status" nullable:"true" doc:"NSE upiPaymentStatusFlag (docs/apply.md)"`
	UPIAmountBlocked *float64   `json:"upi_amount_blocked" nullable:"true"`
	PaymentState     *string    `json:"payment_state" nullable:"true" enum:"mandate_pending,blocked,failed,released" doc:"UPI payment ka haal (status submitted, ya NSE par cancelled): blocked = mandate approve, paisa block; released = cancel ke baad paisa unblock ho gaya"`
	CheckedAt        *time.Time `json:"checked_at" nullable:"true"`
}

// BidView: ek bid.
type BidView struct {
	BidNo              int16    `json:"bid_no"`
	Quantity           int64    `json:"quantity"`
	AtCutOff           bool     `json:"at_cut_off"`
	Price              *float64 `json:"price" nullable:"true" doc:"cut-off par null"`
	Amount             float64  `json:"amount"`
	BidReferenceNumber *string  `json:"bid_reference_number" nullable:"true"`
	Status             *string  `json:"status" nullable:"true"`
	ReasonCode         *int32   `json:"reason_code" nullable:"true"`
	Reason             *string  `json:"reason" nullable:"true"`
}

// ApplicationView: GET/POST ka jawab. PAN/UPI sirf masked.
type ApplicationView struct {
	ID                string        `json:"id"`
	ApplicationNumber string        `json:"application_number"`
	IPOID             string        `json:"ipo_id"`
	Symbol            string        `json:"symbol"`
	Status            string        `json:"status" enum:"queued,submitting,pending,submitted,failed,cancelled" doc:"queued = bidding khulne par bheji jaayegi (NSE ko abhi nahi)"`
	QueuedFor         *string       `json:"queued_for" nullable:"true" doc:"YYYY-MM-DD: queued application kis bidding din bheji jaayegi"`
	Message           *string       `json:"message" nullable:"true" doc:"queued par user ke liye sandesh"`
	FailCode          *string       `json:"fail_code" nullable:"true" doc:"queue se bhejne se pehle ki jaanch fail (jaise price_band_changed)"`
	DryRun            bool          `json:"dry_run" doc:"true = NSE ko nahi bheja (APPLY_DRY_RUN)"`
	Category          string        `json:"category"`
	CaCode            string        `json:"ca_code" doc:"RETAIL | INDIV | NIB"`
	Amount            float64       `json:"amount" doc:"Sabse badi bid ka amount (UPI block)"`
	PANMasked         string        `json:"pan_masked"`
	UPIMasked         string        `json:"upi_masked"`
	UPI               *string       `json:"upi" nullable:"true" doc:"Poora UPI ID, sirf GET /applications/{id} me (apni application); baaki jagah null"`
	NSE               NSEView       `json:"nse"`
	CancelRequestedAt *time.Time    `json:"cancel_requested_at" nullable:"true" doc:"cancel NSE ko bheja gaya, jawab pakka hone tak"`
	Allotment         AllotmentView `json:"allotment"`
	Bids              []BidView     `json:"bids"`
	CreatedAt         time.Time     `json:"created_at"`
	UpdatedAt         time.Time     `json:"updated_at"`
}

var dpVerNames = map[string]string{"P": "pending", "S": "success", "F": "failed"}

// View: Application -> JSON.
func View(a *Application) ApplicationView {
	v := ApplicationView{
		ID: a.ID, ApplicationNumber: a.Number, IPOID: a.IPOID, Symbol: a.Symbol, Status: a.Status, DryRun: a.DryRun,
		Category: "IND", CaCode: a.CaCode, Amount: paiseRupees(a.AmountPaise), PANMasked: maskPAN(a.PANLast4),
		UPIMasked: a.UPIMasked, CancelRequestedAt: a.CancelRequestedAt, Allotment: allotmentView(a), CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, Bids: []BidView{},
		NSE: NSEView{Status: a.NSEStatus, ReasonCode: a.NSEReasonCode, Reason: a.NSEReason,
			DPVerFailCode: a.DPVerFailCode, DPVerReason: a.DPVerReason, UPIPaymentStatus: a.UPIPaymentStatus,
			CheckedAt: a.NSECheckedAt},
	}
	if a.QueuedFor != nil {
		d := a.QueuedFor.Format("2006-01-02") // date: pgx UTC aadhi raat deta hai
		v.QueuedFor = &d
	}
	if a.Status == "queued" {
		msg := QueuedMessage
		v.Message = &msg
	}
	v.FailCode = a.FailCode
	if a.DPVerStatus != nil {
		s := dpVerNames[*a.DPVerStatus]
		v.NSE.DPVerification = &s
	}
	// submitted, ya NSE par cancel hui (released = paisa unblock ho gaya).
	if (a.Status == "submitted" || (a.Status == "cancelled" && a.CancelRequestedAt != nil)) && !a.DryRun {
		ps := PaymentState(a.UPIPaymentStatus)
		v.NSE.PaymentState = &ps
	}
	if a.UPIAmtBlockedPaise != nil {
		r := paiseRupees(*a.UPIAmtBlockedPaise)
		v.NSE.UPIAmountBlocked = &r
	}
	for _, b := range a.Bids {
		bv := BidView{BidNo: b.No, Quantity: b.Quantity, AtCutOff: b.AtCutOff, Amount: paiseRupees(b.AmountPaise),
			Status: b.Status, ReasonCode: b.ReasonCode, Reason: b.Reason}
		if b.PricePaise != nil {
			p := paiseRupees(*b.PricePaise)
			bv.Price = &p
		}
		if b.RefNo != nil {
			r := strconv.FormatInt(*b.RefNo, 10) // 16 ank: JS number me na toote
			bv.BidReferenceNumber = &r
		}
		v.Bids = append(v.Bids, bv)
	}
	return v
}

type submitInput struct {
	IdempotencyKey string `header:"Idempotency-Key" required:"true" doc:"8-64 [A-Za-z0-9_-]; har naye apply par nayi, retry par wahi"`
	Body           ApplyBody
}

type submitOutput struct {
	Status       int
	Replayed     string `header:"Idempotent-Replayed"`
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[ApplicationView]
}

type getInput struct {
	ID string `path:"id" format:"uuid"`
}

type oneOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[ApplicationView]
}

type listOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[[]ApplicationView]
}

// Register: protected group par /applications. svc nil = 403 apply_disabled.
func Register(g huma.API, svc func() *Service) {
	user := func(ctx context.Context) (auth.User, error) {
		u, ok := auth.FromContext(ctx)
		if !ok {
			return u, apierr.New(http.StatusUnauthorized, "unauthorized", "Sign in again.", nil)
		}
		return u, nil
	}
	errs := []int{http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusServiceUnavailable}

	huma.Register(g, huma.Operation{
		OperationID: "create-application", Method: http.MethodPost, Path: "/applications",
		Summary: "Apply for an IPO (UPI)", Tags: []string{"applications"}, MaxBodyBytes: 16 * 1024,
		DefaultStatus: http.StatusCreated,
		Errors:        append(errs, http.StatusConflict, http.StatusTooManyRequests, http.StatusInternalServerError),
	}, func(ctx context.Context, in *submitInput) (*submitOutput, error) {
		u, err := user(ctx)
		if err != nil {
			return nil, err
		}
		r, err := svc().Submit(ctx, u, in.IdempotencyKey, in.Body)
		if err != nil {
			return nil, err
		}
		out := &submitOutput{Status: http.StatusCreated, CacheControl: "private, no-store",
			Body: apierr.Envelope[ApplicationView]{Data: View(r.App)}}
		switch {
		case r.Replayed:
			out.Status, out.Replayed = http.StatusOK, "true"
		case r.App.Status == "pending" || r.App.Status == "queued":
			out.Status = http.StatusAccepted
		}
		return out, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "list-applications", Method: http.MethodGet, Path: "/applications",
		Summary: "My applications (latest 50)", Tags: []string{"applications"}, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		u, err := user(ctx)
		if err != nil {
			return nil, err
		}
		apps, err := svc().List(ctx, u)
		if err != nil {
			return nil, err
		}
		views := make([]ApplicationView, 0, len(apps))
		for i := range apps {
			views = append(views, View(&apps[i]))
		}
		return &listOutput{CacheControl: "private, no-store", Body: apierr.Envelope[[]ApplicationView]{Data: views}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "get-application", Method: http.MethodGet, Path: "/applications/{id}",
		Summary: "One application (refreshes from NSE when pending)", Tags: []string{"applications"},
		Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *getInput) (*oneOutput, error) {
		u, err := user(ctx)
		if err != nil {
			return nil, err
		}
		app, err := svc().Get(ctx, u, in.ID)
		if err != nil {
			return nil, err
		}
		v := View(app)
		v.UPI = svc().upi(ctx, u, app)
		return &oneOutput{CacheControl: "private, no-store", Body: apierr.Envelope[ApplicationView]{Data: v}}, nil
	})
}

type cancelOutput struct {
	Status       int
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[ApplicationView]
}

// RegisterCancel: POST /applications/{id}/cancel (CANCEL_ENABLED; band = 403 cancel_disabled).
func RegisterCancel(g huma.API, svc func() *Service) {
	huma.Register(g, huma.Operation{
		OperationID: "cancel-application", Method: http.MethodPost, Path: "/applications/{id}/cancel",
		Summary: "Cancel an application (whole application, all bids)", Tags: []string{"applications"},
		Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity,
			http.StatusServiceUnavailable},
	}, func(ctx context.Context, in *getInput) (*cancelOutput, error) {
		u, ok := auth.FromContext(ctx)
		if !ok {
			return nil, apierr.New(http.StatusUnauthorized, "unauthorized", "Sign in again.", nil)
		}
		r, err := svc().Cancel(ctx, u, in.ID)
		if err != nil {
			return nil, err
		}
		out := &cancelOutput{Status: http.StatusOK, CacheControl: "private, no-store",
			Body: apierr.Envelope[ApplicationView]{Data: View(r.App)}}
		if r.Pending {
			out.Status = http.StatusAccepted
		}
		return out, nil
	})
}

type allotmentOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[AllotmentView]
}

// RegisterAllotment: GET /applications/{id}/allotment.
func RegisterAllotment(g huma.API, svc func() *Service) {
	huma.Register(g, huma.Operation{
		OperationID: "get-application-allotment", Method: http.MethodGet, Path: "/applications/{id}/allotment",
		Summary: "Allotment result of an application (NSE allotment/fetch)", Tags: []string{"applications"},
		Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable},
	}, func(ctx context.Context, in *getInput) (*allotmentOutput, error) {
		u, ok := auth.FromContext(ctx)
		if !ok {
			return nil, apierr.New(http.StatusUnauthorized, "unauthorized", "Sign in again.", nil)
		}
		v, err := svc().Allotment(ctx, u, in.ID)
		if err != nil {
			return nil, err
		}
		return &allotmentOutput{CacheControl: "private, no-store", Body: apierr.Envelope[AllotmentView]{Data: *v}}, nil
	})
}
