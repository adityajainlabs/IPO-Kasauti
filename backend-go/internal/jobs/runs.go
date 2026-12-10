package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// job_runs (migration 20261217000000): har run ka record. Sirf ipo_app (API ka app pool).

const (
	TriggerSchedule = "schedule"
	TriggerManual   = "manual"

	StatusRunning = "running"
	StatusSuccess = "success"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"

	// KeepRuns: itne din se purani job_runs / nse_session_log rows sync ke ant me hatti hain.
	KeepRuns = 90 * 24 * time.Hour

	SessionLoginOK     = "login_ok"
	SessionLoginFailed = "login_failed"

	maxErrorLen = 500
)

// Result: ek run ka nateeja. Skipped = kaam ki zaroorat nahi thi (NSE call nahi hui).
type Result struct {
	Skipped bool
	Summary map[string]any
}

// Run: job_runs ki ek row.
type Run struct {
	ID          string          `json:"id"`
	Job         string          `json:"job"`
	Trigger     string          `json:"trigger" enum:"schedule,manual"`
	TriggeredBy *string         `json:"triggered_by"`
	StartedAt   time.Time       `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	Status      string          `json:"status" enum:"running,success,failed,skipped"`
	Summary     json.RawMessage `json:"summary"`
	Error       *string         `json:"error"`
}

// Cursor: history ka agla panna (started_at, id se pehle).
type Cursor struct {
	At time.Time
	ID string
}

// RunFilter: history ke filter. Khaali = sab.
type RunFilter struct {
	Job, Status string
	From, To    *time.Time
	Limit       int
	Before      *Cursor
}

// SessionStats: NSE login ka haal (nse_session_log se).
type SessionStats struct {
	LastLoginAt *time.Time
	LoginsToday int // aaj (IST) ke safal logins
	Failures24h int // pichhle 24 ghante ke fail logins (sirf dikhane ke liye)
}

// WatchStats: reconciler aur queue ki ginti (applications se).
type WatchStats struct {
	Watching   int64   // pending/submitted jinka payment ka final haal abhi nahi
	Queued     int64   // queue me (NSE ko nahi gayi)
	NextSendOn *string // sabse pehli queued_for tareekh (YYYY-MM-DD)
	OpenResult int64   // submitted, allotment nateeja abhi nahi
}

// ErrAlreadyRunning: is job ki ek 'running' row pehle se hai (unique index).
var ErrAlreadyRunning = errors.New("job already running")

// RunStore: job_runs / nse_session_log.
type RunStore interface {
	Start(ctx context.Context, job, trigger string, by *string, at time.Time) (string, error)
	Finish(ctx context.Context, id, status string, summary map[string]any, errText string, at time.Time) error
	// Interrupt: bachi 'running' rows -> failed "interrupted". job khaali = sab.
	Interrupt(ctx context.Context, job string, at time.Time) (int64, error)
	Prune(ctx context.Context, before time.Time) error
	Latest(ctx context.Context) (map[string]Run, error)
	LastManual(ctx context.Context) (map[string]time.Time, error)
	List(ctx context.Context, f RunFilter) ([]Run, error)
	LogSession(ctx context.Context, kind string, at time.Time) error
	SessionStats(ctx context.Context, now time.Time) (SessionStats, error)
	Watch(ctx context.Context) (WatchStats, error)
}

// PGStore: RunStore, app pool (ipo_app) par.
type PGStore struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

func (s *PGStore) ctx(ctx context.Context) (context.Context, context.CancelFunc) {
	d := s.Timeout
	if d <= 0 {
		d = 10 * time.Second
	}
	return context.WithTimeout(ctx, d)
}

func (s *PGStore) Start(ctx context.Context, job, trigger string, by *string, at time.Time) (string, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var id string
	err := s.Pool.QueryRow(ctx, `insert into public.job_runs (job, trigger, triggered_by, started_at)
		values ($1, $2, $3, $4) returning id::text`, job, trigger, by, at).Scan(&id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return "", ErrAlreadyRunning
	}
	return id, err
}

func (s *PGStore) Finish(ctx context.Context, id, status string, summary map[string]any, errText string, at time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var sum any
	if summary != nil {
		b, err := json.Marshal(summary)
		if err != nil {
			return err
		}
		sum = string(b)
	}
	_, err := s.Pool.Exec(ctx, `update public.job_runs set status = $2, summary = $3::jsonb,
		error = nullif($4, ''), finished_at = greatest($5::timestamptz, started_at)
		where id = $1::uuid and status = 'running'`, id, status, sum, errText, at)
	return err
}

func (s *PGStore) Interrupt(ctx context.Context, job string, at time.Time) (int64, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tag, err := s.Pool.Exec(ctx, `update public.job_runs set status = 'failed', error = 'interrupted',
		finished_at = greatest($2::timestamptz, started_at)
		where status = 'running' and ($1 = '' or job = $1)`, job, at)
	return tag.RowsAffected(), err
}

func (s *PGStore) Prune(ctx context.Context, before time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	if _, err := s.Pool.Exec(ctx, `delete from public.job_runs where started_at < $1 and status <> 'running'`, before); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `delete from public.nse_session_log where at < $1`, before)
	return err
}

const runCols = `id::text, job, trigger, triggered_by, started_at, finished_at, status, summary, error`

func scanRuns(rows pgx.Rows) ([]Run, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Run, error) {
		var x Run
		var sum []byte
		err := r.Scan(&x.ID, &x.Job, &x.Trigger, &x.TriggeredBy, &x.StartedAt, &x.FinishedAt, &x.Status, &sum, &x.Error)
		if len(sum) > 0 {
			x.Summary = json.RawMessage(sum)
		}
		return x, err
	})
}

func (s *PGStore) Latest(ctx context.Context) (map[string]Run, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select distinct on (job) `+runCols+`
		from public.job_runs order by job, started_at desc, id desc`)
	if err != nil {
		return nil, err
	}
	list, err := scanRuns(rows)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Run, len(list))
	for _, r := range list {
		out[r.Job] = r
	}
	return out, nil
}

