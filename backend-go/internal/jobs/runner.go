package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Job: ek kaam aur uska schedule. Khaali Schedule = sirf manual (jaise holidays).
type Job struct {
	Name     string
	Schedule Schedule
	Timeout  time.Duration
	// Manual: admin "Run now" se chala sakta hai.
	Manual bool
	Run    func(ctx context.Context) (Result, error)
}

// Runner: saare jobs ek ke baad ek (kabhi do saath nahi): schedule wale ek goroutine me, manual
// wala usi taale (runMu) ke saath. Schedule ka waqt aaye aur manual chal raha ho to schedule
// uske khatam hone tak rukta hai. Har run job_runs me (Store ho to).
type Runner struct {
	Jobs []Job
	Log  *slog.Logger
	// Store: job_runs. nil = record nahi, manual run nahi.
	Store RunStore
	// Cooldown: ek job ke do manual runs ke beech kam se kam itna (JOBS_MANUAL_COOLDOWN).
	Cooldown time.Duration
	// LoginFailures: nseguard ki failed-login counter file. > 0 (ya padh na paayein) = manual run band.
	LoginFailures func() (int, error)
	// Now/Sleep: tests ke liye. nil = asli ghadi.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error

	runMu sync.Mutex // ek waqt me ek hi job

	mu      sync.Mutex
	running string
	next    map[string]time.Time
	base    context.Context
	wg      sync.WaitGroup
}

// Manual trigger ke inkaar.
var (
	// ErrNotManual: aisa job nahi, ya use haath se nahi chalaya ja sakta (queue, reconciler).
	ErrNotManual = errors.New("job cannot be run manually")
	// ErrNoStore: job_runs nahi (Store nil): manual run nahi.
	ErrNoStore = errors.New("job history is not available")
)

// BusyError: koi job abhi chal raha hai.
type BusyError struct{ Job string }

func (e *BusyError) Error() string { return "job running: " + e.Job }

// CooldownError: pichhla manual run abhi-abhi hua.
type CooldownError struct{ Wait time.Duration }

func (e *CooldownError) Error() string { return "cooldown: " + e.Wait.String() }

// LoginBlockedError: NSE login fail ho chuka hai (counter > 0); pehle wajah dekho.
type LoginBlockedError struct{ Failures int }

func (e *LoginBlockedError) Error() string { return fmt.Sprintf("nse login failures: %d", e.Failures) }

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (r *Runner) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (r *Runner) baseCtx() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.base != nil {
		return r.base
	}
	return context.Background()
}

// storeCtx: job_runs likhne ke liye; job ka context band ho chuka ho (shutdown) tab bhi likhe.
func storeCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

// Start: background loop. Pehle pichhli process ki bachi 'running' rows -> failed "interrupted".
// stop() chalte job ka context band karta hai aur uske lautne tak rukta hai.
func (r *Runner) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.base = ctx
	r.mu.Unlock()
	r.runMu.Lock() // safai se pehle koi manual run shuru na ho
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.CleanInterrupted(ctx)
		r.runMu.Unlock()
		r.Loop(ctx)
	}()
	var once sync.Once
	return func() { once.Do(func() { cancel(); r.wg.Wait() }) }
}

// CleanInterrupted: crash/restart se bachi 'running' rows ko failed karo.
func (r *Runner) CleanInterrupted(ctx context.Context) {
	if r.Store == nil {
		return
	}
	sctx, cancel := storeCtx(ctx)
	defer cancel()
	n, err := r.Store.Interrupt(sctx, "", r.now())
	switch {
	case err != nil:
		r.log().WarnContext(ctx, "job_runs: purani running rows saaf nahi huin", "error", ErrText(err))
	case n > 0:
		r.log().WarnContext(ctx, "job_runs: pichhli baar adhoore rahe runs failed kiye", "rows", n)
	}
}

func (r *Runner) setNext(name string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.next == nil {
		r.next = map[string]time.Time{}
	}
	r.next[name] = at
}

func (r *Runner) setRunning(name string) {
	r.mu.Lock()
	r.running = name
	r.mu.Unlock()
}

// Loop: ctx band hone tak. Khaali schedule wale jobs (sirf manual) yahan nahi chalte.
func (r *Runner) Loop(ctx context.Context) {
	next := make([]time.Time, len(r.Jobs))
	start := r.now()
	for i, j := range r.Jobs {
		next[i] = j.Schedule.Next(start)
		r.setNext(j.Name, next[i])
		if !next[i].IsZero() {
			r.log().InfoContext(ctx, "job scheduled", "job", j.Name, "next", next[i].Format(time.RFC3339))
		}
	}
	for ctx.Err() == nil {
		i := -1
		for k := range next {
			if !next[k].IsZero() && (i < 0 || next[k].Before(next[i])) {
				i = k
			}
		}
		if i < 0 {
			return
		}
		if d := next[i].Sub(r.now()); d > 0 {
			if err := r.sleep(ctx, d); err != nil {
				return
			}
		}
		j := r.Jobs[i]
		r.runMu.Lock() // manual run chal raha ho to uske baad
		if ctx.Err() == nil {
			r.setRunning(j.Name)
			id, _ := r.begin(ctx, j.Name, TriggerSchedule, nil)
			r.runOne(ctx, j, id) // record na ban paaye tab bhi schedule ka kaam chale
			r.setRunning("")
		}
		r.runMu.Unlock()
		next[i] = j.Schedule.Next(r.now())
		r.setNext(j.Name, next[i])
	}
}

