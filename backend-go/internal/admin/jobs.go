package admin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/jobs"
)

// Admin "Jobs": sync / holidays / allotment ka haal, itihaas aur manual run.
// Queue sender aur reconciler sirf dikhte hain; unka manual run nahi (400).

const (
	defaultRunLimit = 50
	maxRunLimit     = 200
	// RefreshCooldown: ek application par admin ka "NSE se refresh", itne me ek baar.
	RefreshCooldown = time.Minute
)

// JobsAPI: jobs.Runner (server me adapter). nil = JOBS_ENABLED nahi (503 jobs_disabled).
type JobsAPI interface {
	Overview(ctx context.Context) (*jobs.Overview, error)
	Runs(ctx context.Context, f jobs.RunFilter) ([]jobs.Run, error)
	Trigger(ctx context.Context, job, by string, audit func(context.Context) error) (string, error)
}

var (
	jobNames    = []string{"sync", "holidays", "allotment"}
	runStatuses = []string{jobs.StatusRunning, jobs.StatusSuccess, jobs.StatusFailed, jobs.StatusSkipped}
)

func oneOf(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// humanWait: "4m 12s" / "38s".
func humanWait(d time.Duration) string {
	secs := int(d.Seconds())
	if d > time.Duration(secs)*time.Second {
		secs++
	}
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	return fmt.Sprintf("%dm %ds", secs/60, secs%60)
}

func waitSeconds(d time.Duration) int {
	secs := int(d.Seconds())
	if d > time.Duration(secs)*time.Second {
		secs++
	}
	return secs
}

// triggerErr: jobs.Runner ke inkaar -> HTTP.
func (s *Service) triggerErr(ctx context.Context, err error) error {
	var busy *jobs.BusyError
	var cool *jobs.CooldownError
	var login *jobs.LoginBlockedError
	var api *apierr.Error
	switch {
	case errors.As(err, &api):
		return api
	case errors.Is(err, jobs.ErrNotManual):
		return apierr.New(http.StatusBadRequest, "job_not_manual",
			"Only sync, holidays and allotment can be run manually. The queue sender and the reconciler run on their own.", nil)
	case errors.As(err, &login):
		return apierr.New(http.StatusLocked, "nse_login_failed",
			"NSE login has failed recently, so manual runs are blocked. Check the NSE credentials on the server and clear the failure counter first.",
			map[string]any{"failure_counter": login.Failures})
	case errors.As(err, &busy):
		msg := "A job is running right now. Try again when it finishes."
		if busy.Job != "" {
			msg = "The " + busy.Job + " job is running right now. Try again when it finishes."
		}
		return apierr.New(http.StatusConflict, "job_running", msg, map[string]any{"running": busy.Job})
	case errors.As(err, &cool):
		return apierr.New(http.StatusTooManyRequests, "job_cooldown",
			"This job was run manually a moment ago. Try again in "+humanWait(cool.Wait)+".",
			map[string]any{"retry_after_seconds": waitSeconds(cool.Wait)})
	case errors.Is(err, jobs.ErrNoStore):
		return apierr.New(http.StatusServiceUnavailable, "jobs_disabled", "Jobs are not enabled on this server.", nil)
	}
	return s.dbErr(ctx, "job trigger", err)
}

type jobsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[jobs.Overview]
}

type runsInput struct {
	Job    string `query:"job" doc:"sync, holidays ya allotment"`
	Status string `query:"status" doc:"running, success, failed ya skipped"`
	From   string `query:"from" doc:"RFC 3339; is waqt se (shaamil)"`
	To     string `query:"to" doc:"RFC 3339; is waqt se pehle"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" doc:"Default 50"`
	Cursor string `query:"cursor" doc:"Pichhle jawab ka next_cursor"`
}

