// Package server builds the HTTP application: routing, OpenAPI docs, error envelopes, CORS
// and request context.
package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/admin"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipos"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/storage"
)

// APIV1Prefix is where every versioned route lives.
const APIV1Prefix = "/api/v1"

// ReadinessChecker is what /health/ready needs from the database. *db.DB implements it.
type ReadinessChecker interface {
	Check(ctx context.Context) error
	CheckIPOPublic(ctx context.Context) error
}

// App is the assembled application.
type App struct {
	Settings *config.Settings
	Log      *slog.Logger
	// DB is nil when DATABASE_URL is not set; database-backed endpoints then return 503.
	DB *db.DB
	// Ready backs /health/ready. Nil = database not configured.
	Ready ReadinessChecker
	// IPOs backs /api/v1/ipos. Nil = database not configured (503). Tests may replace it.
	IPOs ipos.Repository
	// Auth verifies Supabase access tokens on /me and /applications. Nil = not configured (503).
	Auth *auth.Verifier
	// CanApply backs /me can_apply. Nil = false.
	CanApply func(auth.User) bool
	// Apply backs /api/v1/applications. Nil = APPLY_ENABLED=false (403 apply_disabled).
	Apply *apply.Service
	// Callbacks: NSE eIPO callbacks. Nil = EIPO_CALLBACK_PASSWORD nahi (404).
	Callbacks http.Handler
	// Admin backs /api/v1/admin. Nil = ADMIN_EMAILS nahi (sab 403 admin_only).
	Admin *admin.Service

	appDB *db.DB
	nse   io.Closer
	// stopReconcile: background reconcile loop (sirf live NSE). stopQueue: queue sender.
	stopReconcile func()
	stopQueue     func()
	// stopJobs: sync/allotment runner (JOBS_ENABLED). Sabse pehle rukta hai.
	stopJobs func()
	// jobs: admin Jobs page (JOBS_ENABLED). nil = band.
	jobs *jobsAdmin

	Router chi.Router
	// API is the root Huma API; V1 is the /api/v1 group that feature modules register on.
	API huma.API
	V1  huma.API
	// Protected: /api/v1 routes that need a signed-in user.
	Protected huma.API
	Handler   http.Handler

	errorLog *slog.Logger
}

// New builds the application. It does not connect to the database.
func New(s *config.Settings, logOut io.Writer) (*App, error) {
	root := logging.New(logOut, s.LogLevel, s.LogFormat)
	appLog := logging.Named(root, "app")
	a := &App{Settings: s, Log: appLog, errorLog: logging.Named(root, "app.error")}

	if s.DatabaseURL == nil {
		appLog.Warn("DATABASE_URL is not set: database-backed endpoints will return 503")
	} else {
		if config.PrivilegedDBRoles[config.DBRoleName(s.DatabaseURL.Reveal())] {
			// Refused outright in staging/production by config; tolerated locally.
			appLog.Warn("DATABASE_URL uses a privileged role; use the restricted API role")
		}
		database, err := db.Open(s, logging.Named(root, "app.db"))
		if err != nil {
			return nil, err
		}
		a.DB = database
		a.Ready = database
		a.IPOs = ipos.FromDB(database, logging.Named(root, "app.ipos"))
	}

	if s.AuthConfigured() {
		v, err := auth.NewVerifier(auth.Config{JWKSURL: s.AuthJWKSURL, Issuer: s.AuthIssuer, Audience: s.AuthAudience,
			Providers: s.AuthProviders})
		if err != nil {
			return nil, err
		}
		a.Auth = v
	} else {
		appLog.Warn("AUTH_* is not set: /api/v1/me and /api/v1/applications will return 503")
	}

	var dev *auth.DevLogin
	if s.DevAuth != nil {
		dev = &auth.DevLogin{Token: s.DevAuth.Token.Reveal(), User: auth.User{ID: config.DevUserID, Email: s.DevAuth.Email}}
		appLog.Warn("AUTH_DEV_TOKEN is set: development-only login is active")
	}
	if s.Apply.Enabled {
		if err := a.setupApply(s, root); err != nil {
			return nil, err
		}
	}
	if s.Admin.Enabled() {
		pool, timeout, err := a.appPool(s, root)
		if err != nil {
			return nil, err
		}
		a.Admin = &admin.Service{Store: &admin.PGStore{Pool: pool, Timeout: timeout},
			DefaultPrefix: s.Apply.NumberPrefix, Log: logging.Named(root, "app.admin")}
		if a.Apply != nil {
			a.Admin.Actions = a.Apply
		}
		if a.jobs != nil {
			a.Admin.Jobs = a.jobs
		}
		if s.Storage.Enabled() {
			logos, err := storage.New(s.Storage, nil)
			if err != nil {
				return nil, err
			}
			a.Admin.Logos = logos
		} else {
			appLog.Warn("STORAGE_* is not set: admin logo upload will return 503")
		}
	}

	installHumaErrors(a.errorLog)

	router := chi.NewRouter()
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		apierr.Write(w, apierr.NotFound("Not Found"), logging.RequestID(r.Context()))
	})
	router.HandleFunc(apply.CallbackPrefix+"/*", func(w http.ResponseWriter, r *http.Request) {
		if a.Callbacks == nil {
			apierr.Write(w, apierr.NotFound("Not Found"), logging.RequestID(r.Context()))
			return
		}
		a.Callbacks.ServeHTTP(w, r)
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		apierr.Write(w, apierr.New(http.StatusMethodNotAllowed, "method_not_allowed", "Method Not Allowed", nil),
			logging.RequestID(r.Context()))
	})

	cfg := huma.DefaultConfig("IPO Kasauti API", buildinfo.Version)
	cfg.CreateHooks = nil // no "$schema" fields or Link headers in responses
	cfg.SchemasPath = ""
	cfg.Transformers = []huma.Transformer{addRequestIDToErrors}
	if s.DocsAreEnabled() {
		cfg.OpenAPIPath = "/openapi"
		cfg.DocsPath = "/docs"
	} else {
		cfg.OpenAPIPath = ""
		cfg.DocsPath = ""
	}
	api := humachi.New(router, cfg)

	a.Router = router
	a.API = api
	a.V1 = huma.NewGroup(api, APIV1Prefix)
	protected := huma.NewGroup(api, APIV1Prefix)
	auth.Protect(api, protected, func() *auth.Verifier { return a.Auth }, dev)
	a.Protected = protected
	registerHealth(api, a)
	registerV1(a)

	// CORS is outermost so even 500 responses carry CORS headers.
	var h http.Handler = requestContext(router, logging.Named(root, "app.access"), a.errorLog)
	if len(s.CORSAllowOrigins) > 0 {
		h = cors(h, s.CORSAllowOrigins)
	}
	a.Handler = h

	appLog.Info("app started", "env", string(s.AppEnv), "docs", s.DocsAreEnabled())
	return a, nil
}

