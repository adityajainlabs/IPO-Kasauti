package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound: IPO ipo_public me nahi.
var ErrNotFound = errors.New("not found")

// IPO: admin list ki ek row.
type IPO struct {
	ID          string
	CompanyName string
	Symbol      *string
	Status      string
	OpenDate    *string // YYYY-MM-DD
	CloseDate   *string
	Override    *string // ipo_settings.application_number_prefix; nil = default
	Real        int64   // asli (dry run nahi) applications
	Submitted   int64   // inme se NSE par submitted
	Queued      int64   // asli, abhi queue me (bidding khulne par jaayengi)
}

// Settings: ipo_settings ki row. Row na ho to Prefix/UpdatedAt/UpdatedBy nil.
type Settings struct {
	IPOID     string
	Prefix    *string
	UpdatedAt *time.Time
	UpdatedBy *string
}

// AuditEntry: admin_audit_log ki row (trigger likhta hai).
type AuditEntry struct {
	ID         int64
	At         time.Time
	AdminEmail string
	Action     string
	IPOID      *string
	OldValue   *string
	NewValue   *string
}

// Store: ipo_app role (DATABASE_APP_URL). Tests me fake.
type Store interface {
	ListIPOs(ctx context.Context, limit int) ([]IPO, error)
	// SetPrefix: prefix nil = default par wapas. changed false = pehle se yahi tha (kuch nahi likha).
	// Audit row DB trigger likhta hai, Go nahi.
	SetPrefix(ctx context.Context, ipoID string, prefix *string, by string) (s *Settings, changed bool, err error)
	Audit(ctx context.Context, limit int) ([]AuditEntry, error)
}

// PGStore: pgx pool (ipo_app).
type PGStore struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

func (s *PGStore) ctx(ctx context.Context) (context.Context, context.CancelFunc) {
	t := s.Timeout
	if t <= 0 {
		t = 5 * time.Second
	}
	return context.WithTimeout(ctx, t)
}

func (s *PGStore) ListIPOs(ctx context.Context, limit int) ([]IPO, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select p.id::text, coalesce(p.company_name, ''), p.symbol, coalesce(p.status, ''),
		to_char(p.open_date, 'YYYY-MM-DD'), to_char(p.close_date, 'YYYY-MM-DD'), st.application_number_prefix,
		coalesce(a.real, 0), coalesce(a.submitted, 0), coalesce(a.queued, 0)
		from public.ipo_public p
		left join public.ipo_settings st on st.ipo_id = p.id
		left join (select ipo_id, count(*) filter (where not dry_run) as real,
		                  count(*) filter (where not dry_run and status = 'submitted') as submitted,
		                  count(*) filter (where not dry_run and status = 'queued') as queued
		             from public.applications group by ipo_id) a on a.ipo_id = p.id
		order by p.open_date desc nulls last, p.id
		limit $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (IPO, error) {
		var i IPO
		err := r.Scan(&i.ID, &i.CompanyName, &i.Symbol, &i.Status, &i.OpenDate, &i.CloseDate, &i.Override,
			&i.Real, &i.Submitted, &i.Queued)
		return i, err
	})
}

func (s *PGStore) SetPrefix(ctx context.Context, ipoID string, prefix *string, by string) (*Settings, bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // commit ke baad no-op

	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from public.ipo_public where id = $1)`, ipoID).Scan(&exists); err != nil {
		return nil, false, err
	}
	if !exists {
		return nil, false, ErrNotFound
	}
	cur := Settings{IPOID: ipoID}
	err = tx.QueryRow(ctx, `select application_number_prefix, updated_at, updated_by from public.ipo_settings
		where ipo_id = $1 for update`, ipoID).Scan(&cur.Prefix, &cur.UpdatedAt, &cur.UpdatedBy)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	if samePrefix(cur.Prefix, prefix) {
		return &cur, false, nil
	}
	out := Settings{IPOID: ipoID}
	err = tx.QueryRow(ctx, `insert into public.ipo_settings (ipo_id, application_number_prefix, updated_by)
		values ($1, $2, $3)
		on conflict (ipo_id) do update set application_number_prefix = excluded.application_number_prefix,
			updated_by = excluded.updated_by
		returning application_number_prefix, updated_at, updated_by`, ipoID, prefix, by).
		Scan(&out.Prefix, &out.UpdatedAt, &out.UpdatedBy)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &out, true, nil
}

func (s *PGStore) Audit(ctx context.Context, limit int) ([]AuditEntry, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select id, at, admin_email, action, ipo_id::text, old_value, new_value
		from public.admin_audit_log order by at desc, id desc limit $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AuditEntry, error) {
		var e AuditEntry
		err := r.Scan(&e.ID, &e.At, &e.AdminEmail, &e.Action, &e.IPOID, &e.OldValue, &e.NewValue)
		return e, err
	})
}

func samePrefix(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
