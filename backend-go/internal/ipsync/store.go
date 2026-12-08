package ipsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
)

// LockKey: pg_try_advisory_xact_lock ka fixed number ("IPOSYNC"). Ek waqt me ek hi sync.
const LockKey int64 = 0x0049504F53594E43

// ErrBadURL: pgx URL parse nahi kar paaya (asli error me URL hota hai, isliye ye).
var ErrBadURL = errors.New("SYNC_DATABASE_URL parse nahi hua (host/port/format jaancho)")

// ErrLocked: doosra sync transaction lock pakde hue hai.
var ErrLocked = errors.New("doosra sync chal raha hai (advisory lock nahi mila)")

// dbError: DB ki galti, bina connection string ke. Postgres ki apni error ka code aur message
// (usme credentials nahi hote); baaki sirf kism.
func dbError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("db %s: %w", op, err)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		msg := pg.Message
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("db %s: SQLSTATE %s: %s", op, pg.Code, msg)
	}
	return fmt.Errorf("db %s: %s", op, db.DescribeError(err))
}

func lock(ctx context.Context, tx pgx.Tx) error {
	for _, stmt := range []string{
		"set local statement_timeout = '60s'",
		"set local lock_timeout = '5s'",
		"set local idle_in_transaction_session_timeout = '10min'",
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return dbError("settings", err)
		}
	}
	var ok bool
	if err := tx.QueryRow(ctx, "select pg_try_advisory_xact_lock($1::bigint)", LockKey).Scan(&ok); err != nil {
		return dbError("lock", err)
	}
	if !ok {
		return ErrLocked
	}
	return nil
}

// existingIDs: ipo_sources me pehle se maujood NSE records ke ipo_id.
func existingIDs(ctx context.Context, tx pgx.Tx) (map[SourceKey]string, error) {
	rows, err := tx.Query(ctx,
		"select source_symbol, to_char(open_date, 'YYYY-MM-DD'), ipo_id::text from public.ipo_sources where source = 'nse'")
	if err != nil {
		return nil, dbError("ipo_sources padhna", err)
	}
	defer rows.Close()
	out := map[SourceKey]string{}
	for rows.Next() {
		var k SourceKey
		var id string
		if err := rows.Scan(&k.Symbol, &k.OpenDate, &id); err != nil {
			return nil, dbError("ipo_sources padhna", err)
		}
		out[k] = id
	}
	return out, dbError("ipo_sources padhna", rows.Err())
}

// upsertIPOSQL: $1 id, $2.. dataColumns, phir name_key, status (sirf naye row), field_sources
// (sirf naye row); in teeno ke number dataColumns ki ginti se bante hain. Purane row me: nil = purani value (coalesce); field_sources
// me sirf badle fields "nse"; updated_at sirf jab kuch badla. listing_date, issue_price,
// allotment_date, lead_managers, rhp_url, needs_review, review_history yahan kabhi nahi.
var upsertIPOSQL = func() string {
	cast := map[string]string{
		"price_min": "numeric", "price_max": "numeric", "face_value": "numeric", "lot_size": "integer",
		"issue_size_shares": "bigint", "open_date": "date", "close_date": "date", "min_bid_quantity": "integer",
	}
	n := len(dataColumns)
	nameKey, status, fieldSources := fmt.Sprintf("$%d", n+2), fmt.Sprintf("$%d", n+3), fmt.Sprintf("$%d", n+4)
	var cols, vals, sets, oldRow, newRow, changed []string
	for i, c := range dataColumns {
		v := fmt.Sprintf("$%d", i+2)
		if t := cast[c]; t != "" {
			v += "::" + t
		}
		cols, vals = append(cols, c), append(vals, v)
		merged := fmt.Sprintf("coalesce(excluded.%s, ipos.%s)", c, c)
		sets = append(sets, c+" = "+merged)
		oldRow, newRow = append(oldRow, "ipos."+c), append(newRow, merged)
		changed = append(changed, fmt.Sprintf("'%s', case when ipos.%s is distinct from %s then 'nse' end", c, c, merged))
	}
	return `insert into public.ipos (id, ` + strings.Join(cols, ", ") + `, name_key, status, field_sources,
    issue_type, primary_source, created_at, updated_at)
values ($1::uuid, ` + strings.Join(vals, ", ") + `, ` + nameKey + `, ` + status + `, ` + fieldSources + `::jsonb, 'unknown', 'nse', now(), now())
on conflict (id) do update set
    ` + strings.Join(sets, ",\n    ") + `,
    name_key = excluded.name_key,
    field_sources = ipos.field_sources || jsonb_strip_nulls(jsonb_build_object(` + strings.Join(changed, ", ") + `)),
    updated_at = now()
where (` + strings.Join(oldRow, ", ") + `, ipos.name_key)
      is distinct from (` + strings.Join(newRow, ", ") + `, excluded.name_key)
returning (xmax = 0), to_jsonb(ipos)`
}()

