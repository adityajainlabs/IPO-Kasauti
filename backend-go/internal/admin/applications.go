package admin

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
)

// AppFilter: admin ki applications list. Khaali field = koi rok nahi.
type AppFilter struct {
	IPOID, Status, Query string
	Limit, Offset        int
}

// App: ek application, admin ke liye. PAN/UPI sirf masked (investor_enc kabhi nahi khulta).
// Store ki row hi jawab hai (30 fields ka dobara mapping nahi).
type App struct {
	ID                string     `db:"id" json:"id"`
	UserID            string     `db:"user_id" json:"user_id"`
	IPOID             string     `db:"ipo_id" json:"ipo_id"`
	CompanyName       string     `db:"company_name" json:"company_name"`
	Symbol            string     `db:"symbol" json:"symbol"`
	ApplicationNumber string     `db:"application_number" json:"application_number"`
	Status            string     `db:"status" json:"status"`
	DryRun            bool       `db:"dry_run" json:"dry_run"`
	CaCode            string     `db:"ca_code" json:"ca_code"`
	Amount            float64    `db:"amount" json:"amount"`
	Quantity          *int64     `db:"quantity" json:"quantity" doc:"Sabse badi bid ki quantity"`
	PANMasked         string     `db:"pan_masked" json:"pan_masked"`
	UPIMasked         string     `db:"upi_masked" json:"upi_masked"`
	FailCode          *string    `db:"fail_code" json:"fail_code"`
	QueuedFor         *string    `db:"queued_for" json:"queued_for" doc:"YYYY-MM-DD"`
	SentAt            *time.Time `db:"sent_at" json:"sent_at"`
	NSEStatus         *string    `db:"nse_status" json:"nse_status"`
	NSEReasonCode     *int32     `db:"nse_reason_code" json:"nse_reason_code"`
	NSEReason         *string    `db:"nse_reason" json:"nse_reason"`
	NSECheckedAt      *time.Time `db:"nse_checked_at" json:"nse_checked_at"`
	DPVerStatus       *string    `db:"dp_ver_status" json:"dp_ver_status" doc:"P / S / F"`
	DPVerReason       *string    `db:"dp_ver_reason" json:"dp_ver_reason"`
	UPIPaymentStatus  *int32     `db:"upi_payment_status" json:"upi_payment_status"`
	UPIPayReason      *string    `db:"upi_pay_reason" json:"upi_pay_reason"`
	UPIAmtBlocked     *float64   `db:"upi_amt_blocked" json:"upi_amt_blocked"`
	AllottedQuantity  *int64     `db:"allotted_quantity" json:"allotted_quantity"`
	AllotmentPrice    *float64   `db:"allotment_price" json:"allotment_price"`
	AllotmentChecked  *time.Time `db:"allotment_checked_at" json:"allotment_checked_at"`
	CancelRequestedAt *time.Time `db:"cancel_requested_at" json:"cancel_requested_at"`
	CreatedAt         time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt         time.Time  `db:"updated_at" json:"updated_at"`
	Total             int64      `db:"total" json:"-"`
}

type AppBid struct {
	BidNo              int16    `db:"bid_no" json:"bid_no"`
	ActivityType       string   `db:"activity_type" json:"activity_type"`
	BidReferenceNumber *string  `db:"bid_reference_number" json:"bid_reference_number"`
	Quantity           int64    `db:"quantity" json:"quantity"`
	AtCutOff           bool     `db:"at_cut_off" json:"at_cut_off"`
	Price              *float64 `db:"price" json:"price"`
	Amount             float64  `db:"amount" json:"amount"`
	Status             *string  `db:"status" json:"status"`
	ReasonCode         *int32   `db:"reason_code" json:"reason_code"`
	Reason             *string  `db:"reason" json:"reason"`
	Remark             *string  `db:"remark" json:"remark"`
}

// AppEvent: application_events ki row (payload me PAN/UPI pehle se masked).
type AppEvent struct {
	ID         int64          `db:"id" json:"id"`
	Kind       string         `db:"kind" json:"kind"`
	HTTPStatus *int16         `db:"http_status" json:"http_status"`
	Payload    map[string]any `db:"payload" json:"payload"`
	CreatedAt  time.Time      `db:"created_at" json:"created_at"`
}

