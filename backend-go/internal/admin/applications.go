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
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

// AppFilter: admin ki applications list. Khaali field = koi rok nahi.
type AppFilter struct {
	IPOID, UserID, Status, Query string
	Limit, Offset                int
}

// App: ek application, admin ke liye. PAN/UPI sirf masked (investor_enc kabhi nahi khulta).
// Store ki row hi jawab hai (30 fields ka dobara mapping nahi).
type App struct {
	ID                string     `db:"id" json:"id"`
	UserID            string     `db:"user_id" json:"user_id"`
	UserEmail         *string    `db:"user_email" json:"user_email" doc:"Google login ka email (admin_users view)"`
	UserName          *string    `db:"user_name" json:"user_name"`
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
	// ListUsers: admin_users (auth.users ka chhota view) + har user ki applications ki ginti.
	ListUsers(ctx context.Context, q string, limit, offset int) (users []User, total int64, err error)
	// LogAction: admin_audit_log me ek row (admin ka kiya kaam, jaise application.cancel).
	LogAction(ctx context.Context, by, action, ipoID, value string) error
}

// AppActions: NSE wale kaam (apply.Service). Nil = apply band.
type AppActions interface {
	RefreshFor(ctx context.Context, userID, id string) error
	CancelFor(ctx context.Context, userID, id string) (pending bool, err error)
}

// User: ek login kiya hua user. Applications = asli (dry run nahi).
type User struct {
	ID            string     `db:"id" json:"id"`
	Email         *string    `db:"email" json:"email"`
	Name          *string    `db:"name" json:"name"`
	CreatedAt     *time.Time `db:"created_at" json:"created_at"`
	LastSignInAt  *time.Time `db:"last_sign_in_at" json:"last_sign_in_at"`
	Applications  int64      `db:"applications" json:"applications" doc:"Asli (dry run nahi) applications"`
	Submitted     int64      `db:"submitted" json:"submitted"`
	LastAppliedAt *time.Time `db:"last_applied_at" json:"last_applied_at"`
	Total         int64      `db:"total" json:"-"`
}

func (s *PGStore) ListUsers(ctx context.Context, q string, limit, offset int) ([]User, int64, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	// shortcut: offset paging + ilike, kuch hazaar users tak theek.
	rows, err := s.Pool.Query(ctx, `select u.id::text as id, u.email, u.name, u.created_at, u.last_sign_in_at,
		coalesce(a.n, 0) as applications, coalesce(a.sub, 0) as submitted, a.last as last_applied_at, count(*) over() as total
		from public.admin_users u
		left join (select user_id, count(*) filter (where not dry_run) as n,
		                  count(*) filter (where not dry_run and status = 'submitted') as sub, max(created_at) as last
		             from public.applications group by user_id) a on a.user_id = u.id
		where ($1::text = '' or u.email ilike '%' || $1::text || '%' or u.name ilike '%' || $1::text || '%')
		order by a.last desc nulls last, u.created_at desc, u.id limit $2 offset $3`, q, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	users, err := pgx.CollectRows(rows, pgx.RowToStructByName[User])
	if err != nil || len(users) == 0 {
		return nil, 0, err
	}
	return users, users[0].Total, nil
}

func (s *PGStore) LogAction(ctx context.Context, by, action, ipoID, value string) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `insert into public.admin_audit_log (admin_email, action, ipo_id, new_value)
		values ($1, $2, nullif($3, '')::uuid, $4)`, by, action, ipoID, value)
	return err
}

const appSelect = `select a.id::text as id, a.user_id::text as user_id, u.email as user_email, u.name as user_name,
	a.ipo_id::text as ipo_id,
	coalesce(p.company_name, '') as company_name, a.symbol, a.application_number, a.status, a.dry_run, a.ca_code,
	a.amount::float8 as amount, (select max(b.quantity) from public.application_bids b where b.application_id = a.id) as quantity,
	'XXXXXX' || a.pan_last4 as pan_masked, a.upi_masked, a.fail_code, to_char(a.queued_for, 'YYYY-MM-DD') as queued_for,
	a.sent_at, a.nse_status, a.nse_reason_code, a.nse_reason, a.nse_checked_at, a.dp_ver_status, a.dp_ver_reason,
	a.upi_payment_status, a.upi_pay_reason, a.upi_amt_blocked::float8 as upi_amt_blocked, a.allotted_quantity,
	a.allotment_price::float8 as allotment_price, a.allotment_checked_at, a.cancel_requested_at, a.created_at, a.updated_at`

const appFrom = ` from public.applications a left join public.ipo_public p on p.id = a.ipo_id
	left join public.admin_users u on u.id = a.user_id`

// $1 ipo, $2 search (application number ka hissa, symbol, ya PAN ke aakhri 4), $3 user.
const appWhere = appFrom + `
	where ($1::text = '' or a.ipo_id = nullif($1::text, '')::uuid)
	  and ($3::text = '' or a.user_id = nullif($3::text, '')::uuid)
	  and ($2::text = '' or a.application_number like '%' || $2::text || '%' or a.symbol = $2::text or a.pan_last4 = $2::text)`

