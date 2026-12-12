package server

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/jobs"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

// setupApply: APPLY_ENABLED=true. Koi connection/NSE call yahan nahi: pool lazy, eIPO login pehli
// zaroorat par. Dry run me eIPO client banta hi nahi.
// appPool: ipo_app (DATABASE_APP_URL) ka ek hi pool, apply aur admin dono ke liye. Lazy: yahan
// connection nahi banta.
func (a *App) appPool(s *config.Settings, root *slog.Logger) (*pgxpool.Pool, time.Duration, error) {
	if a.appDB == nil {
		appSettings := *s
		appSettings.DatabaseURL = s.AppDBURL
		appDB, err := db.Open(&appSettings, logging.Named(root, "app.ipo_app.db"))
		if err != nil {
			return nil, 0, err
		}
		a.appDB = appDB
	}
	pool, err := a.appDB.Pool()
	if err != nil {
		return nil, 0, err
	}
	return pool, a.appDB.QueryTimeout(), nil
}

func (a *App) setupApply(s *config.Settings, root *slog.Logger) error {
	keys, err := apply.NewKeys(s.Apply.EncryptionKey.Reveal())
	if err != nil {
		return err
	}
	pool, timeout, err := a.appPool(s, root)
	if err != nil {
		return err
	}
	store := &apply.PGStore{Pool: pool, Timeout: timeout}
	svc := &apply.Service{
		Store: store, Saved: store, Keys: keys, DryRun: s.Apply.DryRun,
		Prefix: s.Apply.NumberPrefix, MaxAmountPaise: s.Apply.MaxAmountPaise, CancelEnabled: s.Apply.CancelEnabled, CancelOnlySimple: s.Apply.CancelOnlySimple, Allowed: s.Apply.EmailAllowed,
		QueueEnabled: s.Apply.QueueEnabled, QueueBatch: s.Apply.QueueBatch, QueueTickMax: s.Apply.QueueTickMax,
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
		runs := &jobs.PGStore{Pool: pool, Timeout: timeout}
		eipoLog := logging.Named(root, "app.eipo")
		c, err := eipo.New(s.Apply.EIPO,
			eipo.WithMinInterval(0), // API: per-op limiter kaafi
			// 30/ghanta: NSE ek login ID par ek hi session rakhta hai; koi aur login kare to hum wapas aa sakein.
			// Galat password se bachav nseguard karta hai (failed logins), ye seema nahi.
			eipo.WithLoginLimit(30, time.Hour),
			nseguard.Gate(nseguard.FailuresFile, time.Now),
			nseguard.Observer(nseguard.FailuresFile, time.Now, os.Stderr),
			// Har login ka waqt aur nateeja nse_session_log me (admin Jobs page). Login ko rokta nahi.
			eipo.WithLoginObserver(func(ok bool) {
				kind, at := jobs.SessionLoginFailed, time.Now()
				if ok {
					kind = jobs.SessionLoginOK
				}
				go func() {
					if err := runs.LogSession(context.Background(), kind, at); err != nil {
						eipoLog.Warn("nse_session_log me login darj nahi hua", "error", jobs.ErrText(err))
					}
				}()
			}),
			eipo.WithLogger(eipoLog))
		if err != nil {
			return err
		}
		a.nse = c
		svc.NSE, svc.Masters = c, &apply.LiveMasters{Fetch: c}
		a.stopReconcile = svc.StartReconciler(apply.ReconcileEvery)
		if s.Jobs.Enabled {
			var r *jobs.Runner
			r, a.stopJobs = startJobs(s, c, pool, runs, logging.Named(root, "app.jobs"))
			a.jobs = &jobsAdmin{r: r, x: jobs.Extra{ReconcileEvery: apply.ReconcileEvery,
				ReconcileTick: svc.LastReconcileTick, QueueEnabled: s.Apply.QueueEnabled}}
		}

		a.Log.Warn("APPLY_DRY_RUN=false: applications are sent to NSE eIPO", "eipo_env", s.Apply.EIPO.Env)
	}
	if s.Apply.QueueEnabled {
		// Dry run me bhi (DryRunNSE): queued applications ka poora raasta bina NSE ke.
		a.stopQueue = svc.StartQueueSender(apply.QueueEvery)
		a.Log.Info("QUEUE_ENABLED=true: applications outside bidding hours are queued",
			"batch", s.Apply.QueueBatch, "tick_max", s.Apply.QueueTickMax.String())
	}
	if s.Apply.CallbackPassword != nil {
		if cb := apply.NewCallbacks(s.Apply.CallbackPassword.Reveal(), store, logging.Named(root, "app.callbacks")); cb != nil {
			a.Callbacks = cb
		}
	}
	if s.Apply.OpenToAll {
		a.Log.Warn("APPLY_ALLOW_ALL=true: apply sabke liye khula hai (har verified Google login), APPLY_ALLOWED_EMAILS ignore",
			"dry_run", s.Apply.DryRun, "max_amount_rupees", s.Apply.MaxAmountPaise/100)
	}
	a.Apply = svc
	a.CanApply = func(u auth.User) bool { return svc.CanApply(u) }
	return nil
}

