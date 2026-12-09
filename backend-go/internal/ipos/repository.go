package ipos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
)

// ErrNotFound: IPO ipo_public me nahi hai (ya needs_review ki wajah se chhupa hai).
var ErrNotFound = errors.New("ipo not found")

// ListParams filters and positions one page. Statuses is never empty.
type ListParams struct {
	Statuses []string
	Board    string // "" = dono
	// Query: ?q= (normalised); "" = koi search nahi. company_name ya symbol, case-insensitive.
	Query string
	After *Cursor // nil = pehla page
	// Fetch is how many rows to return at most (the handler asks for limit+1).
	Fetch int
}

// Repository reads the public views. Errors: ErrNotFound, *apierr.Error (503 and the like),
// or a plain error that becomes a generic 500.
type Repository interface {
	List(ctx context.Context, p ListParams) ([]IPOSummary, error)
	Get(ctx context.Context, id string) (*IPODetail, error)
	// Subscription returns ErrNotFound when the IPO itself is not in ipo_public, and an empty
	// slice when the IPO exists but has no subscription data yet.
	Subscription(ctx context.Context, id string) ([]SubscriptionRow, error)
	// Calendar: ipo_public ke IPOs jinki koi tareekh (open, close, expected_*) [from, to] me ho.
	Calendar(ctx context.Context, from, to Date) ([]CalendarIPO, error)
}

// Querier is the part of pgxpool.Pool / pgx.Tx the repository uses.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGRepository reads ipo_public and ipo_subscription_latest. Nothing else.
type PGRepository struct {
	q       Querier
	timeout time.Duration
	log     *slog.Logger
}

// NewPGRepository works on any Querier (the pool in the app, a transaction in tests).
func NewPGRepository(q Querier, timeout time.Duration, log *slog.Logger) *PGRepository {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &PGRepository{q: q, timeout: timeout, log: log}
}

// FromDB is the repository for the app's pool, or nil when the database is not configured.
func FromDB(d *db.DB, log *slog.Logger) Repository {
	pool, err := d.Pool()
	if err != nil {
		return nil
	}
	return NewPGRepository(pool, d.QueryTimeout(), log)
}

// rankSQL / keySQL: StatusRank aur SortKey (cursor.go) ka SQL roop. Dono saath badlo.
const (
	rankSQL = `case status when 'open' then 0 when 'upcoming' then 1 when 'closed' then 2
		when 'listed' then 3 else 4 end`
	keySQL = `case when status in ('open', 'upcoming') then (open_date - date '1970-01-01')
		else (date '1970-01-01' - open_date) end`
)

const listSQL = `
select id::text, company_name, symbol, board, status, price_min::text, price_max::text, lot_size,
       open_date, close_date, issue_size_shares, min_bid_quantity, registrar_name,
       expected_allotment_date, expected_listing_date, logo_url
from (select *, ` + rankSQL + ` as srank, ` + keySQL + ` as skey from public.ipo_public) p
where status = any($1::text[])
  and ($2::text is null or board = $2::text)
  and ($3::int is null or (srank, skey, id) > ($3::int, $4::int, $5::uuid))
  and ($7::text is null or company_name ilike $7::text escape '\' or symbol ilike $7::text escape '\')
order by srank, skey, id
limit $6::int`

const detailSQL = `
select id::text, company_name, symbol, isin, board, issue_type, status,
       price_min::text, price_max::text, issue_price::text, face_value::text, lot_size,
       issue_size_shares, fresh_issue_shares, ofs_shares, fresh_issue_amount::text, ofs_amount::text,
       pricing_method, open_date, close_date, allotment_date, listing_date,
       registrar, lead_managers, rhp_url, updated_at, min_bid_quantity, registrar_name,
       expected_allotment_date, expected_listing_date, logo_url
from public.ipo_public
where id = $1::uuid`

const calendarSQL = `
select id::text, symbol, company_name, board, open_date, close_date, expected_allotment_date, expected_listing_date,
       logo_url
from public.ipo_public
where open_date between $1::date and $2::date
   or close_date between $1::date and $2::date
   or expected_allotment_date between $1::date and $2::date
   or expected_listing_date between $1::date and $2::date`

const existsSQL = `select exists (select 1 from public.ipo_public where id = $1::uuid)`

const subscriptionSQL = `
select category, sub_category, quantity, bid_count, captured_at
from public.ipo_subscription_latest
where ipo_id = $1::uuid
order by category, sub_category`

func (r *PGRepository) List(ctx context.Context, p ListParams) ([]IPOSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var board *string
	if p.Board != "" {
		board = &p.Board
	}
	var rank, key *int
	var after *string
	if p.After != nil {
		rank, key, after = &p.After.Rank, &p.After.Key, &p.After.ID
	}
	var pattern *string
	if p.Query != "" {
		s := "%" + LikeEscape(p.Query) + "%"
		pattern = &s
	}
	rows, err := r.q.Query(ctx, listSQL, p.Statuses, board, rank, key, after, p.Fetch, pattern)
	if err != nil {
		return nil, r.fail(ctx, "list", err)
	}
	defer rows.Close()

	items := []IPOSummary{}
	for rows.Next() {
		var (
			it                 IPOSummary
			priceMin, priceMax *string
			openDate, closeDt  pgtype.Date
			expAllot, expList  pgtype.Date
		)
		if err := rows.Scan(&it.ID, &it.CompanyName, &it.Symbol, &it.Board, &it.Status,
			&priceMin, &priceMax, &it.LotSize, &openDate, &closeDt, &it.IssueSizeShares, &it.MinBidQuantity, &it.RegistrarName,
			&expAllot, &expList, &it.LogoURL); err != nil {
			return nil, r.fail(ctx, "list", err)
		}
		it.PriceMin, it.PriceMax = decimal(priceMin), decimal(priceMax)
		if d := date(openDate); d != nil {
			it.OpenDate = *d
		}
		it.CloseDate = date(closeDt)
		it.ExpectedAllotmentDate, it.ExpectedListingDate = date(expAllot), date(expList)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, r.fail(ctx, "list", err)
	}
	return items, nil
}

