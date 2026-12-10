package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// fakeRuns: RunStore memory me. Unique 'running' per job, asli index jaisa.
type fakeRuns struct {
	mu       sync.Mutex
	rows     []Run
	sessions []string
	pruned   *time.Time
	startErr error
}

func (f *fakeRuns) Start(_ context.Context, job, trigger string, by *string, at time.Time) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return "", f.startErr
	}
	for _, r := range f.rows {
		if r.Job == job && r.Status == StatusRunning {
			return "", ErrAlreadyRunning
		}
	}
	id := fmt.Sprintf("run-%d", len(f.rows)+1)
	f.rows = append(f.rows, Run{ID: id, Job: job, Trigger: trigger, TriggeredBy: by, StartedAt: at, Status: StatusRunning})
	return id, nil
}

func (f *fakeRuns) Finish(_ context.Context, id, status string, summary map[string]any, errText string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.rows {
		if f.rows[i].ID == id && f.rows[i].Status == StatusRunning {
			f.rows[i].Status, f.rows[i].FinishedAt = status, &at
			if errText != "" {
				f.rows[i].Error = &errText
			}
			if summary != nil {
				f.rows[i].Summary = []byte(fmt.Sprint(summary))
			}
		}
	}
	return nil
}

func (f *fakeRuns) Interrupt(_ context.Context, job string, at time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for i := range f.rows {
		if f.rows[i].Status == StatusRunning && (job == "" || f.rows[i].Job == job) {
			msg := "interrupted"
			f.rows[i].Status, f.rows[i].Error, f.rows[i].FinishedAt = StatusFailed, &msg, &at
			n++
		}
	}
	return n, nil
}

func (f *fakeRuns) Prune(_ context.Context, before time.Time) error { f.pruned = &before; return nil }

func (f *fakeRuns) Latest(context.Context) (map[string]Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]Run{}
	for _, r := range f.rows {
		out[r.Job] = r
	}
	return out, nil
}

func (f *fakeRuns) LastManual(context.Context) (map[string]time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]time.Time{}
	for _, r := range f.rows {
		if r.Trigger == TriggerManual {
			out[r.Job] = r.StartedAt
		}
	}
	return out, nil
}

func (f *fakeRuns) List(context.Context, RunFilter) ([]Run, error) { return f.snapshot(), nil }
func (f *fakeRuns) LogSession(_ context.Context, kind string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions = append(f.sessions, kind)
	return nil
}
func (f *fakeRuns) SessionStats(context.Context, time.Time) (SessionStats, error) {
	return SessionStats{LoginsToday: 1, Failures24h: 2}, nil
}
func (f *fakeRuns) Watch(context.Context) (WatchStats, error) {
	return WatchStats{Watching: 3, Queued: 2}, nil
}

func (f *fakeRuns) snapshot() []Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Run(nil), f.rows...)
}

