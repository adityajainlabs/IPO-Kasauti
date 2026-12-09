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
}

func (a *Allotment) Run(ctx context.Context) error {
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	log := a.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	t := now()
	plan, err := apply.PlanJob(ctx, a.Store, t)
	if err != nil {
		return err
	}
	if plan.Skip != "" {
		log.InfoContext(ctx, "allotment: NSE call nahi", "why", plan.Skip)
		return nil
	}
	sum, err := apply.RunJob(ctx, a.Store, a.NSE, plan, t, false)
	if errors.Is(err, apply.ErrClaimed) {
		log.InfoContext(ctx, "allotment: doosra run abhi chala, is baar nahi")
		return nil
	}
	if err != nil {
		return err
	}
	if sum.Truncated {
		log.WarnContext(ctx, "allotment: NSE ki row seema poori, kuch chhoota ho sakta hai", "summary", sum.Line())
		return nil
	}
	log.InfoContext(ctx, sum.Line())
	return nil
}
