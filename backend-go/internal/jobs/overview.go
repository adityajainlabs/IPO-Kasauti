package jobs

import (
	"context"
	"time"
)

// Admin "Jobs" page ka saar: memory (kya chal raha, agla waqt) + job_runs + applications ki ginti.

// Card: ek job.
type Card struct {
	Job    string `json:"job"`
	Manual bool   `json:"manual" doc:"Run now se chal sakta hai"`
	// Running: abhi chal raha hai (is process me).
	Running  bool       `json:"running"`
	Schedule string     `json:"schedule" doc:"IST waqt, jaise 09:00,18:00. Khaali = apna schedule nahi"`
	NextAt   *time.Time `json:"next_at"`
	Last     *Run       `json:"last"`
	// CooldownSeconds: itni der baad agla manual run (0 = abhi ho sakta hai).
	CooldownSeconds int `json:"cooldown_seconds"`
	// Blocked: Run now kyon band hai: "", running, busy, cooldown, nse_login_failed.
	Blocked string `json:"blocked"`
}

// ReconcilerCard: background reconcile (manual run nahi).
type ReconcilerCard struct {
	Enabled      bool       `json:"enabled"`
	Watching     int64      `json:"watching" doc:"Applications jinka NSE/payment ka final haal abhi nahi"`
	EverySeconds int        `json:"every_seconds"`
	LastTickAt   *time.Time `json:"last_tick_at"`
	LastChecked  int        `json:"last_checked"`
	LastSettled  int        `json:"last_settled"`
}

// QueueCard: pre-apply queue (manual run nahi).
type QueueCard struct {
	Enabled    bool    `json:"enabled"`
	Queued     int64   `json:"queued"`
	NextSendOn *string `json:"next_send_on" doc:"Sabse pehli tareekh (YYYY-MM-DD) jis din queue bheji jaayegi"`
}

// SessionCard: NSE login. Token / login ID kabhi nahi.
type SessionCard struct {
	LastLoginAt *time.Time `json:"last_login_at"`
	LoginsToday int        `json:"logins_today" doc:"Aaj (IST) ke safal logins"`
	Failures24h int        `json:"failures_24h" doc:"Pichhle 24 ghante ke fail logins (sirf jaankari)"`
	// FailureCounter: nseguard ki counter file. > 0 = manual runs band (423).
	FailureCounter int  `json:"failure_counter"`
	ManualBlocked  bool `json:"manual_blocked"`
}

// Overview: GET /admin/jobs.
type Overview struct {
	Now             time.Time      `json:"now"`
	CooldownSeconds int            `json:"manual_cooldown_seconds"`
	Jobs            []Card         `json:"jobs"`
	Reconciler      ReconcilerCard `json:"reconciler"`
	Queue           QueueCard      `json:"queue"`
	Session         SessionCard    `json:"session"`
}

// Extra: runner ke bahar ki jaankari (apply service). Sab optional.
type Extra struct {
	ReconcileEvery time.Duration
	// ReconcileTick: aakhri background tick (ok=false = abhi tak koi nahi).
	ReconcileTick func() (at time.Time, checked, settled int, ok bool)
	QueueEnabled  bool
}

// Overview: sab cards. Store nil = ErrNoStore.
func (r *Runner) Overview(ctx context.Context, x Extra) (*Overview, error) {
	if r.Store == nil {
		return nil, ErrNoStore
	}
	now := r.now()
	latest, err := r.Store.Latest(ctx)
	if err != nil {
		return nil, err
	}
	manual, err := r.Store.LastManual(ctx)
	if err != nil {
		return nil, err
	}
	sess, err := r.Store.SessionStats(ctx, now)
	if err != nil {
		return nil, err
	}
	watch, err := r.Store.Watch(ctx)
	if err != nil {
		return nil, err
	}

	o := &Overview{Now: now, CooldownSeconds: int(r.Cooldown.Seconds())}
	o.Session = SessionCard{LastLoginAt: sess.LastLoginAt, LoginsToday: sess.LoginsToday, Failures24h: sess.Failures24h}
	if r.LoginFailures != nil {
		n, err := r.LoginFailures()
		if err != nil && n == 0 {
			n = 1
		}
		o.Session.FailureCounter, o.Session.ManualBlocked = n, n > 0
	}

	states := r.States()
	anyRunning := false
	for _, st := range states {
		anyRunning = anyRunning || st.Running
	}
	for _, st := range states {
		c := Card{Job: st.Name, Manual: st.Manual, Running: st.Running, Schedule: st.Schedule, NextAt: st.NextAt}
		if run, ok := latest[st.Name]; ok {
			run := run
			c.Last = &run
		}
		if at, ok := manual[st.Name]; ok && r.Cooldown > 0 {
			if wait := r.Cooldown - now.Sub(at); wait > 0 {
				c.CooldownSeconds = int(wait.Seconds()) + 1
			}
		}
		switch {
		case !st.Manual:
		case st.Running:
			c.Blocked = "running"
		case o.Session.ManualBlocked:
			c.Blocked = "nse_login_failed"
		case anyRunning:
			c.Blocked = "busy"
		case c.CooldownSeconds > 0:
			c.Blocked = "cooldown"
		}
		o.Jobs = append(o.Jobs, c)
	}

	o.Reconciler = ReconcilerCard{Watching: watch.Watching, EverySeconds: int(x.ReconcileEvery.Seconds())}
	if x.ReconcileTick != nil {
		o.Reconciler.Enabled = true
		if at, checked, settled, ok := x.ReconcileTick(); ok {
			o.Reconciler.LastTickAt, o.Reconciler.LastChecked, o.Reconciler.LastSettled = &at, checked, settled
		}
	}
	o.Queue = QueueCard{Enabled: x.QueueEnabled, Queued: watch.Queued, NextSendOn: watch.NextSendOn}
	return o, nil
}