// waitDone: jab tak koi row 'running' hai.
func (f *fakeRuns) waitDone(t *testing.T) []Run {
	t.Helper()
	for i := 0; i < 500; i++ {
		rows := f.snapshot()
		busy := false
		for _, r := range rows {
			busy = busy || r.Status == StatusRunning
		}
		if !busy {
			return rows
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("run khatam nahi hua")
	return nil
}

func manualRunner(st *fakeRuns, clock *fakeTime, run func(context.Context) (Result, error)) *Runner {
	return &Runner{Store: st, Cooldown: 5 * time.Minute, Now: clock.Now, Jobs: []Job{
		{Name: "sync", Manual: true, Run: run},
		{Name: "holidays", Manual: true, Run: run},
		{Name: "allotment", Manual: true, Run: run},
		{Name: "queue", Run: run}, // manual nahi
	}}
}

func ok(context.Context) (Result, error) {
	return Result{Summary: map[string]any{"created": 1}}, nil
}

// Manual run: job_runs me row (manual, kisne), background me chalta hai, nateeja darj; audit pehle.
func TestTriggerRecordsRun(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	r := manualRunner(st, clock, ok)
	audited := 0
	id, err := r.Trigger(context.Background(), "sync", "admin@example.com", func(context.Context) error { audited++; return nil })
	if err != nil || id == "" || audited != 1 {
		t.Fatalf("%v %q audited=%d", err, id, audited)
	}
	rows := st.waitDone(t)
	if len(rows) != 1 || rows[0].Status != StatusSuccess || rows[0].Trigger != TriggerManual ||
		rows[0].TriggeredBy == nil || *rows[0].TriggeredBy != "admin@example.com" || rows[0].FinishedAt == nil ||
		!strings.Contains(string(rows[0].Summary), "created") {
		t.Fatalf("%+v", rows)
	}
	// Audit fail = run nahi, row nahi, taala khula.
	clock.t = clock.t.Add(time.Hour)
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", func(context.Context) error { return errors.New("audit down") }); err == nil {
		t.Fatal("audit fail par bhi chala")
	}
	if len(st.snapshot()) != 1 {
		t.Fatal("audit fail par row bani")
	}
	if _, err := r.Trigger(context.Background(), "allotment", "a@example.com", nil); err != nil {
		t.Fatalf("taala atka reh gaya: %v", err)
	}
	st.waitDone(t)
}

// Failed aur skipped bhi darj; error me URL ki query / lambai nahi.
func TestRunStatusAndErrorText(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	n := 0
	r := manualRunner(st, clock, func(context.Context) (Result, error) {
		n++
		if n == 1 {
			return Result{}, &eipo.Error{Op: "ipomaster", Msg: "GET https://nse.example/v1/ipomaster?token=abc123&x=1 HTTP 503 " + strings.Repeat("x", 900)}
		}
		return Result{Skipped: true, Summary: map[string]any{"reason": "nothing pending"}}, nil
	})
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	st.waitDone(t)
	if _, err := r.Trigger(context.Background(), "allotment", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	rows := st.waitDone(t)
	if rows[0].Status != StatusFailed || rows[0].Error == nil || strings.Contains(*rows[0].Error, "abc123") ||
		strings.Contains(*rows[0].Error, "?") || len([]rune(*rows[0].Error)) > 500 || !strings.Contains(*rows[0].Error, "HTTP 503") {
		t.Fatalf("%+v", rows[0])
	}
	if rows[1].Status != StatusSkipped || rows[1].Error != nil || !strings.Contains(string(rows[1].Summary), "nothing pending") {
		t.Fatalf("%+v", rows[1])
	}
	if got := ErrText(context.Canceled); got != "interrupted" {
		t.Fatal(got)
	}
}

// Ek waqt me ek hi job: chal raha ho to wahi ya doosra, dono 409 (BusyError); khatam hone par chalega.
func TestTriggerLock(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	r := manualRunner(st, clock, func(context.Context) (Result, error) {
		started <- struct{}{}
		<-release
		return Result{}, nil
	})
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	<-started
	for _, job := range []string{"sync", "allotment"} {
		var busy *BusyError
		if _, err := r.Trigger(context.Background(), job, "a@example.com", nil); !errors.As(err, &busy) || busy.Job != "sync" {
			t.Fatalf("%s: %v", job, err)
		}
	}
	if len(st.snapshot()) != 1 {
		t.Fatal("inkaar par row bani")
	}
	close(release)
	st.waitDone(t)
	if _, err := r.Trigger(context.Background(), "allotment", "a@example.com", nil); err != nil {
		t.Fatalf("khatam hone ke baad: %v", err)
	}
	st.waitDone(t)
}

// Schedule wala run bhi usi taale se: manual chal raha ho to schedule uske baad, saath nahi.
func TestScheduleWaitsForManual(t *testing.T) {
	st := &fakeRuns{}
	clock := &fakeTime{t: ist("2026-12-11 08:59")}
	release := make(chan struct{})
	started := make(chan string, 4)
	var mu sync.Mutex
	running, overlap := 0, false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	run := func(name string) func(context.Context) (Result, error) {
		return func(context.Context) (Result, error) {
			mu.Lock()
			running++
			overlap = overlap || running > 1
			mu.Unlock()
			started <- name
			if name == "holidays" {
				<-release
			} else {
				cancel()
			}
			mu.Lock()
			running--
			mu.Unlock()
			return Result{}, nil
		}
	}
	r := &Runner{Store: st, Now: clock.Now, Sleep: func(context.Context, time.Duration) error { return nil }, Jobs: []Job{
		{Name: "sync", Schedule: Schedule{{Hour: 9}}, Manual: true, Run: run("sync")},
		{Name: "holidays", Manual: true, Run: run("holidays")},
	}}
	if _, err := r.Trigger(context.Background(), "holidays", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	<-started
	done := make(chan struct{})
	go func() { r.Loop(ctx); close(done) }()
	select {
	case name := <-started:
		t.Fatalf("%s manual ke saath chala", name)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	<-done
	rows := st.waitDone(t)
	if overlap || len(rows) != 2 || rows[1].Job != "sync" || rows[1].Trigger != TriggerSchedule || rows[1].TriggeredBy != nil {
		t.Fatalf("overlap=%v %+v", overlap, rows)
	}
}

// Cooldown: har job ka alag, job_runs ke aakhri manual run se (restart ke baad bhi), bacha samay.
func TestTriggerCooldown(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	r := manualRunner(st, clock, ok)
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	st.waitDone(t)
	clock.t = clock.t.Add(2 * time.Minute)
	var cool *CooldownError
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); !errors.As(err, &cool) || cool.Wait != 3*time.Minute {
		t.Fatalf("%v", err)
	}
	// Doosre job par cooldown nahi.
	if _, err := r.Trigger(context.Background(), "allotment", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	st.waitDone(t)
	// Naya runner (restart): wahi store, cooldown ab bhi.
	r2 := manualRunner(st, clock, ok)
	if _, err := r2.Trigger(context.Background(), "sync", "a@example.com", nil); !errors.As(err, &cool) {
		t.Fatalf("restart ke baad: %v", err)
	}
	clock.t = clock.t.Add(3 * time.Minute)
	if _, err := r2.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatalf("cooldown ke baad: %v", err)
	}
	st.waitDone(t)
	// Schedule wale run cooldown nahi lagate.
	if len(st.snapshot()) != 3 {
		t.Fatalf("%+v", st.snapshot())
	}
}

// Queue sender / reconciler / anjaan job: manual nahi.
func TestTriggerOnlyManualJobs(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	r := manualRunner(st, clock, ok)
	for _, job := range []string{"queue", "reconciler", "", "SYNC"} {
		if _, err := r.Trigger(context.Background(), job, "a@example.com", nil); !errors.Is(err, ErrNotManual) {
			t.Fatalf("%q: %v", job, err)
		}
	}
	if len(st.snapshot()) != 0 {
		t.Fatal("row bani")
	}
}

// NSE login-failure counter > 0 (ya padh na paayein): manual run band, kuch nahi chalta.
func TestTriggerBlockedByLoginFailures(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	ran := false
	r := manualRunner(st, clock, func(context.Context) (Result, error) { ran = true; return Result{}, nil })
	failures, ferr := 1, error(nil)
	r.LoginFailures = func() (int, error) { return failures, ferr }
	var blocked *LoginBlockedError
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); !errors.As(err, &blocked) || blocked.Failures != 1 {
		t.Fatalf("%v", err)
	}
	failures, ferr = 0, errors.New("unreadable")
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); !errors.As(err, &blocked) {
		t.Fatalf("counter na padha: %v", err)
	}
	if ran || len(st.snapshot()) != 0 {
		t.Fatal("block ke bawajood chala")
	}
	o, err := r.Overview(context.Background(), Extra{})
	if err != nil || !o.Session.ManualBlocked || o.Jobs[0].Blocked != "nse_login_failed" || o.Session.Failures24h != 2 {
		t.Fatalf("%v %+v", err, o)
	}
	failures, ferr = 0, nil
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	st.waitDone(t)
}

// Startup: pichhli process ki 'running' rows -> failed "interrupted". Aur taala hamare paas ho
// to purani 'running' row naya run nahi rokti.
func TestInterruptedCleanup(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	if _, err := st.Start(context.Background(), "sync", TriggerSchedule, nil, clock.t.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	r := manualRunner(st, clock, ok)
	r.CleanInterrupted(context.Background())
	rows := st.snapshot()
	if rows[0].Status != StatusFailed || rows[0].Error == nil || *rows[0].Error != "interrupted" || rows[0].FinishedAt == nil {
		t.Fatalf("%+v", rows[0])
	}
	// Safai chhoot gayi ho (DB us waqt band tha): agla run khud saaf karke chalta hai.
	if _, err := st.Start(context.Background(), "allotment", TriggerSchedule, nil, clock.t.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Trigger(context.Background(), "allotment", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	rows = st.waitDone(t)
	if len(rows) != 3 || rows[1].Status != StatusFailed || *rows[1].Error != "interrupted" || rows[2].Status != StatusSuccess {
		t.Fatalf("%+v", rows)
	}
}

// job_runs na likh paayein to bhi schedule ka kaam chale; manual run mana.
func TestScheduleRunsWithoutStore(t *testing.T) {
	st := &fakeRuns{startErr: errors.New("db down")}
	clock := &fakeTime{t: ist("2026-12-11 08:59")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ran := 0
	r := &Runner{Store: st, Now: clock.Now, Sleep: clock.Sleep, Jobs: []Job{
		{Name: "sync", Schedule: Schedule{{Hour: 9}}, Manual: true, Run: func(context.Context) (Result, error) { ran++; cancel(); return Result{}, nil }},
	}}
	r.Loop(ctx)
	if ran != 1 {
		t.Fatal("schedule nahi chala")
	}
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err == nil {
		t.Fatal("record ke bina manual chala")
	}
}

// Overview: cards, next time, cooldown, reconciler/queue ginti.
func TestOverview(t *testing.T) {
	st, clock := &fakeRuns{}, &fakeTime{t: ist("2026-12-11 10:00")}
	r := &Runner{Store: st, Cooldown: 5 * time.Minute, Now: clock.Now, Jobs: []Job{
		{Name: "sync", Schedule: Schedule{{Hour: 18}}, Manual: true, Run: ok},
		{Name: "holidays", Manual: true, Run: ok},
	}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Loop(ctx) // sirf "next" bharne ke liye
	if _, err := r.Trigger(context.Background(), "sync", "a@example.com", nil); err != nil {
		t.Fatal(err)
	}
	st.waitDone(t)
	tick := clock.t.Add(-time.Minute)
	o, err := r.Overview(context.Background(), Extra{ReconcileEvery: 2 * time.Minute, QueueEnabled: true,
		ReconcileTick: func() (time.Time, int, int, bool) { return tick, 4, 1, true }})
	if err != nil {
		t.Fatal(err)
	}
	s, h := o.Jobs[0], o.Jobs[1]
	if s.Job != "sync" || s.NextAt == nil || !s.NextAt.Equal(ist("2026-12-11 18:00")) || s.Last == nil || s.Last.Status != StatusSuccess ||
		s.Blocked != "cooldown" || s.CooldownSeconds < 299 || s.Schedule != "18:00" {
		t.Fatalf("sync %+v", s)
	}
	if h.NextAt != nil || h.Last != nil || h.Blocked != "" || !h.Manual {
		t.Fatalf("holidays %+v", h)
	}
	if o.Reconciler.Watching != 3 || o.Reconciler.LastChecked != 4 || !o.Reconciler.Enabled || o.Queue.Queued != 2 || !o.Queue.Enabled ||
		o.Session.LoginsToday != 1 || o.CooldownSeconds != 300 {
		t.Fatalf("%+v", o)
	}
}