// begin: job_runs me 'running' row. Taala hamare paas hai, isliye pehle se padi 'running' row
// purani (adhoori) hi ho sakti hai: use failed karke ek baar dobara.
func (r *Runner) begin(ctx context.Context, job, trigger string, by *string) (string, error) {
	if r.Store == nil {
		return "", nil
	}
	sctx, cancel := storeCtx(ctx)
	defer cancel()
	id, err := r.Store.Start(sctx, job, trigger, by, r.now())
	if errors.Is(err, ErrAlreadyRunning) {
		if _, ierr := r.Store.Interrupt(sctx, job, r.now()); ierr == nil {
			id, err = r.Store.Start(sctx, job, trigger, by, r.now())
		}
	}
	if err != nil {
		r.log().WarnContext(ctx, "job_runs: run darj nahi hua", "job", job, "error", ErrText(err))
		return "", err
	}
	return id, nil
}

// runOne: ek run, aur uska nateeja job_runs me (id ho to).
func (r *Runner) runOne(ctx context.Context, j Job, id string) {
	timeout := j.Timeout
	if timeout <= 0 {
		timeout = 25 * time.Minute
	}
	jctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	began := r.now()
	res, err := r.safely(jctx, j)
	took := r.now().Sub(began).Round(time.Millisecond).String()

	status := StatusSuccess
	switch {
	case err != nil:
		status = StatusFailed
		r.log().WarnContext(ctx, "job failed", append([]any{"job", j.Name, "took", took}, errFields(err)...)...)
	case res.Skipped:
		status = StatusSkipped
		r.log().InfoContext(ctx, "job skipped", "job", j.Name, "took", took)
	default:
		r.log().InfoContext(ctx, "job done", "job", j.Name, "took", took)
	}
	if id == "" || r.Store == nil {
		return
	}
	sctx, scancel := storeCtx(ctx)
	defer scancel()
	if ferr := r.Store.Finish(sctx, id, status, res.Summary, ErrText(err), r.now()); ferr != nil {
		r.log().WarnContext(ctx, "job_runs: nateeja darj nahi hua", "job", j.Name, "error", ErrText(ferr))
	}
}

var errPanic = errors.New("panic")

// safely: ek job ka panic poore API ko na giraye.
func (r *Runner) safely(ctx context.Context, j Job) (res Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			r.log().ErrorContext(ctx, "job panic", "job", j.Name)
			res, err = Result{}, errPanic
		}
	}()
	return j.Run(ctx)
}

func (r *Runner) find(name string) (Job, bool) {
	for _, j := range r.Jobs {
		if j.Name == name {
			return j, true
		}
	}
	return Job{}, false
}

// Trigger: admin ka manual run. Jaanch ka kram: job (ErrNotManual) -> NSE login failures
// (*LoginBlockedError) -> koi job chal raha (*BusyError) -> cooldown (*CooldownError) -> audit
// (uski galti jaisi ki taisi) -> job_runs row. Phir background me chalta hai; turant run id.
func (r *Runner) Trigger(ctx context.Context, name, by string, audit func(context.Context) error) (string, error) {
	j, ok := r.find(name)
	if !ok || !j.Manual {
		return "", ErrNotManual
	}
	if r.Store == nil {
		return "", ErrNoStore
	}
	if r.LoginFailures != nil {
		if n, err := r.LoginFailures(); err != nil || n > 0 {
			if err != nil && n == 0 {
				n = 1 // counter padh nahi paaye: shak ho to mat chalao
			}
			return "", &LoginBlockedError{Failures: n}
		}
	}
	if !r.runMu.TryLock() {
		r.mu.Lock()
		running := r.running
		r.mu.Unlock()
		return "", &BusyError{Job: running}
	}
	started := false
	defer func() {
		if !started {
			r.runMu.Unlock()
		}
	}()

	if r.Cooldown > 0 {
		last, err := r.Store.LastManual(ctx)
		if err != nil {
			return "", err
		}
		if at, ok := last[name]; ok {
			if wait := r.Cooldown - r.now().Sub(at); wait > 0 {
				return "", &CooldownError{Wait: wait}
			}
		}
	}
	if audit != nil {
		if err := audit(ctx); err != nil {
			return "", err
		}
	}
	id, err := r.begin(ctx, name, TriggerManual, &by)
	if err != nil {
		return "", err
	}
	started = true
	r.setRunning(name)
	base := r.baseCtx()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.runMu.Unlock()
		defer r.setRunning("")
		r.runOne(base, j, id)
	}()
	return id, nil
}

// JobState: ek job ka abhi ka haal (memory se).
type JobState struct {
	Name     string
	Manual   bool
	Running  bool
	Schedule string
	NextAt   *time.Time
}

// States: jobs ka haal, Jobs ke kram me.
func (r *Runner) States() []JobState {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]JobState, 0, len(r.Jobs))
	for _, j := range r.Jobs {
		st := JobState{Name: j.Name, Manual: j.Manual, Running: r.running == j.Name, Schedule: j.Schedule.String()}
		if at, ok := r.next[j.Name]; ok && !at.IsZero() {
			t := at
			st.NextAt = &t
		}
		out = append(out, st)
	}
	return out
}