type AppDetail struct {
	App
	Bids   []AppBid   `json:"bids"`
	Events []AppEvent `json:"events" doc:"Aakhri 100, naye pehle"`
}

// AppStore: applications padhna. Store se alag taaki purane fakes na tootein.
type AppStore interface {
	ListApplications(ctx context.Context, f AppFilter) (apps []App, total int64, counts map[string]int64, err error)
	GetApplication(ctx context.Context, id string) (*AppDetail, error)
}

const appSelect = `select a.id::text as id, a.user_id::text as user_id, a.ipo_id::text as ipo_id,
	coalesce(p.company_name, '') as company_name, a.symbol, a.application_number, a.status, a.dry_run, a.ca_code,
	a.amount::float8 as amount, (select max(b.quantity) from public.application_bids b where b.application_id = a.id) as quantity,
	'XXXXXX' || a.pan_last4 as pan_masked, a.upi_masked, a.fail_code, to_char(a.queued_for, 'YYYY-MM-DD') as queued_for,
	a.sent_at, a.nse_status, a.nse_reason_code, a.nse_reason, a.nse_checked_at, a.dp_ver_status, a.dp_ver_reason,
	a.upi_payment_status, a.upi_pay_reason, a.upi_amt_blocked::float8 as upi_amt_blocked, a.allotted_quantity,
	a.allotment_price::float8 as allotment_price, a.allotment_checked_at, a.cancel_requested_at, a.created_at, a.updated_at`

// $1 ipo, $2 search (application number ka hissa, symbol, ya PAN ke aakhri 4).
const appWhere = ` from public.applications a left join public.ipo_public p on p.id = a.ipo_id
	where ($1::text = '' or a.ipo_id = nullif($1::text, '')::uuid)
	  and ($2::text = '' or a.application_number like '%' || $2::text || '%' or a.symbol = $2::text or a.pan_last4 = $2::text)`

func (s *PGStore) ListApplications(ctx context.Context, f AppFilter) ([]App, int64, map[string]int64, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	q := strings.ToUpper(f.Query)
	// Ginti status filter ke bina: tabs par har status ka number dikhe.
	rows, err := s.Pool.Query(ctx, `select a.status, count(*)`+appWhere+` group by a.status`, f.IPOID, q)
	if err != nil {
		return nil, 0, nil, err
	}
	counts := map[string]int64{}
	var st string
	var n int64
	if _, err := pgx.ForEachRow(rows, []any{&st, &n}, func() error { counts[st] = n; return nil }); err != nil {
		return nil, 0, nil, err
	}
	// shortcut: offset paging, kuch hazaar applications tak theek; lakhs par keyset (created_at, id) karo.
	rows, err = s.Pool.Query(ctx, appSelect+`, count(*) over() as total`+appWhere+`
		and ($3::text = '' or a.status = $3::text)
		order by a.created_at desc, a.id limit $4 offset $5`, f.IPOID, q, f.Status, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, nil, err
	}
	apps, err := pgx.CollectRows(rows, pgx.RowToStructByName[App])
	if err != nil {
		return nil, 0, nil, err
	}
	total := counts[f.Status]
	if f.Status == "" {
		for _, c := range counts {
			total += c
		}
	}
	return apps, total, counts, nil
}

func (s *PGStore) GetApplication(ctx context.Context, id string) (*AppDetail, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, appSelect+`, 0::bigint as total
		from public.applications a left join public.ipo_public p on p.id = a.ipo_id where a.id = $1::uuid`, id)
	if err != nil {
		return nil, err
	}
	app, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[App])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &AppDetail{App: app}
	rows, err = s.Pool.Query(ctx, `select bid_no, activity_type, bid_reference_number::text as bid_reference_number, quantity,
		at_cut_off, price::float8 as price, amount::float8 as amount, status, reason_code, reason, remark
		from public.application_bids where application_id = $1::uuid order by bid_no`, id)
	if err != nil {
		return nil, err
	}
	if d.Bids, err = pgx.CollectRows(rows, pgx.RowToStructByName[AppBid]); err != nil {
		return nil, err
	}
	rows, err = s.Pool.Query(ctx, `select id, kind, http_status, payload, created_at
		from public.application_events where application_id = $1::uuid order by id desc limit 100`, id)
	if err != nil {
		return nil, err
	}
	if d.Events, err = pgx.CollectRows(rows, pgx.RowToStructByName[AppEvent]); err != nil {
		return nil, err
	}
	return d, nil
}