// Close releases the database pools and the eIPO session (logout only if logged in).
func (a *App) Close() {
	if a.stopJobs != nil {
		a.stopJobs()
	}
	if a.stopQueue != nil {
		a.stopQueue() // pehle loops, phir DB/NSE
	}
	if a.stopReconcile != nil {
		a.stopReconcile()
	}
	a.DB.Close()

	a.appDB.Close()
	if a.nse != nil {
		_ = a.nse.Close()
	}
}

// registerV1 mounts every /api/v1 module. Later phases add calendar, analysis, allotment ...
func registerV1(a *App) {
	ipos.Register(a.V1, func() ipos.Repository { return a.IPOs })
	auth.RegisterMe(a.Protected, func(u auth.User) bool { return a.CanApply != nil && a.CanApply(u) }, a.Settings.Admin.IsAdmin)
	apply.Register(a.Protected, func() *apply.Service { return a.Apply })
	apply.RegisterCancel(a.Protected, func() *apply.Service { return a.Apply })
	apply.RegisterAllotment(a.Protected, func() *apply.Service { return a.Apply })
	apply.RegisterSaved(a.Protected, func() *apply.Service { return a.Apply })
	admin.Register(a.Protected, func() *admin.Service { return a.Admin }, a.Settings.Admin.IsAdmin)
}

// addRequestIDToErrors fills request_id on every error envelope Huma writes.
func addRequestIDToErrors(ctx huma.Context, _ string, v any) (any, error) {
	if e, ok := v.(*apierr.Error); ok {
		return e.WithRequestID(logging.RequestID(ctx.Context())), nil
	}
	return v, nil
}

// validationDetail is one validation problem: location, message and a type only. Huma also
// records the submitted value; it is dropped so responses never reflect input back.
type validationDetail struct {
	Loc     []string `json:"loc"`
	Message string   `json:"message"`
	Type    string   `json:"type"`
}

// installHumaErrors makes Huma produce the standard error envelope. Huma keeps this hook in a
// package-level variable, so it is the same for every App in the process.
func installHumaErrors(errorLog *slog.Logger) {
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		switch {
		case status == http.StatusUnprocessableEntity || (status == http.StatusBadRequest && len(errs) > 0):
			details := make([]validationDetail, 0, len(errs))
			for _, err := range errs {
				d := validationDetail{Type: "value_error", Message: "invalid value"}
				if ed, ok := err.(huma.ErrorDetailer); ok {
					detail := ed.ErrorDetail()
					d.Message = detail.Message
					if detail.Location != "" {
						d.Loc = strings.Split(detail.Location, ".")
					}
				}
				if d.Loc == nil {
					d.Loc = []string{}
				}
				details = append(details, d)
			}
			return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.", details)
		case status >= 500:
			// A handler returned a plain (non-apierr) error. Log its type only: messages can
			// carry connection details or user data.
			if ctx != nil && len(errs) > 0 {
				errorLog.ErrorContext(ctx.Context(), "unhandled error", "error_type", fmt.Sprintf("%T", errs[0]))
			}
			return apierr.Internal()
		default:
			return apierr.New(status, apierr.CodeFor(status), msg, nil)
		}
	}
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return huma.NewErrorWithContext(nil, status, msg, errs...)
	}
}