func (r *PGRepository) Get(ctx context.Context, id string) (*IPODetail, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var (
		d                                         IPODetail
		priceMin, priceMax, issuePrice, faceValue *string
		freshAmount, ofsAmount                    *string
		openDate, closeDt, allotDt, listDt        pgtype.Date
		expAllot, expList                         pgtype.Date
	)
	err := r.q.QueryRow(ctx, detailSQL, id).Scan(&d.ID, &d.CompanyName, &d.Symbol, &d.ISIN, &d.Board,
		&d.IssueType, &d.Status, &priceMin, &priceMax, &issuePrice, &faceValue, &d.LotSize,
		&d.IssueSizeShares, &d.FreshIssueShares, &d.OFSShares, &freshAmount, &ofsAmount,
		&d.PricingMethod, &openDate, &closeDt, &allotDt, &listDt,
		&d.Registrar, &d.LeadManagers, &d.RHPURL, &d.UpdatedAt, &d.MinBidQuantity, &d.RegistrarName,
		&expAllot, &expList, &d.LogoURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, r.fail(ctx, "get", err)
	}
	d.PriceMin, d.PriceMax = decimal(priceMin), decimal(priceMax)
	d.IssuePrice, d.FaceValue = decimal(issuePrice), decimal(faceValue)
	d.FreshIssueAmount, d.OFSAmount = decimal(freshAmount), decimal(ofsAmount)
	if od := date(openDate); od != nil {
		d.OpenDate = *od
	}
	d.CloseDate, d.AllotmentDate, d.ListingDate = date(closeDt), date(allotDt), date(listDt)
	d.ExpectedAllotmentDate, d.ExpectedListingDate = date(expAllot), date(expList)

	d.UpdatedAt = d.UpdatedAt.In(IST)
	return &d, nil
}

func (r *PGRepository) Subscription(ctx context.Context, id string) ([]SubscriptionRow, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var exists bool
	if err := r.q.QueryRow(ctx, existsSQL, id).Scan(&exists); err != nil {
		return nil, r.fail(ctx, "subscription", err)
	}
	if !exists {
		return nil, ErrNotFound
	}
	rows, err := r.q.Query(ctx, subscriptionSQL, id)
	if err != nil {
		return nil, r.fail(ctx, "subscription", err)
	}
	defer rows.Close()

	out := []SubscriptionRow{}
	for rows.Next() {
		var (
			s   SubscriptionRow
			sub string
		)
		if err := rows.Scan(&s.Category, &sub, &s.Quantity, &s.BidCount, &s.CapturedAt); err != nil {
			return nil, r.fail(ctx, "subscription", err)
		}
		if sub != "" {
			s.SubCategory = &sub
		}
		s.CapturedAt = s.CapturedAt.In(IST)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, r.fail(ctx, "subscription", err)
	}
	return out, nil
}

// fail logs a secret-free description and maps err: database unreachable -> 503
// database_unavailable; anything else (SQL bug, missing grant) -> plain error -> 500.
func (r *PGRepository) fail(ctx context.Context, op string, err error) error {
	if r.log != nil {
		r.log.WarnContext(ctx, "ipos query failed", "op", op, "error", db.DescribeError(err),
			"error_type", fmt.Sprintf("%T", err))
	}
	if db.IsUnavailable(err) {
		return apierr.DatabaseUnavailable()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return fmt.Errorf("ipos %s: SQLSTATE %s", op, pg.Code)
	}
	return fmt.Errorf("ipos %s: %T", op, err)
}

func decimal(s *string) *Decimal {
	if s == nil {
		return nil
	}
	return ParseDecimal(*s)
}

// date: NULL ya infinity -> nil.
func date(d pgtype.Date) *Date {
	if !d.Valid || d.InfinityModifier != pgtype.Finite {
		return nil
	}
	v := DateOf(d.Time)
	return &v
}

// LikeEscape: ILIKE ke wildcards (\ % _) ko literal banao (escape '\').
func LikeEscape(s string) string {
	return strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *PGRepository) Calendar(ctx context.Context, from, to Date) ([]CalendarIPO, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	rows, err := r.q.Query(ctx, calendarSQL, from.String(), to.String())
	if err != nil {
		return nil, r.fail(ctx, "calendar", err)
	}
	defer rows.Close()
	out := []CalendarIPO{}
	for rows.Next() {
		var (
			p                              CalendarIPO
			open, closeDt, allotDt, listDt pgtype.Date
		)
		if err := rows.Scan(&p.ID, &p.Symbol, &p.CompanyName, &p.Board, &open, &closeDt, &allotDt, &listDt, &p.LogoURL); err != nil {
			return nil, r.fail(ctx, "calendar", err)
		}
		if d := date(open); d != nil {
			p.OpenDate = *d
		}
		p.CloseDate, p.ExpectedAllotmentDate, p.ExpectedListingDate = date(closeDt), date(allotDt), date(listDt)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, r.fail(ctx, "calendar", err)
	}
	return out, nil
}