// upsertSourceSQL: naye row me match_method 'created'; purane me ipo_id, match_method,
// review_note, detail_payload nahi chhoote. parsed/payload me purane keys bache rehte hain.
const upsertSourceSQL = `insert into public.ipo_sources
    (ipo_id, source, source_symbol, open_date, source_name, source_isin, parsed, payload, last_seen_at, match_method)
values ($1::uuid, 'nse', $2, $3::date, $4, $5, $6::jsonb, $7::jsonb, $8::timestamptz, 'created')
on conflict (source, source_symbol, open_date) do update set
    source_name  = excluded.source_name,
    source_isin  = coalesce(excluded.source_isin, ipo_sources.source_isin),
    parsed       = ipo_sources.parsed || excluded.parsed,
    payload      = coalesce(ipo_sources.payload, '{}'::jsonb) || excluded.payload,
    last_seen_at = excluded.last_seen_at`

// statusExpr: StatusNow() ka SQL joda ($1 = aaj, IST). listed hamesha listed; listing =
// asli ya anumaanit (est_listing_date) listing date.
const statusExpr = `case
        when status = 'listed' then 'listed'
        when coalesce(listing_date, est_listing_date) <= $1::date then 'listed'

        when $1::date < open_date then 'upcoming'
        when close_date is null or $1::date <= close_date then 'open'
        when $1::date - close_date > 30 then 'archived'
        else 'closed' end`

const refreshStatusSQL = `update public.ipos set
    status = ` + statusExpr + `,
    field_sources = field_sources || '{"status": "derived"}'::jsonb,
    updated_at = now()
where status is distinct from (` + statusExpr + `)
returning symbol, status`

const insertSnapshotSQL = `insert into public.ipo_subscription_snapshots
    (ipo_id, captured_at, category, sub_category, quantity, bid_count)
values ($1::uuid, $2::timestamptz, $3, $4, $5::bigint, $6::bigint)
on conflict (ipo_id, captured_at, category, sub_category) do nothing`

// upsertIPO: kind = "naya" | "badla" | "" (bina badlaav); changed = badle data columns.
func upsertIPO(ctx context.Context, tx pgx.Tx, id string, r Row) (kind string, changed []string, err error) {
	var before []byte
	err = tx.QueryRow(ctx, "select to_jsonb(i) from public.ipos i where id = $1::uuid", id).Scan(&before)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, dbError("ipos padhna", err)
	}
	fs, _ := json.Marshal(r.InsertFieldSources())
	args := append([]any{id}, r.values()...)
	args = append(args, NameKey(r.Fields.CompanyName), r.Status, string(fs))

	var inserted bool
	var after []byte
	err = tx.QueryRow(ctx, upsertIPOSQL, args...).Scan(&inserted, &after)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil // WHERE ne roka: kuch nahi badla
	}
	if err != nil {
		return "", nil, dbError("ipos upsert "+r.Fields.Symbol, err)
	}
	if inserted {
		return "naya", nil, nil
	}
	return "badla", changedColumns(before, after), nil
}