func (s *PGStore) LastManual(ctx context.Context) (map[string]time.Time, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select job, max(started_at) from public.job_runs where trigger = 'manual' group by job`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var job string
		var at time.Time
		if err := rows.Scan(&job, &at); err != nil {
			return nil, err
		}
		out[job] = at
	}
	return out, rows.Err()
}

func (s *PGStore) List(ctx context.Context, f RunFilter) ([]Run, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var curAt *time.Time
	curID := ""
	if f.Before != nil {
		curAt, curID = &f.Before.At, f.Before.ID
	}
	rows, err := s.Pool.Query(ctx, `select `+runCols+` from public.job_runs
		where ($1 = '' or job = $1) and ($2 = '' or status = $2)
		  and ($3::timestamptz is null or started_at >= $3) and ($4::timestamptz is null or started_at < $4)
		  and ($5::timestamptz is null or (started_at, id) < ($5, $6::uuid))
		order by started_at desc, id desc limit $7`,
		f.Job, f.Status, f.From, f.To, curAt, nullUUID(curID), f.Limit)
	if err != nil {
		return nil, err
	}
	return scanRuns(rows)
}

func nullUUID(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *PGStore) LogSession(ctx context.Context, kind string, at time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `insert into public.nse_session_log (kind, at) values ($1, $2)`, kind, at)
	return err
}

func (s *PGStore) SessionStats(ctx context.Context, now time.Time) (SessionStats, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var st SessionStats
	err := s.Pool.QueryRow(ctx, `select max(at) filter (where kind = 'login_ok'),
		count(*) filter (where kind = 'login_ok'
		  and (at at time zone 'Asia/Kolkata')::date = ($1::timestamptz at time zone 'Asia/Kolkata')::date),
		count(*) filter (where kind = 'login_failed' and at > $1::timestamptz - interval '24 hours')
		from public.nse_session_log where at > $1::timestamptz - interval '91 days'`, now).
		Scan(&st.LastLoginAt, &st.LoginsToday, &st.Failures24h)
	return st, err
}

// Watch: reconciler ki ginti = reconcileDue ka mota roop (payment final nahi); barik niyam
// (IPO band hone ke baad ke din, cancel ki nigrani) apply.PendingForReconcile me hai.
func (s *PGStore) Watch(ctx context.Context) (WatchStats, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var w WatchStats
	err := s.Pool.QueryRow(ctx, `select
		count(*) filter (where status in ('pending', 'submitted')
		  and not (status = 'submitted' and upi_payment_status in (100, 110, 1, 11, 12, 13, 21, 22, 31))),
		count(*) filter (where status = 'queued'),
		min(queued_for) filter (where status = 'queued')::text,
		count(*) filter (where status = 'submitted' and allotted_quantity is null)
		from public.applications where not dry_run`).Scan(&w.Watching, &w.Queued, &w.NextSendOn, &w.OpenResult)
	return w, err
}

var (
	urlQueryRe = regexp.MustCompile(`\?[^\s"')]*`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

// ErrText: job_runs.error ke liye. *eipo.Error ka text (client secrets pehle hi hata chuka), warna
// DB jaisi galti ka secret-free varnan. URL ki query hamesha kaat di jaati hai; 500 akshar tak.
func ErrText(err error) string {
	if err == nil {
		return ""
	}
	var s string
	var e *eipo.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "interrupted"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &e):
		s = e.Error()
	default:
		s = db.DescribeError(err)
	}
	s = strings.TrimSpace(spaceRe.ReplaceAllString(urlQueryRe.ReplaceAllString(s, ""), " "))
	if r := []rune(s); len(r) > maxErrorLen {
		s = string(r[:maxErrorLen])
	}
	if s == "" {
		s = "failed"
	}
	return s
}
