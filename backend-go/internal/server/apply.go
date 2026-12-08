package server

import (
	"log/slog"
	"os"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

// setupApply: APPLY_ENABLED=true. Koi connection/NSE call yahan nahi: pool lazy, eIPO login pehli
// zaroorat par. Dry run me eIPO client banta hi nahi.
func (a *App) setupApply(s *config.Settings, root *slog.Logger) error {
	keys, err := apply.NewKeys(s.Apply.EncryptionKey.Reveal())
	if err != nil {
		return err
	}
	appSettings := *s
	appSettings.DatabaseURL = s.Apply.AppDBURL
	appDB, err := db.Open(&appSettings, logging.Named(root, "app.apply.db"))
	if err != nil {
		return err
	}
	a.appDB = appDB
	pool, err := appDB.Pool()
	if err != nil {
		return err
	}
	store := &apply.PGStore{Pool: pool, Timeout: appDB.QueryTimeout()}
	svc := &apply.Service{
		Store: store, Keys: keys, DryRun: s.Apply.DryRun,
		Prefix: s.Apply.NumberPrefix, MaxAmountPaise: s.Apply.MaxAmountPaise, CancelEnabled: s.Apply.CancelEnabled, Allowed: s.Apply.PhoneAllowed,
		Log: logging.Named(root, "app.apply"),
	}
	if s.Apply.DryRun {
		masters, err := apply.LoadFileMasters(s.Apply.MasterFile)
		if err != nil {
			return err
		}
		svc.NSE, svc.Masters = &apply.DryRunNSE{}, masters
		a.Log.Warn("APPLY_DRY_RUN=true: applications are validated and stored, nothing is sent to NSE")
	} else {
		c, err := eipo.New(s.Apply.EIPO,
			eipo.WithMinInterval(0), // API: per-op limiter kaafi
			eipo.WithLoginLimit(6, time.Hour),
			nseguard.Gate(nseguard.FailuresFile, time.Now),
			nseguard.Observer(nseguard.FailuresFile, time.Now, os.Stderr),
			eipo.WithLogger(logging.Named(root, "app.eipo")))
		if err != nil {
			return err
		}
		a.nse = c
		svc.NSE, svc.Masters = c, &apply.LiveMasters{Fetch: c}
		a.stopReconcile = svc.StartReconciler(apply.ReconcileEvery)

		a.Log.Warn("APPLY_DRY_RUN=false: applications are sent to NSE eIPO", "eipo_env", s.Apply.EIPO.Env)
	}
	if s.Apply.CallbackPassword != nil {
		if cb := apply.NewCallbacks(s.Apply.CallbackPassword.Reveal(), store, logging.Named(root, "app.callbacks")); cb != nil {
			a.Callbacks = cb
		}
	}
	a.Apply = svc
	a.CanApply = func(u auth.User) bool { return svc.CanApply(u) }
	return nil
}
