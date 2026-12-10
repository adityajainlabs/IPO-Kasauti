package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/jobs"
)

// fakeJobs: admin.JobsAPI. Trigger jobs.Runner jaisa hi audit callback bulata hai.
type fakeJobs struct {
	err       error
	triggered []string
	filter    jobs.RunFilter
	runs      []jobs.Run
}

func (f *fakeJobs) Overview(context.Context) (*jobs.Overview, error) {
	at := time.Date(2026, 12, 11, 12, 30, 0, 0, time.UTC)
	return &jobs.Overview{Now: at, CooldownSeconds: 300,
		Jobs:    []jobs.Card{{Job: "sync", Manual: true, Schedule: "09:00,18:00", NextAt: &at}},
		Session: jobs.SessionCard{LoginsToday: 1}}, nil
}

func (f *fakeJobs) Runs(_ context.Context, flt jobs.RunFilter) ([]jobs.Run, error) {
	f.filter = flt
	if len(f.runs) > flt.Limit {
		return f.runs[:flt.Limit], nil
	}
	return f.runs, nil
}

func (f *fakeJobs) Trigger(ctx context.Context, job, by string, audit func(context.Context) error) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if err := audit(ctx); err != nil {
		return "", err
	}
	f.triggered = append(f.triggered, job+" by "+by)
	return "99999999-9999-4999-8999-999999999999", nil
}

func TestAdminJobsNeedAdminAndJobs(t *testing.T) {
	other, _ := adminApp(t, "dev@example.com", "boss@gmail.com")
	other.Admin.Jobs = &fakeJobs{}
	for _, c := range [][2]string{{"GET", "/api/v1/admin/jobs"}, {"GET", "/api/v1/admin/jobs/runs"}, {"POST", "/api/v1/admin/jobs/sync/run"}} {
		if rec := other.send(t, c[0], c[1], ""); rec.Code != 403 {
			t.Fatalf("%s %s non-admin: %d", c[0], c[1], rec.Code)
		}
	}
	// JOBS_ENABLED nahi: 503, saaf code.
	a, _ := adminApp(t, "dev@example.com", "dev@example.com")
	if rec := a.send(t, "GET", "/api/v1/admin/jobs", ""); rec.Code != 503 || !strings.Contains(rec.Body.String(), `"jobs_disabled"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAdminJobsOverviewAndRun(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	fj := &fakeJobs{}
	a.Admin.Jobs = fj
	rec := a.send(t, "GET", "/api/v1/admin/jobs", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"job":"sync"`) || !strings.Contains(rec.Body.String(), `"logins_today":1`) ||
		rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	rec = a.send(t, "POST", "/api/v1/admin/jobs/sync/run", "")
	if rec.Code != 202 || !strings.Contains(rec.Body.String(), `"run_id":"99999999-9999-4999-8999-999999999999"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(fj.triggered) != 1 || fj.triggered[0] != "sync by dev@example.com" {
		t.Fatalf("%v", fj.triggered)
	}
	if len(st.audit) != 1 || st.audit[0].Action != "job.run" || *st.audit[0].NewValue != "sync" || st.audit[0].AdminEmail != "dev@example.com" {
		t.Fatalf("audit %+v", st.audit)
	}

	// Queue sender / reconciler / anjaan: 400, runner tak pahunchta hi nahi, audit nahi.
	for _, job := range []string{"queue", "reconciler", "nope"} {
		rec := a.send(t, "POST", "/api/v1/admin/jobs/"+job+"/run", "")
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"job_not_manual"`) {
			t.Fatalf("%s: %d %s", job, rec.Code, rec.Body)
		}
	}
	if len(fj.triggered) != 1 || len(st.audit) != 1 {
		t.Fatal("manual-nahi job chala ya audit hua")
	}
}

func TestAdminJobRunRefusals(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	fj := &fakeJobs{}
	a.Admin.Jobs = fj
	for _, c := range []struct {
		err  error
		code int
		want []string
	}{
		{&jobs.BusyError{Job: "allotment"}, 409, []string{`"job_running"`, `"running":"allotment"`}},
		{&jobs.CooldownError{Wait: 4*time.Minute + 12*time.Second}, 429, []string{`"job_cooldown"`, `"retry_after_seconds":252`, "4m 12s"}},
		{&jobs.LoginBlockedError{Failures: 1}, 423, []string{`"nse_login_failed"`, `"failure_counter":1`}},
		{jobs.ErrNoStore, 503, []string{`"jobs_disabled"`}},
	} {
		fj.err = c.err
		rec := a.send(t, "POST", "/api/v1/admin/jobs/allotment/run", "")
		if rec.Code != c.code {
			t.Fatalf("%v: %d %s", c.err, rec.Code, rec.Body)
		}
		for _, w := range c.want {
			if !strings.Contains(rec.Body.String(), w) {
				t.Fatalf("%v: %s me %s nahi", c.err, rec.Body, w)
			}
		}
	}
	if len(fj.triggered) != 0 || len(st.audit) != 0 {
		t.Fatal("inkaar par bhi chala / audit hua")
	}
}

func TestAdminJobRunsHistory(t *testing.T) {
	a, _ := adminApp(t, "dev@example.com", "dev@example.com")
	by := "dev@example.com"
	t0 := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	fj := &fakeJobs{runs: []jobs.Run{
		{ID: "11111111-1111-4111-8111-111111111111", Job: "sync", Trigger: "manual", TriggeredBy: &by, StartedAt: t0, Status: "success", Summary: json.RawMessage(`{"created":1}`)},
		{ID: "22222222-2222-4222-8222-222222222222", Job: "sync", Trigger: "schedule", StartedAt: t0.Add(-time.Hour), Status: "failed"},
	}}
	a.Admin.Jobs = fj

	rec := a.send(t, "GET", "/api/v1/admin/jobs/runs?job=sync&status=success&from=2026-12-01T00:00:00Z&to=2026-12-12T00:00:00Z&limit=1", "")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Data struct {
			Items      []jobs.Run `json:"items"`
			NextCursor *string    `json:"next_cursor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data.Items) != 1 || out.Data.NextCursor == nil || string(out.Data.Items[0].Summary) != `{"created":1}` {
		t.Fatalf("%s", rec.Body)
	}
	if fj.filter.Job != "sync" || fj.filter.Status != "success" || fj.filter.From == nil || fj.filter.To == nil || fj.filter.Limit != 2 {
		t.Fatalf("%+v", fj.filter)
	}
	// Agla panna: cursor = pehle panne ki aakhri row.
	rec = a.send(t, "GET", "/api/v1/admin/jobs/runs?limit=1&cursor="+*out.Data.NextCursor, "")
	if rec.Code != 200 || fj.filter.Before == nil || fj.filter.Before.ID != "11111111-1111-4111-8111-111111111111" || !fj.filter.Before.At.Equal(t0) {
		t.Fatalf("%d %+v", rec.Code, fj.filter.Before)
	}
	// Aakhri panna: next_cursor null, items khaali list (null nahi).
	fj.runs = nil
	if rec := a.send(t, "GET", "/api/v1/admin/jobs/runs", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items":[]`) ||
		!strings.Contains(rec.Body.String(), `"next_cursor":null`) || fj.filter.Limit != 51 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"job=queue", "status=done", "from=kal", "to=2026-12-11", "cursor=@@", "limit=500"} {
		if rec := a.send(t, "GET", "/api/v1/admin/jobs/runs?"+q, ""); rec.Code != 422 {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
}