// RunList: history ka ek panna.
type RunList struct {
	Items      []jobs.Run `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

type runsOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[RunList]
}

type runJobInput struct {
	Job string `path:"job"`
}

// RunStarted: manual run shuru hua (background me chal raha hai).
type RunStarted struct {
	RunID string `json:"run_id"`
	Job   string `json:"job"`
}

type runJobOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[RunStarted]
}

func encodeCursor(r jobs.Run) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(r.StartedAt.UnixNano(), 10) + ":" + r.ID))
}

func decodeCursor(s string) (*jobs.Cursor, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	ns, id, ok := strings.Cut(string(b), ":")
	n, err := strconv.ParseInt(ns, 10, 64)
	if !ok || err != nil || !uuidRe.MatchString(id) {
		return nil, false
	}
	return &jobs.Cursor{At: time.Unix(0, n), ID: id}, true
}

func queryErr(field, code string) error {
	return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
		[]map[string]string{{"field": field, "code": code}})
}

func registerJobs(g huma.API, service func() (*Service, error)) {
	api := func() (*Service, JobsAPI, error) {
		s, err := service()
		if err != nil {
			return nil, nil, err
		}
		if s.Jobs == nil {
			return nil, nil, apierr.New(http.StatusServiceUnavailable, "jobs_disabled", "Jobs are not enabled on this server.", nil)
		}
		return s, s.Jobs, nil
	}

	huma.Register(g, huma.Operation{
		OperationID: "admin-jobs", Method: http.MethodGet, Path: "/jobs",
		Summary: "Jobs: last run, next run, reconciler, queue and NSE session",
	}, func(ctx context.Context, _ *struct{}) (*jobsOutput, error) {
		s, j, err := api()
		if err != nil {
			return nil, err
		}
		o, err := j.Overview(ctx)
		if err != nil {
			return nil, s.triggerErr(ctx, err)
		}
		return &jobsOutput{CacheControl: noStore, Body: apierr.Envelope[jobs.Overview]{Data: *o}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-job-runs", Method: http.MethodGet, Path: "/jobs/runs",
		Summary: "Job run history (latest first)", Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *runsInput) (*runsOutput, error) {
		s, j, err := api()
		if err != nil {
			return nil, err
		}
		f := jobs.RunFilter{Job: strings.TrimSpace(in.Job), Status: strings.TrimSpace(in.Status), Limit: in.Limit}
		if f.Job != "" && !oneOf(jobNames, f.Job) {
			return nil, queryErr("job", "unknown_job")
		}
		if f.Status != "" && !oneOf(runStatuses, f.Status) {
			return nil, queryErr("status", "unknown_status")
		}
		if f.Limit == 0 {
			f.Limit = defaultRunLimit
		}
		if f.Limit > maxRunLimit {
			f.Limit = maxRunLimit
		}
		for _, p := range []struct {
			name, raw string
			dst       **time.Time
		}{{"from", in.From, &f.From}, {"to", in.To, &f.To}} {
			if p.raw == "" {
				continue
			}
			t, err := time.Parse(time.RFC3339, p.raw)
			if err != nil {
				return nil, queryErr(p.name, "invalid_time")
			}
			*p.dst = &t
		}
		if in.Cursor != "" {
			c, ok := decodeCursor(in.Cursor)
			if !ok {
				return nil, queryErr("cursor", "invalid_cursor")
			}
			f.Before = c
		}
		f.Limit++ // ek zyada: aage aur hai ya nahi
		rows, err := j.Runs(ctx, f)
		if err != nil {
			return nil, s.triggerErr(ctx, err)
		}
		out := RunList{Items: rows}
		if len(rows) == f.Limit {
			out.Items = rows[:f.Limit-1]
			c := encodeCursor(out.Items[len(out.Items)-1])
			out.NextCursor = &c
		}
		if out.Items == nil {
			out.Items = []jobs.Run{}
		}
		return &runsOutput{CacheControl: noStore, Body: apierr.Envelope[RunList]{Data: out}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-run-job", Method: http.MethodPost, Path: "/jobs/{job}/run",
		Summary:       "Run sync, holidays or allotment now (in the background; uses the live NSE session)",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusBadRequest, http.StatusConflict, http.StatusLocked, http.StatusTooManyRequests},
	}, func(ctx context.Context, in *runJobInput) (*runJobOutput, error) {
		s, j, err := api()
		if err != nil {
			return nil, err
		}
		job := strings.ToLower(strings.TrimSpace(in.Job))
		if !oneOf(jobNames, job) {
			return nil, s.triggerErr(ctx, jobs.ErrNotManual)
		}
		st, ok := s.Store.(AppStore)
		if !ok {
			return nil, apierr.New(http.StatusServiceUnavailable, "admin_not_configured", "Admin is not configured.", nil)
		}
		u, _ := auth.FromContext(ctx)
		// Audit row saari jaanch ke baad, run se theek pehle; na likhe to run bhi nahi.
		id, err := j.Trigger(ctx, job, u.Email, func(ctx context.Context) error {
			if err := st.LogAction(ctx, u.Email, "job.run", "", job); err != nil {
				return s.dbErr(ctx, "audit job run", err)
			}
			return nil
		})
		if err != nil {
			return nil, s.triggerErr(ctx, err)
		}
		s.log().InfoContext(ctx, "manual job run", "job", job, "run_id", id, "admin", auth.MaskEmail(u.Email))
		return &runJobOutput{CacheControl: noStore, Body: apierr.Envelope[RunStarted]{Data: RunStarted{RunID: id, Job: job}}}, nil
	})
}

// refreshWait: is application par pichhla admin refresh kab hua. 0 = abhi ho sakta hai (aur
// waqt darj ho gaya).
func (s *Service) refreshWait(id string) time.Duration {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshAt == nil {
		s.refreshAt = map[string]time.Time{}
	}
	for k, at := range s.refreshAt {
		if now.Sub(at) >= RefreshCooldown {
			delete(s.refreshAt, k)
		}
	}
	if at, ok := s.refreshAt[id]; ok {
		return RefreshCooldown - now.Sub(at)
	}
	s.refreshAt[id] = now
	return 0
}
