package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
)

// Allotment: cmd/allotment --yes jaisa ek run. 15 min wala guard DB (eipo_job_state) me hai,
// isliye cmd/allotment ke saath bhi do window calls nahi.
type Allotment struct {
	Store apply.JobStore
	NSE   apply.WindowFetcher
	Log   *slog.Logger
	Now   func() time.Time
	// Pending: submitted applications jinka nateeja abhi nahi (summary ke liye). nil = ginti nahi.
	Pending func(ctx context.Context) (int64, error)
}

func (a *Allotment) Run(ctx context.Context) (Result, error) {
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	log := a.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	t := now()
	summary := map[string]any{}
	if a.Pending != nil {
		n, err := a.Pending(ctx)
		if err != nil {
			return Result{}, err
		}
		summary["pending"] = n
	}
	plan, err := apply.PlanJob(ctx, a.Store, t)
	if err != nil {
		return Result{}, err
	}
	if plan.Skip != "" {
		log.InfoContext(ctx, "allotment: NSE call nahi", "why", plan.Skip)
		summary["reason"] = plan.Skip
		return Result{Skipped: true, Summary: summary}, nil
	}
	sum, err := apply.RunJob(ctx, a.Store, a.NSE, plan, t, false)
	if errors.Is(err, apply.ErrClaimed) {
		log.InfoContext(ctx, "allotment: doosra run abhi chala, is baar nahi")
		summary["reason"] = "another run just called NSE (15 minute rule)"
		return Result{Skipped: true, Summary: summary}, nil
	}
	if err != nil {
		return Result{}, err
	}
	summary["nse_rows"], summary["results_found"], summary["allotted"] = sum.Rows, sum.Ours, sum.Allotted
	if sum.Truncated {
		log.WarnContext(ctx, "allotment: NSE ki row seema poori, kuch chhoota ho sakta hai", "summary", sum.Line())
		summary["truncated"] = true
		return Result{Summary: summary}, nil
	}
	log.InfoContext(ctx, sum.Line())
	return Result{Summary: summary}, nil
}
