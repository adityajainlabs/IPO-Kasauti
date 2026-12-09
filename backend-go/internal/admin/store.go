package admin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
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
	Series      *Series // nil = series nahi
	LogoURL     *string // ipo_settings.logo_url; nil = logo nahi
	Website     *string // ipo_settings.company_website
}

// Series: merchant banker ki application number range, jaise JBL121690001..JBL121691001
// (Prefix "JBL", Width 9). Next = agla number jo milega; End + 1 = khatam.
type Series struct {
	Prefix           string
	Width            int
	Start, End, Next int64
}

// Number: n ka poora application number (prefix + zero-padded).
func (s Series) Number(n int64) string { return fmt.Sprintf("%s%0*d", s.Prefix, s.Width, n) }

var seriesRe = regexp.MustCompile(`^([A-Z]{0,8})([0-9]{1,16})$`)

// ParseSeries: "JBL121690001", "JBL121691001" -> Series (Next = Start). Dono ka prefix aur lambai
// ek jaisi, end >= start, kul 16 tak (NSE applicationNumber String(16)).
func ParseSeries(start, end string) (Series, bool) {
	a, b := seriesRe.FindStringSubmatch(start), seriesRe.FindStringSubmatch(end)
	if a == nil || b == nil || a[1] != b[1] || len(a[2]) != len(b[2]) || len(start) > 16 {
		return Series{}, false
	}
	from, err1 := strconv.ParseInt(a[2], 10, 64)
	to, err2 := strconv.ParseInt(b[2], 10, 64)
	if err1 != nil || err2 != nil || to < from {
		return Series{}, false
	}
	return Series{Prefix: a[1], Width: len(a[2]), Start: from, End: to, Next: from}, true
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
	// SetSeries: nil = series hatao. Wahi range dobara = changed false (Next nahi chhedta). Nayi range me
	// jo number pehle ban chuke unke baad se shuru (number kabhi dobara nahi). Lauta hua = ab ki series.
	SetSeries(ctx context.Context, ipoID string, sr *Series, by string) (cur *Series, changed bool, err error)
	// SetLogo: Storage me rakhe logo ka public URL. Audit row DB trigger likhta hai.
	SetLogo(ctx context.Context, ipoID, logoURL, by string) (changed bool, err error)
	// SetWebsite: nil = hatao.
	SetWebsite(ctx context.Context, ipoID string, site *string, by string) (changed bool, err error)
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
		coalesce(a.real, 0), coalesce(a.submitted, 0), coalesce(a.queued, 0),
		st.series_prefix, st.series_width, st.series_start, st.series_end, st.series_next,
		st.logo_url, st.company_website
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
		var sp *string
		var sw *int16
		var ss, se, sn *int64
		err := r.Scan(&i.ID, &i.CompanyName, &i.Symbol, &i.Status, &i.OpenDate, &i.CloseDate, &i.Override,
			&i.Real, &i.Submitted, &i.Queued, &sp, &sw, &ss, &se, &sn, &i.LogoURL, &i.Website)
		if sp != nil && sw != nil && ss != nil && se != nil && sn != nil {
			i.Series = &Series{Prefix: *sp, Width: int(*sw), Start: *ss, End: *se, Next: *sn}
		}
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

func (s *PGStore) SetSeries(ctx context.Context, ipoID string, sr *Series, by string) (*Series, bool, error) {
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
	var cur *Series
	var sp *string
	var sw *int16
	var ss, se, sn *int64
	err = tx.QueryRow(ctx, `select series_prefix, series_width, series_start, series_end, series_next
		from public.ipo_settings where ipo_id = $1 for update`, ipoID).Scan(&sp, &sw, &ss, &se, &sn)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	if sp != nil && sw != nil && ss != nil && se != nil && sn != nil {
		cur = &Series{Prefix: *sp, Width: int(*sw), Start: *ss, End: *se, Next: *sn}
	}
	if sr == nil && cur == nil ||
		sr != nil && cur != nil && sr.Prefix == cur.Prefix && sr.Width == cur.Width && sr.Start == cur.Start && sr.End == cur.End {
		return cur, false, nil
	}
	if sr == nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		_, err = tx.Exec(ctx, `update public.ipo_settings set series_prefix = null, series_width = null,
			series_start = null, series_end = null, series_next = null, updated_by = $2 where ipo_id = $1`, ipoID, by)
		if err != nil {
			return nil, false, err
		}
		return nil, true, tx.Commit(ctx)
	}
	out := *sr
	// Is range ka jo sabse bada number pehle ban chuka (kisi bhi IPO me; number globally unique) uske baad se.
	err = tx.QueryRow(ctx, `select greatest($3::bigint, coalesce(max(substr(application_number, $5::int + 1)::bigint) + 1, $3::bigint))
		from public.applications
		where application_number ~ ('^' || $1 || '[0-9]{' || ($2::int)::text || '}$')
		  and substr(application_number, $5::int + 1)::bigint between $3 and $4`,
		out.Prefix, out.Width, out.Start, out.End, len(out.Prefix)).Scan(&out.Next)
	if err != nil {
		return nil, false, err
	}
	_, err = tx.Exec(ctx, `insert into public.ipo_settings (ipo_id, series_prefix, series_width, series_start,
			series_end, series_next, updated_by) values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (ipo_id) do update set series_prefix = excluded.series_prefix, series_width = excluded.series_width,
			series_start = excluded.series_start, series_end = excluded.series_end, series_next = excluded.series_next,
			updated_by = excluded.updated_by`,
		ipoID, out.Prefix, out.Width, out.Start, out.End, out.Next, by)
	if err != nil {
		return nil, false, err
	}
	return &out, true, tx.Commit(ctx)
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

func (s *PGStore) SetLogo(ctx context.Context, ipoID, logoURL, by string) (bool, error) {
	return s.setText(ctx, "logo_url", ipoID, &logoURL, by)
}

func (s *PGStore) SetWebsite(ctx context.Context, ipoID string, site *string, by string) (bool, error) {
	return s.setText(ctx, "company_website", ipoID, site, by)
}

// setText: ipo_settings ka ek text column (naam sirf upar ke do, kabhi input se nahi). Wahi value = false.
func (s *PGStore) setText(ctx context.Context, column, ipoID string, val *string, by string) (bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // commit ke baad no-op

	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from public.ipo_public where id = $1)`, ipoID).Scan(&exists); err != nil {
		return false, err
	}
	if !exists {
		return false, ErrNotFound
	}
	var cur *string
	err = tx.QueryRow(ctx, `select `+column+` from public.ipo_settings where ipo_id = $1 for update`, ipoID).Scan(&cur)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if samePrefix(cur, val) {
		return false, nil
	}
	_, err = tx.Exec(ctx, `insert into public.ipo_settings (ipo_id, `+column+`, updated_by) values ($1, $2, $3)
		on conflict (ipo_id) do update set `+column+` = excluded.`+column+`, updated_by = excluded.updated_by`,
		ipoID, val, by)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