var (
	appStatuses = map[string]bool{"": true, "queued": true, "submitting": true, "pending": true, "submitted": true,
		"failed": true, "cancelled": true}
	appQueryRe = regexp.MustCompile(`^[A-Za-z0-9&_-]{0,16}$`)
)

type listAppsInput struct {
	IPOID  string `query:"ipo_id" doc:"Sirf is IPO ki (ipo_public id)"`
	Status string `query:"status" doc:"queued | submitting | pending | submitted | failed | cancelled"`
	Q      string `query:"q" doc:"Application number ka hissa, symbol, ya PAN ke aakhri 4"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
	Offset int    `query:"offset" minimum:"0" default:"0"`
}

// AppList: GET /admin/applications ka jawab.
type AppList struct {
	Items  []App            `json:"items"`
	Total  int64            `json:"total" doc:"Filter se milti kul applications"`
	Counts map[string]int64 `json:"counts" doc:"Status ke hisaab se ginti (status filter ke bina)"`
}

type listAppsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[AppList]
}

type getAppInput struct {
	ID string `path:"id"`
}

type getAppOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[AppDetail]
}

func registerApplications(g huma.API, service func() (*Service, error)) {
	apps := func() (*Service, AppStore, error) {
		s, err := service()
		if err != nil {
			return nil, nil, err
		}
		st, ok := s.Store.(AppStore)
		if !ok {
			return nil, nil, apierr.New(http.StatusServiceUnavailable, "admin_not_configured", "Admin is not configured.", nil)
		}
		return s, st, nil
	}

	huma.Register(g, huma.Operation{
		OperationID: "admin-list-applications", Method: http.MethodGet, Path: "/applications",
		Summary: "All applications (every user), newest first", Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listAppsInput) (*listAppsOutput, error) {
		s, st, err := apps()
		if err != nil {
			return nil, err
		}
		f := AppFilter{IPOID: strings.ToLower(strings.TrimSpace(in.IPOID)), Status: in.Status, Query: strings.TrimSpace(in.Q),
			Limit: in.Limit, Offset: in.Offset}
		var bad []apply.FieldError
		if f.IPOID != "" && !uuidRe.MatchString(f.IPOID) {
			bad = append(bad, apply.FieldError{Field: "ipo_id", Code: "invalid_ipo_id"})
		}
		if !appStatuses[f.Status] {
			bad = append(bad, apply.FieldError{Field: "status", Code: "invalid_status"})
		}
		if !appQueryRe.MatchString(f.Query) {
			bad = append(bad, apply.FieldError{Field: "q", Code: "invalid_query"})
		}
		if bad != nil {
			return nil, apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.", bad)
		}
		if f.Limit == 0 {
			f.Limit = 50
		}
		items, total, counts, err := st.ListApplications(ctx, f)
		if err != nil {
			return nil, s.dbErr(ctx, "list applications", err)
		}
		if items == nil {
			items = []App{}
		}
		return &listAppsOutput{CacheControl: noStore, Body: apierr.Envelope[AppList]{
			Data: AppList{Items: items, Total: total, Counts: counts}}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-get-application", Method: http.MethodGet, Path: "/applications/{id}",
		Summary: "One application with its bids and events", Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, in *getAppInput) (*getAppOutput, error) {
		s, st, err := apps()
		if err != nil {
			return nil, err
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		if !uuidRe.MatchString(id) {
			return nil, apierr.NotFound("Application not found.")
		}
		d, err := st.GetApplication(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil, apierr.NotFound("Application not found.")
		}
		if err != nil {
			return nil, s.dbErr(ctx, "get application", err)
		}
		return &getAppOutput{CacheControl: noStore, Body: apierr.Envelope[AppDetail]{Data: *d}}, nil
	})
}
