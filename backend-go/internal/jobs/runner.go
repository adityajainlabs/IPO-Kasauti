package jobs

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Job: ek kaam aur uska schedule.
type Job struct {
	Name     string
	Schedule Schedule
	Timeout  time.Duration
	Run      func(ctx context.Context) error
}

// Runner: saare jobs ek hi goroutine me, ek ke baad ek (kabhi do saath nahi). Ek job lamba
// chale aur doosre ka waqt nikal jaaye to woh turant uske baad ek baar chalta hai.
type Runner struct {
	Jobs []Job
	Log  *slog.Logger
	// Now/Sleep: tests ke liye. nil = asli ghadi.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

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

// Start: background loop. stop() chalta job ka context band karta hai aur uske lautne tak rukta hai.
func (r *Runner) Start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.Loop(ctx)
	}()
	var once sync.Once
	return func() { once.Do(func() { cancel(); wg.Wait() }) }
}

// Loop: ctx band hone tak.
func (r *Runner) Loop(ctx context.Context) {
	if len(r.Jobs) == 0 {
		return
	}
	next := make([]time.Time, len(r.Jobs))
	start := r.now()
	for i, j := range r.Jobs {
		next[i] = j.Schedule.Next(start)
		r.log().InfoContext(ctx, "job scheduled", "job", j.Name, "next", next[i].Format(time.RFC3339))
	}
	for ctx.Err() == nil {
		i := 0
		for k := range next {
			if next[k].Before(next[i]) {
				i = k
			}
		}
		if next[i].IsZero() {
			return
		}
		if d := next[i].Sub(r.now()); d > 0 {
			if err := r.sleep(ctx, d); err != nil {
				return
			}
		}
		r.runOne(ctx, r.Jobs[i])
		next[i] = r.Jobs[i].Schedule.Next(r.now())
	}
}

func (r *Runner) runOne(ctx context.Context, j Job) {
	timeout := j.Timeout
	if timeout <= 0 {
		timeout = 25 * time.Minute
	}
	jctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	began := r.now()
	defer func() {
		// Ek job ka panic poore API ko na giraye.
		if p := recover(); p != nil {
			r.log().ErrorContext(ctx, "job panic", "job", j.Name)
		}
	}()
	if err := j.Run(jctx); err != nil {
		r.log().WarnContext(ctx, "job failed", append([]any{"job", j.Name, "took", r.now().Sub(began).Round(time.Millisecond).String()}, errFields(err)...)...)
		return
	}
	r.log().InfoContext(ctx, "job done", "job", j.Name, "took", r.now().Sub(began).Round(time.Millisecond).String())
}
