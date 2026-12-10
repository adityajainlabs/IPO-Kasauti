package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
)

const (
	defaultIPOLimit   = 100
	defaultAuditLimit = 50
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Service: admin ka kaam. DefaultPrefix = APPLICATION_NUMBER_PREFIX (apply band ho to khaali).
type Service struct {
	Store         Store
	Actions       AppActions // nil = apply band (refresh/cancel 503)
	DefaultPrefix string
	Logos         LogoStore // nil = STORAGE_* nahi (logo upload 503)
	Jobs          JobsAPI   // nil = JOBS_ENABLED nahi (503 jobs_disabled)
	Log           *slog.Logger
	// Now: tests ke liye. nil = asli ghadi.
	Now func() time.Time

	refreshMu sync.Mutex
	refreshAt map[string]time.Time
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (s *Service) dbErr(ctx context.Context, op string, err error) error {
	s.log().ErrorContext(ctx, "admin db error", "op", op, "error_type", fmt.Sprintf("%T", err))
	return apierr.DatabaseUnavailable()
}

// IPOView: GET /admin/ipos ki ek row.
type IPOView struct {
	ID                      string      `json:"id" format:"uuid"`
	CompanyName             string      `json:"company_name"`
	Symbol                  *string     `json:"symbol" nullable:"true"`
	Status                  string      `json:"status"`
	OpenDate                *string     `json:"open_date" nullable:"true" doc:"YYYY-MM-DD"`
	CloseDate               *string     `json:"close_date" nullable:"true" doc:"YYYY-MM-DD"`
	ApplicationNumberPrefix *string     `json:"application_number_prefix" nullable:"true" doc:"Is IPO ka override; null = default"`
	DefaultPrefix           *string     `json:"default_prefix" nullable:"true" doc:"APPLICATION_NUMBER_PREFIX; null = set nahi"`
	EffectivePrefix         *string     `json:"effective_prefix" nullable:"true" doc:"Nayi applications par yahi lagega"`
	RealApplications        int64       `json:"real_applications" doc:"Asli (dry run nahi) applications"`
	SubmittedApplications   int64       `json:"submitted_applications" doc:"Inme se NSE par submitted"`
	QueuedApplications      int64       `json:"queued_applications" doc:"Asli, abhi queue me (bidding khulne par jaayengi)"`
	Series                  *SeriesView `json:"series" doc:"Application number series; null = series nahi (prefix + sequence)"`
	LogoURL                 *string     `json:"logo_url" nullable:"true" doc:"Storage ka public URL; null = logo nahi"`
	CompanyWebsite          *string     `json:"company_website" nullable:"true"`
}

// SeriesView: IPO ki number series ka haal.
type SeriesView struct {
	Start     string  `json:"start" doc:"Pehla number, jaise JBL121690001"`
	End       string  `json:"end" doc:"Aakhri number, jaise JBL121691001"`
	Next      *string `json:"next" nullable:"true" doc:"Agli application ka number; null = series khatam"`
	Total     int64   `json:"total"`
	Used      int64   `json:"used" doc:"Jitne number ja chuke"`
	Remaining int64   `json:"remaining"`
}

func seriesView(s *Series) *SeriesView {
	if s == nil {
		return nil
	}
	v := &SeriesView{Start: s.Number(s.Start), End: s.Number(s.End), Total: s.End - s.Start + 1,
		Used: s.Next - s.Start, Remaining: s.End - s.Next + 1}
	if s.Next <= s.End {
		n := s.Number(s.Next)
		v.Next = &n
	}
	return v
}

type seriesBody struct {
	Start *string `json:"start" required:"true" nullable:"true" doc:"Pehla number (jaise JBL121690001), ya null = series hatao"`
	End   *string `json:"end" required:"true" nullable:"true" doc:"Aakhri number (jaise JBL121691001), ya null"`
}

type putSeriesInput struct {
	ID   string `path:"id" doc:"IPO id (ipo_public)"`
	Body seriesBody
}

// SeriesResult: PUT /admin/ipos/{id}/series ka jawab.
type SeriesResult struct {
	IPOID   string      `json:"ipo_id" format:"uuid"`
	Series  *SeriesView `json:"series" doc:"null = series nahi"`
	Changed bool        `json:"changed" doc:"false = pehle se yahi tha, kuch nahi badla"`
}

type seriesOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[SeriesResult]
}

// SettingsView: PUT /admin/ipos/{id}/settings ka jawab.
type SettingsView struct {
	IPOID                   string     `json:"ipo_id" format:"uuid"`
	ApplicationNumberPrefix *string    `json:"application_number_prefix" nullable:"true"`
	DefaultPrefix           *string    `json:"default_prefix" nullable:"true"`
	EffectivePrefix         *string    `json:"effective_prefix" nullable:"true"`
	Changed                 bool       `json:"changed" doc:"false = pehle se yahi tha, kuch nahi badla"`
	UpdatedAt               *time.Time `json:"updated_at" nullable:"true"`
	UpdatedBy               *string    `json:"updated_by" nullable:"true"`
}

// AuditView: admin_audit_log ki ek row.
type AuditView struct {
	ID         int64     `json:"id"`
	At         time.Time `json:"at"`
	AdminEmail string    `json:"admin_email" doc:"Admin ka email, ya Table Editor se 'db:<role>'"`
	Action     string    `json:"action"`
	IPOID      *string   `json:"ipo_id" nullable:"true"`
	OldValue   *string   `json:"old_value" nullable:"true" doc:"null = default"`
	NewValue   *string   `json:"new_value" nullable:"true" doc:"null = default"`
}

func (s *Service) defaultPrefix() *string {
	if s.DefaultPrefix == "" {
		return nil
	}
	p := s.DefaultPrefix
	return &p
}

func (s *Service) effective(override *string) *string {
	if override != nil {
		return override
	}
	return s.defaultPrefix()
}

type listIPOsInput struct {
	Limit int `query:"limit" minimum:"1" maximum:"500" default:"100" doc:"Kitne IPO (naye pehle)."`
}

type listIPOsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[[]IPOView]
}