func (s *PGStore) ListApplications(ctx context.Context, f AppFilter) ([]App, int64, map[string]int64, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	q := strings.ToUpper(f.Query)
	// Ginti status filter ke bina: tabs par har status ka number dikhe.
	rows, err := s.Pool.Query(ctx, `select a.status, count(*)`+appWhere+` group by a.status`, f.IPOID, q, f.UserID)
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
		and ($4::text = '' or a.status = $4::text)
		order by a.created_at desc, a.id limit $5 offset $6`, f.IPOID, q, f.UserID, f.Status, f.Limit, f.Offset)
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
	rows, err := s.Pool.Query(ctx, appSelect+`, 0::bigint as total`+appFrom+` where a.id = $1::uuid`, id)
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
	appQueryRe  = regexp.MustCompile(`^[A-Za-z0-9&_-]{0,16}$`)
	userQueryRe = regexp.MustCompile(`^[A-Za-z0-9@.+ -]{0,64}$`) // % aur _ nahi: ilike me seedha jaata hai
)

type listAppsInput struct {
	IPOID  string `query:"ipo_id" doc:"Sirf is IPO ki (ipo_public id)"`
	UserID string `query:"user_id" doc:"Sirf is user ki (Supabase user id)"`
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
		f := AppFilter{IPOID: strings.ToLower(strings.TrimSpace(in.IPOID)), UserID: strings.ToLower(strings.TrimSpace(in.UserID)), Status: in.Status, Query: strings.TrimSpace(in.Q),
			Limit: in.Limit, Offset: in.Offset}
		var bad []apply.FieldError
		if f.IPOID != "" && !uuidRe.MatchString(f.IPOID) {
			bad = append(bad, apply.FieldError{Field: "ipo_id", Code: "invalid_ipo_id"})
		}
		if f.UserID != "" && !uuidRe.MatchString(f.UserID) {
			bad = append(bad, apply.FieldError{Field: "user_id", Code: "invalid_user_id"})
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

	// action: refresh / cancel. Dono ke baad taaza detail lautta hai.
	action := func(name, summary string, run func(ctx context.Context, s *Service, st AppStore, d *AppDetail) error) {
		huma.Register(g, huma.Operation{
			OperationID: "admin-" + name + "-application", Method: http.MethodPost, Path: "/applications/{id}/" + name,
			Summary: summary, Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
		}, func(ctx context.Context, in *getAppInput) (*getAppOutput, error) {
			s, st, err := apps()
			if err != nil {
				return nil, err
			}
			if s.Actions == nil {
				return nil, apierr.New(http.StatusServiceUnavailable, "apply_disabled", "IPO apply is not enabled on this server.", nil)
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
			if err := run(ctx, s, st, d); err != nil {
				return nil, err
			}
			if fresh, err := st.GetApplication(context.WithoutCancel(ctx), id); err == nil {
				d = fresh
			}
			return &getAppOutput{CacheControl: noStore, Body: apierr.Envelope[AppDetail]{Data: *d}}, nil
		})
	}
	action("refresh", "Re-check one application with NSE (at most once a minute per application)",
		func(ctx context.Context, s *Service, st AppStore, d *AppDetail) error {
			if wait := s.refreshWait(d.ID); wait > 0 {
				return apierr.New(http.StatusTooManyRequests, "refresh_cooldown",
					"This application was refreshed a moment ago. Try again in "+humanWait(wait)+".",
					map[string]any{"retry_after_seconds": waitSeconds(wait)})
			}
			u, _ := auth.FromContext(ctx)
			if err := st.LogAction(ctx, u.Email, "application.refresh", d.IPOID, d.ApplicationNumber); err != nil {
				return s.dbErr(ctx, "audit refresh", err)
			}
			return s.Actions.RefreshFor(ctx, d.UserID, d.ID)
		})
	action("cancel", "Cancel an application on the user's behalf (queued: at once; at NSE: needs CANCEL_ENABLED)",
		func(ctx context.Context, s *Service, st AppStore, d *AppDetail) error {
			u, _ := auth.FromContext(ctx)
			// Pehle audit row; na likhe to cancel bhi nahi.
			if err := st.LogAction(ctx, u.Email, "application.cancel", d.IPOID, d.ApplicationNumber); err != nil {
				return s.dbErr(ctx, "audit cancel", err)
			}
			_, err := s.Actions.CancelFor(ctx, d.UserID, d.ID)
			return err
		})

	huma.Register(g, huma.Operation{
		OperationID: "admin-list-users", Method: http.MethodGet, Path: "/users",
		Summary: "Signed-up users with their application counts", Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listUsersInput) (*listUsersOutput, error) {
		s, st, err := apps()
		if err != nil {
			return nil, err
		}
		q := strings.TrimSpace(in.Q)
		if !userQueryRe.MatchString(q) {
			return nil, apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
				[]apply.FieldError{{Field: "q", Code: "invalid_query"}})
		}
		limit := in.Limit
		if limit == 0 {
			limit = 50
		}
		users, total, err := st.ListUsers(ctx, q, limit, in.Offset)
		if err != nil {
			return nil, s.dbErr(ctx, "list users", err)
		}
		if users == nil {
			users = []User{}
		}
		return &listUsersOutput{CacheControl: noStore, Body: apierr.Envelope[UserList]{Data: UserList{Items: users, Total: total}}}, nil
	})
}

type listUsersInput struct {
	Q      string `query:"q" doc:"Email ya naam ka hissa"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
	Offset int    `query:"offset" minimum:"0" default:"0"`
}

type UserList struct {
	Items []User `json:"items"`
	Total int64  `json:"total"`
}

type listUsersOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[UserList]
}