// changedColumns: pehle aur baad ki row me kaunse data columns badle.
func changedColumns(before, after []byte) []string {
	var b, a map[string]any
	_ = json.Unmarshal(before, &b)
	_ = json.Unmarshal(after, &a)
	var out []string
	for _, c := range append(append([]string{}, dataColumns...), "name_key") {
		bj, _ := json.Marshal(b[c])
		aj, _ := json.Marshal(a[c])
		if string(bj) != string(aj) {
			out = append(out, c)
		}
	}
	return out
}

func upsertSource(ctx context.Context, tx pgx.Tx, id string, r Row, seenAt time.Time) error {
	parsed, err := json.Marshal(r.Parsed())
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]json.RawMessage{"eipo": rawOrNull(r.Raw)})
	if err != nil {
		return err
	}
	k := r.Key()
	_, err = tx.Exec(ctx, upsertSourceSQL, id, k.Symbol, k.OpenDate, r.Fields.CompanyName, r.Fields.ISIN,
		string(parsed), string(payload), seenAt)
	return dbError("ipo_sources upsert "+k.Symbol, err)
}

func rawOrNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || !json.Valid(raw) {
		return json.RawMessage("null")
	}
	return raw
}

// refreshStatus: DB ke saare ipos ka status aaj se; sirf badle hue. "SYMBOL:status" lautata hai.
func refreshStatus(ctx context.Context, tx pgx.Tx, today time.Time) ([]string, error) {
	rows, err := tx.Query(ctx, refreshStatusSQL, DateString(today))
	if err != nil {
		return nil, dbError("status refresh", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sym, st string
		if err := rows.Scan(&sym, &st); err != nil {
			return nil, dbError("status refresh", err)
		}
		out = append(out, sym+":"+st)
	}
	return out, dbError("status refresh", rows.Err())
}

// insertSnapshot: false = wahi (ipo, captured_at, category, sub_category) pehle se (duplicate).
func insertSnapshot(ctx context.Context, tx pgx.Tx, id string, at time.Time, s Snapshot) (bool, error) {
	tag, err := tx.Exec(ctx, insertSnapshotSQL, id, at, s.Category, s.SubCategory, s.Quantity, s.BidCount)
	if err != nil {
		return false, dbError("snapshot", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ApplicationName: Postgres me sync ka naam.
const ApplicationName = "ipo-kasauti-sync"

// ConnConfig: sync ka connection. Prepared statements nahi (transaction pooler par bhi chale).
// pgx ki parse error me connection string hoti hai: kabhi aage nahi bhejte.
func ConnConfig(databaseURL string, connectTimeout time.Duration) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, ErrBadURL
	}
	cfg.ConnectTimeout = connectTimeout
	cfg.RuntimeParams["application_name"] = ApplicationName
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.StatementCacheCapacity = 0
	cfg.DescriptionCacheCapacity = 0
	return cfg, nil
}

// unmappedRegistrarsSQL: ipos ke registrar codes jinki registrars me row nahi (registrar_name =
// code hi dikhega). Sirf ipo_public me dikhne wale rows.
const unmappedRegistrarsSQL = `select distinct upper(btrim(i.registrar)) as code
from public.ipos i
where not i.needs_review and nullif(btrim(i.registrar), '') is not null
  and not exists (select 1 from public.registrars r where r.code = upper(btrim(i.registrar)))
order by code`

// unmappedRegistrars: registrars table na ho (migration 20261210000000 nahi lagi) to nil, false.
func unmappedRegistrars(ctx context.Context, tx pgx.Tx) ([]string, bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `select to_regclass('public.registrars') is not null`).Scan(&exists); err != nil {
		return nil, false, dbError("registrars", err)
	}
	if !exists {
		return nil, false, nil
	}
	rows, err := tx.Query(ctx, unmappedRegistrarsSQL)
	if err != nil {
		return nil, false, dbError("registrars", err)
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return codes, true, dbError("registrars", err)
}