// startJobs: sync aur allotment isi process me, API ke eIPO client (ek hi NSE session) se.
// Purane ipo-sync/ipo-allotment timers band rakhein (docs/deploy.md).
func startJobs(s *config.Settings, c *eipo.Client, pool *pgxpool.Pool, runs jobs.RunStore, log *slog.Logger) (*jobs.Runner, func()) {
	nse := jobs.Session{C: c}
	sync := &jobs.Sync{DatabaseURL: s.Jobs.SyncDatabaseURL, NSE: nse, Log: log}
	allot := &jobs.Allotment{Store: apply.JobDB{Conn: pool}, NSE: nse, Log: log,
		Pending: func(ctx context.Context) (int64, error) {
			w, err := runs.Watch(ctx)
			return w.OpenResult, err
		}}
	// Sync ke ant me 90 din se purana itihaas (job_runs, nse_session_log) saaf.
	syncAndPrune := func(ctx context.Context) (jobs.Result, error) {
		res, err := sync.Run(ctx)
		if err == nil && !res.Skipped {
			pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			if perr := runs.Prune(pctx, time.Now().Add(-jobs.KeepRuns)); perr != nil {
				log.WarnContext(ctx, "job_runs: purani rows nahi hatin", "error", jobs.ErrText(perr))
			}
		}
		return res, err
	}
	// Schedule: env (JOBS_SYNC_AT / JOBS_ALLOTMENT_AT, IST) ho to wahi, warna code ka default.
	syncAt := jobs.Daily(s.Jobs.SyncAt, jobs.SyncSchedule())
	allotAt := jobs.Daily(s.Jobs.AllotmentAt, jobs.AllotmentSchedule())
	r := &jobs.Runner{Log: log, Store: runs, Cooldown: s.Jobs.ManualCooldown,
		// Manual run ka 423: nseguard ki failed-login counter file (login fail par badhti hai).
		LoginFailures: func() (int, error) { return nseguard.RecentFailures(nseguard.FailuresFile, time.Now()) },
		Jobs: []jobs.Job{
			{Name: "sync", Schedule: syncAt, Timeout: 25 * time.Minute, Manual: true, Run: syncAndPrune},
			// holidays: apna schedule nahi (sync ke saath din me ek baar); sirf manual.
			{Name: "holidays", Timeout: 5 * time.Minute, Manual: true, Run: sync.RunHolidays},
			{Name: "allotment", Schedule: allotAt, Timeout: 2 * time.Minute, Manual: true, Run: allot.Run},
		}}
	log.Info("JOBS_ENABLED=true: sync aur allotment API ke andar (ipo-sync/ipo-allotment timers band rakhein)",
		"sync_at_ist", syncAt.String(), "allotment_at_ist", allotAt.String())
	return r, r.Start()
}

// jobsAdmin: admin.JobsAPI = runner + apply ki jaankari.
type jobsAdmin struct {
	r *jobs.Runner
	x jobs.Extra
}

func (j *jobsAdmin) Overview(ctx context.Context) (*jobs.Overview, error) {
	return j.r.Overview(ctx, j.x)
}
func (j *jobsAdmin) Runs(ctx context.Context, f jobs.RunFilter) ([]jobs.Run, error) {
	return j.r.Store.List(ctx, f)
}
func (j *jobsAdmin) Trigger(ctx context.Context, job, by string, audit func(context.Context) error) (string, error) {
	return j.r.Trigger(ctx, job, by, audit)
}
