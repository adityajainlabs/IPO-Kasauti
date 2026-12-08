package apply

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// cmd/allotment: NSE allotment/{from}/{to} se hamari submitted applications ke nateeje.
// NSE: ek session se 15 min me ek window call. Ek run = zyada se zyada EK call.

const (
	// JobName: eipo_job_state ki row.
	JobName = "allotment_window"
	// JobInterval: do window calls ke beech kam se kam.
	JobInterval = 15 * time.Minute
	// WindowMaxRows: NSE ek baar me itne tak deta hai; itne aaye to aage kuch chhoota ho sakta hai.
	WindowMaxRows = 25000
)

// JobStore: job ka DB (role ipo_app).
type JobStore interface {
	// JobState: row na ho to dono nil.
	JobState(ctx context.Context) (lastTo, lastRun *time.Time, err error)
	// OldestOpen: sabse purani asli (dry run nahi) submitted application jiska nateeja nahi aaya.
	OldestOpen(ctx context.Context) (*time.Time, error)
	// Claim: last_run_at = now, sirf agar pichhla run JobInterval se purana. false = kisi aur ne
	// abhi chalaya.
	Claim(ctx context.Context, now time.Time) (bool, error)
	SaveLastTo(ctx context.Context, to time.Time) error
	// ApplyAllotment: hamari asli submitted application (number + symbol) par nateeja. false = hamari nahi.
	ApplyAllotment(ctx context.Context, symbol, number string, qty int64, pricePaise *int64, at time.Time) (bool, error)
}

// WindowFetcher: *eipo.Client.
type WindowFetcher interface {
	AllotmentWindow(ctx context.Context, from, to time.Time) ([]eipo.Allotment, error)
}

// JobPlan: NSE call se pehle ka faisla. Skip != "" = NSE call nahi.
type JobPlan struct {
	From, To time.Time
	Skip     string
}

// PlanJob: DB dekh kar window tay karo. NSE ko nahi chhoota.
func PlanJob(ctx context.Context, st JobStore, now time.Time) (JobPlan, error) {
	lastTo, lastRun, err := st.JobState(ctx)
	if err != nil {
		return JobPlan{}, err
	}
	if lastRun != nil && now.Sub(*lastRun) < JobInterval {
		next := lastRun.Add(JobInterval).In(eipo.IST).Format("15:04:05")
		return JobPlan{Skip: "pichhla window call " + JobInterval.String() + " se kam pehle; agla " + next + " IST ke baad"}, nil
	}
	oldest, err := st.OldestOpen(ctx)
	if err != nil {
		return JobPlan{}, err
	}
	if oldest == nil {
		return JobPlan{Skip: "koi submitted application bina nateeje ke nahi"}, nil
	}
	from := *oldest
	if lastTo != nil && lastTo.After(from) {
		from = *lastTo
	}
	if !from.Before(now) {
		return JobPlan{Skip: "window khaali (from >= ab)"}, nil
	}
	return JobPlan{From: from.Truncate(time.Second), To: now.Truncate(time.Second)}, nil
}

// JobSummary: run ka hisaab (dusre applications ki koi detail nahi).
type JobSummary struct {
	Rows, Ours, Allotted, Others int
	Truncated                    bool
}

func (s JobSummary) Line() string {
	l := fmt.Sprintf("NSE rows %d: hamari %d (allotted %d), baaki %d (na save, na log)", s.Rows, s.Ours, s.Allotted, s.Others)
	if s.Truncated {
		l += fmt.Sprintf("; CHETAVANI: %d rows = NSE ki seema, kuch chhoota ho sakta hai: last_to aage nahi badhaya", WindowMaxRows)
	}
	return l
}

// ErrClaimed: kisi aur run ne abhi window call kiya.
var ErrClaimed = errors.New("doosra run abhi chala: is baar NSE call nahi")

// RunJob: Claim -> EK window call -> hamari rows save -> last_to. dryRun = NSE call hota hai (aur
// 15 min gina jaata hai) par nateeje/last_to save nahi.
func RunJob(ctx context.Context, st JobStore, nse WindowFetcher, plan JobPlan, now time.Time, dryRun bool) (JobSummary, error) {
	var sum JobSummary
	ok, err := st.Claim(ctx, now)
	if err != nil {
		return sum, err
	}
	if !ok {
		return sum, ErrClaimed
	}
	rows, err := nse.AllotmentWindow(ctx, plan.From, plan.To)
	if err != nil {
		return sum, err
	}
	sum.Rows = len(rows)
	sum.Truncated = len(rows) >= WindowMaxRows
	for i := range rows {
		r := &rows[i]
		qty, price := allotmentValues(r)
		if qty == nil {
			sum.Others++
			continue
		}
		if dryRun {
			continue
		}
		mine, err := st.ApplyAllotment(ctx, string(r.Symbol), string(r.ApplicationNumber), *qty, price, now)
		if err != nil {
			return sum, err
		}
		if !mine {
			sum.Others++
			continue
		}
		sum.Ours++
		if *qty > 0 {
			sum.Allotted++
		}
	}
	if !dryRun && !sum.Truncated {
		if err := st.SaveLastTo(ctx, plan.To); err != nil {
			return sum, err
		}
	}
	return sum, nil
}

// JobDB: JobStore ek pgx connection par.
type JobDB struct {
	Conn interface {
		Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
		QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	}
}

func (j JobDB) JobState(ctx context.Context) (*time.Time, *time.Time, error) {
	var lastTo, lastRun *time.Time
	err := j.Conn.QueryRow(ctx, `select last_to, last_run_at from public.eipo_job_state where name = $1`, JobName).
		Scan(&lastTo, &lastRun)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	return lastTo, lastRun, err
}

func (j JobDB) OldestOpen(ctx context.Context) (*time.Time, error) {
	var t *time.Time
	err := j.Conn.QueryRow(ctx, `select min(created_at) from public.applications
		where status = 'submitted' and not dry_run and allotted_quantity is null`).Scan(&t)
	return t, err
}

func (j JobDB) Claim(ctx context.Context, now time.Time) (bool, error) {
	if _, err := j.Conn.Exec(ctx, `insert into public.eipo_job_state (name) values ($1) on conflict (name) do nothing`, JobName); err != nil {
		return false, err
	}
	tag, err := j.Conn.Exec(ctx, `update public.eipo_job_state set last_run_at = $2::timestamptz, updated_at = now()
		where name = $1 and (last_run_at is null or last_run_at <= $2::timestamptz - $3::interval)`,
		JobName, now, fmt.Sprintf("%d seconds", int(JobInterval.Seconds())))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (j JobDB) SaveLastTo(ctx context.Context, to time.Time) error {
	_, err := j.Conn.Exec(ctx, `update public.eipo_job_state set last_to = $2, updated_at = now() where name = $1`, JobName, to)
	return err
}

func (j JobDB) ApplyAllotment(ctx context.Context, symbol, number string, qty int64, pricePaise *int64, at time.Time) (bool, error) {
	var id string
	err := j.Conn.QueryRow(ctx, `update public.applications set allotted_quantity = $3,
		allotment_price = coalesce($4::bigint / 100.0, allotment_price), allotment_checked_at = $5, updated_at = now()
		where application_number = $1 and symbol = $2 and status = 'submitted' and not dry_run
		returning id::text`, number, symbol, qty, pricePaise, at).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := addEvent(ctx, j.Conn, id, "nse.allotment.window", 200, map[string]any{"allotted_quantity": qty}); err != nil {
		return false, err
	}
	return true, nil
}