type settingsBody struct {
	ApplicationNumberPrefix *string `json:"application_number_prefix" required:"true" nullable:"true" doc:"1-4 capital letters (A-Z), ya null = default par wapas"`
}

type putSettingsInput struct {
	ID   string `path:"id" doc:"IPO id (ipo_public)"`
	Body settingsBody
}

type settingsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[SettingsView]
}

type auditInput struct {
	Limit int `query:"limit" minimum:"1" maximum:"200" default:"50" doc:"Kitni rows (naye pehle)."`
}

type auditOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[[]AuditView]
}

const noStore = "private, no-store"

// Register: protected group ke andar /admin. isAdmin(email) false = 403 admin_only (body padhne se
// pehle). svc nil = 503 admin_not_configured.
func Register(protected huma.API, svc func() *Service, isAdmin func(email string) bool) {
	g := huma.NewGroup(protected, "/admin")
	g.UseModifier(func(o *huma.Operation, next func(*huma.Operation)) {
		o.Tags = []string{"admin"}
		o.Errors = append(o.Errors, http.StatusServiceUnavailable)
		next(o)
	})
	g.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		u, ok := auth.FromContext(ctx.Context())
		if !ok || isAdmin == nil || !isAdmin(u.Email) {
			writeErr(ctx, apierr.New(http.StatusForbidden, "admin_only", "This account is not an admin.", nil))
			return
		}
		next(ctx)
	})

	service := func() (*Service, error) {
		s := svc()
		if s == nil || s.Store == nil {
			return nil, apierr.New(http.StatusServiceUnavailable, "admin_not_configured", "Admin is not configured.", nil)
		}
		return s, nil
	}

	registerApplications(g, service)
	registerBranding(g, service)
	registerJobs(g, service)

	huma.Register(g, huma.Operation{
		OperationID: "admin-list-ipos", Method: http.MethodGet, Path: "/ipos",
		Summary: "IPOs with application number prefix and application counts",
	}, func(ctx context.Context, in *listIPOsInput) (*listIPOsOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		limit := in.Limit
		if limit == 0 {
			limit = defaultIPOLimit
		}
		ipos, err := s.Store.ListIPOs(ctx, limit)
		if err != nil {
			return nil, s.dbErr(ctx, "list ipos", err)
		}
		views := make([]IPOView, 0, len(ipos))
		for _, i := range ipos {
			views = append(views, IPOView{ID: i.ID, CompanyName: i.CompanyName, Symbol: i.Symbol, Status: i.Status,
				OpenDate: i.OpenDate, CloseDate: i.CloseDate, ApplicationNumberPrefix: i.Override,
				DefaultPrefix: s.defaultPrefix(), EffectivePrefix: s.effective(i.Override),
				RealApplications: i.Real, SubmittedApplications: i.Submitted, QueuedApplications: i.Queued,
				Series: seriesView(i.Series), LogoURL: i.LogoURL, CompanyWebsite: i.Website})
		}
		return &listIPOsOutput{CacheControl: noStore, Body: apierr.Envelope[[]IPOView]{Data: views}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-put-ipo-settings", Method: http.MethodPut, Path: "/ipos/{id}/settings",
		Summary:      "Set (or clear) an IPO's application number prefix",
		Description:  "Sirf nayi applications par lagta hai; purani applications ke number nahi badalte.",
		MaxBodyBytes: 1024,
		Errors:       []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *putSettingsInput) (*settingsOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		if !uuidRe.MatchString(id) {
			return nil, apierr.NotFound("IPO not found.")
		}
		prefix := in.Body.ApplicationNumberPrefix
		if prefix != nil && !apply.ValidPrefix(*prefix) {
			return nil, apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
				[]apply.FieldError{{Field: "application_number_prefix", Code: "invalid_prefix"}})
		}
		u, _ := auth.FromContext(ctx)
		st, changed, err := s.Store.SetPrefix(ctx, id, prefix, u.Email)
		if errors.Is(err, ErrNotFound) {
			return nil, apierr.NotFound("IPO not found.")
		}
		if err != nil {
			return nil, s.dbErr(ctx, "set prefix", err)
		}
		if changed {
			s.log().InfoContext(ctx, "ipo prefix changed", "ipo_id", id, "admin", auth.MaskEmail(u.Email),
				"cleared", prefix == nil)
		}
		v := SettingsView{IPOID: id, ApplicationNumberPrefix: st.Prefix, DefaultPrefix: s.defaultPrefix(),
			EffectivePrefix: s.effective(st.Prefix), Changed: changed, UpdatedAt: st.UpdatedAt, UpdatedBy: st.UpdatedBy}
		return &settingsOutput{CacheControl: noStore, Body: apierr.Envelope[SettingsView]{Data: v}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-put-ipo-series", Method: http.MethodPut, Path: "/ipos/{id}/series",
		Summary: "Set (or clear) an IPO's application number series",
		Description: "Merchant banker ki range. Asli applications ka number yahin se aata hai aur wahi bid ke " +
			"remark me jaata hai. Purani applications nahi badalti; khatam hone par prefix + sequence.",
		MaxBodyBytes: 1024,
		Errors:       []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *putSeriesInput) (*seriesOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		if !uuidRe.MatchString(id) {
			return nil, apierr.NotFound("IPO not found.")
		}
		var sr *Series
		if in.Body.Start != nil || in.Body.End != nil {
			var p Series
			ok := in.Body.Start != nil && in.Body.End != nil
			if ok {
				p, ok = ParseSeries(strings.TrimSpace(*in.Body.Start), strings.TrimSpace(*in.Body.End))
			}
			if !ok {
				return nil, apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
					[]apply.FieldError{{Field: "series", Code: "invalid_series"}})
			}
			sr = &p
		}
		u, _ := auth.FromContext(ctx)
		cur, changed, err := s.Store.SetSeries(ctx, id, sr, u.Email)
		if errors.Is(err, ErrNotFound) {
			return nil, apierr.NotFound("IPO not found.")
		}
		if err != nil {
			return nil, s.dbErr(ctx, "set series", err)
		}
		if changed {
			s.log().InfoContext(ctx, "ipo series changed", "ipo_id", id, "admin", auth.MaskEmail(u.Email), "cleared", sr == nil)
		}
		return &seriesOutput{CacheControl: noStore, Body: apierr.Envelope[SeriesResult]{
			Data: SeriesResult{IPOID: id, Series: seriesView(cur), Changed: changed}}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-audit", Method: http.MethodGet, Path: "/audit",
		Summary: "Admin audit log (latest first)",
	}, func(ctx context.Context, in *auditInput) (*auditOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		limit := in.Limit
		if limit == 0 {
			limit = defaultAuditLimit
		}
		rows, err := s.Store.Audit(ctx, limit)
		if err != nil {
			return nil, s.dbErr(ctx, "audit", err)
		}
		views := make([]AuditView, 0, len(rows))
		for _, r := range rows {
			views = append(views, AuditView{ID: r.ID, At: r.At, AdminEmail: r.AdminEmail, Action: r.Action,
				IPOID: r.IPOID, OldValue: r.OldValue, NewValue: r.NewValue})
		}
		return &auditOutput{CacheControl: noStore, Body: apierr.Envelope[[]AuditView]{Data: views}}, nil
	})
}

// writeErr: middleware se apierr envelope (auth package jaisa).
func writeErr(ctx huma.Context, e *apierr.Error) {
	body, _ := json.Marshal(e.WithRequestID(logging.RequestID(ctx.Context())))
	ctx.SetHeader("Content-Type", "application/json")
	ctx.SetStatus(e.GetStatus())
	_, _ = ctx.BodyWriter().Write(body)
}
