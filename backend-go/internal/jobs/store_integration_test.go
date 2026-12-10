package jobs

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore asli DB par, ipo_app ke haq se (TEST_DATABASE_URL = superuser; migration 20261217000000).
func TestIntegrationRunStore(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	super, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(super.Close)
	var ok bool
	if err := super.QueryRow(ctx, `select to_regclass('public.job_runs') is not null`).Scan(&ok); err != nil || !ok {
		t.Skip("20261217000000 not applied")
	}
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "set role ipo_app")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	clean := func() {
		super.Exec(ctx, `delete from public.job_runs`)        //nolint:errcheck
		super.Exec(ctx, `delete from public.nse_session_log`) //nolint:errcheck
	}
	clean()
	t.Cleanup(clean)

	st := &PGStore{Pool: pool}
	now := time.Date(2026, 12, 11, 6, 0, 0, 0, time.UTC) // 11:30 IST
	by := "admin@example.com"

	// Start: ek job ki ek hi running row (unique index); doosra job chal sakta hai.
	id1, err := st.Start(ctx, "sync", TriggerManual, &by, now.Add(-10*time.Minute))
	if err != nil || id1 == "" {
		t.Fatal(err)
	}
	if _, err := st.Start(ctx, "sync", TriggerSchedule, nil, now); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("doosra running sync: %v", err)
	}
	id2, err := st.Start(ctx, "allotment", TriggerSchedule, nil, now.Add(-5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	// Manual ke saath admin zaroori (DB check).
	if _, err := st.Start(ctx, "holidays", TriggerManual, nil, now); err == nil {
		t.Fatal("manual bina admin ke ban gaya")
	}
	if _, err := st.Start(ctx, "queue", TriggerSchedule, nil, now); err == nil {
		t.Fatal("anjaan job ban gaya")
	}

	if err := st.Finish(ctx, id1, StatusSuccess, map[string]any{"created": 2, "updated": 1}, "", now.Add(-9*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Bachi running row -> interrupted.
	if n, err := st.Interrupt(ctx, "", now); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// Khatam ho chuki row par Finish kuch nahi badalta.
	if err := st.Finish(ctx, id2, StatusSuccess, nil, "", now); err != nil {
		t.Fatal(err)
	}
	latest, err := st.Latest(ctx)
	if err != nil || len(latest) != 2 {
		t.Fatal(latest, err)
	}
	if s := latest["sync"]; s.Status != StatusSuccess || s.FinishedAt == nil || string(s.Summary) == "" || s.Error != nil ||
		s.TriggeredBy == nil || *s.TriggeredBy != by {
		t.Fatalf("%+v", s)
	}
	if a := latest["allotment"]; a.Status != StatusFailed || a.Error == nil || *a.Error != "interrupted" || a.FinishedAt == nil || a.Summary != nil {
		t.Fatalf("%+v", a)
	}
	// Skipped + lamba error.
	id3, err := st.Start(ctx, "sync", TriggerSchedule, nil, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Finish(ctx, id3, StatusSkipped, map[string]any{"reason": "locked"}, "", now); err != nil {
		t.Fatal(err)
	}

	manual, err := st.LastManual(ctx)
	if err != nil || len(manual) != 1 || !manual["sync"].Equal(now.Add(-10*time.Minute)) {
		t.Fatal(manual, err)
	}

	// List: naya pehle; filters; cursor.
	all, err := st.List(ctx, RunFilter{Limit: 10})
	if err != nil || len(all) != 3 || all[0].ID != id3 || all[1].ID != id2 || all[2].ID != id1 {
		t.Fatalf("%v %+v", err, all)
	}
	if rows, err := st.List(ctx, RunFilter{Job: "sync", Status: StatusSuccess, Limit: 10}); err != nil || len(rows) != 1 || rows[0].ID != id1 {
		t.Fatal(rows, err)
	}
	from, to := now.Add(-6*time.Minute), now.Add(-2*time.Minute)
	if rows, err := st.List(ctx, RunFilter{From: &from, To: &to, Limit: 10}); err != nil || len(rows) != 1 || rows[0].ID != id2 {
		t.Fatal(rows, err)
	}
	page, err := st.List(ctx, RunFilter{Limit: 2, Before: &Cursor{At: all[0].StartedAt, ID: all[0].ID}})
	if err != nil || len(page) != 2 || page[0].ID != id2 {
		t.Fatal(page, err)
	}

	// Session log: aaj (IST) ke safal logins, 24 ghante ke failures.
	for _, e := range []struct {
		kind string
		at   time.Time
	}{
		{SessionLoginOK, now.Add(-2 * time.Hour)},
		{SessionLoginOK, now.Add(-30 * time.Minute)},
		{SessionLoginOK, now.Add(-20 * time.Hour)},       // kal (IST)
		{SessionLoginFailed, now.Add(-3 * time.Hour)},    // 24 ghante ke andar
		{SessionLoginFailed, now.Add(-30 * time.Hour)},   // bahar
		{SessionLoginOK, now.Add(-100 * 24 * time.Hour)}, // 90 din se purana
	} {
		if err := st.LogSession(ctx, e.kind, e.at); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.LogSession(ctx, "token=abc", now); err == nil {
		t.Fatal("anjaan kind darj ho gaya")
	}
	ss, err := st.SessionStats(ctx, now)
	if err != nil || ss.LoginsToday != 2 || ss.Failures24h != 1 || ss.LastLoginAt == nil || !ss.LastLoginAt.Equal(now.Add(-30*time.Minute)) {
		t.Fatalf("%v %+v", err, ss)
	}

	// Prune: 90 din se purani rows (dono tables); chalu run kabhi nahi.
	old, err := st.Start(ctx, "holidays", TriggerManual, &by, now.Add(-100*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Finish(ctx, old, StatusFailed, nil, "x", now.Add(-100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.Prune(ctx, now.Add(-KeepRuns)); err != nil {
		t.Fatal(err)
	}
	var runs, sessions int
	if err := super.QueryRow(ctx, `select (select count(*) from public.job_runs), (select count(*) from public.nse_session_log)`).Scan(&runs, &sessions); err != nil {
		t.Fatal(err)
	}
	if runs != 3 || sessions != 5 {
		t.Fatalf("prune ke baad runs=%d sessions=%d", runs, sessions)
	}

	// Watch: sirf chale (ginti applications par nirbhar).
	if _, err := st.Watch(ctx); err != nil {
		t.Fatal(err)
	}

	// ipo_api job_runs nahi padh sakta.
	tx, err := super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `set local role ipo_api`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `select 1 from public.job_runs`); err == nil {
		t.Fatal("ipo_api ne job_runs padh liya")
	}
}
