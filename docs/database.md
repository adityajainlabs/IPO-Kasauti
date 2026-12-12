# IPO Kasauti database notes

Covers the schema in `supabase/migrations/` and how `backend-go` (the API and `cmd/sync`) uses it.
The old Python scraper (`scrapers/`) and FastAPI backend (`backend/`) have been removed.

| Migration | What it does |
|---|---|
| `20261202000000_create_ipos.sql` | Tables `ipos`, `ipo_sources`, view `ipo_public`, review trigger, RLS, grants |
| `20261204000000_create_ipo_api_role.sql` | Restricted login role `ipo_api` for the backend |
| `20261204000100_harden_ipo_public.sql` | `ipo_public` hides flagged rows, gets `security_barrier`, loses `anon`/`authenticated` |
| `20261208000000_create_ipo_subscriptions.sql` | Table `ipo_subscription_snapshots`, view `ipo_subscription_latest` (section 10) |
| `20261208000100_add_min_bid_quantity.sql` | Column `ipos.min_bid_quantity`, appended to `ipo_public` as column 27 (section 10) |
| `20261209000000_create_applications.sql` | Tables `applications`, `application_bids`, `application_events`, `eipo_job_state`, sequence; RLS on, no policy (section 11) |
| `20261209000100_create_ipo_app_role.sql` | Writer login role `ipo_app` (apply features), policies for `ipo_app` only (section 11) |
| `20261209000200_applications_dry_run.sql` | `applications.dry_run`; "one active application" indexes ignore dry-run rows (section 11) |

Rollbacks and read-only checks live in `supabase/scripts/` (`rollback_*.sql`,
`verify_access.sql`). The old `replace_ipos.sql` script was obsolete and has been deleted.

## 1. What the app can see

The Flutter app never talks to Postgres or PostgREST for data. It calls the Go API
(`backend-go`), which reads `ipo_public` as `ipo_api`.

| Object | Who reads it | Who writes it |
|---|---|---|
| `public.ipo_public` (view) | `ipo_api`, `service_role` | nobody |
| `public.ipos` (table) | `service_role` only | `service_role` only |
| `public.ipo_sources` (table) | `service_role` only | `service_role` only |

Before `20261204000100`, `anon` and `authenticated` could also read `ipo_public` (through
PostgREST, with the public anon key). That migration revokes it.

The backend must query `ipo_public`, never `ipos`. The view lists its columns explicitly, so a
column added to `ipos` later stays private until someone adds it to the view (a test fails
until every `ipos` column is classified as public or private). The column list is a public
API contract: 26 columns up to `20261208000000`, 27 after `20261208000100` (`min_bid_quantity`
appended at the end). Each migration that redefines the view, and each rollback, checks names,
order and types. New columns only ever go at the end (`create or replace view` cannot drop,
rename or reorder them).

Private columns, absent from the view: `name_key`, `field_sources`, `needs_review`,
`review_history`, `primary_source`, `created_at`.

### Grants and RLS, and why

1. **RLS is enabled on both tables with no policies.** For `anon` and `authenticated` that
   means deny everything. `service_role` has `BYPASSRLS`, so the scraper is unaffected.
2. **`revoke all` on both tables and on the view from `public`, `anon`, `authenticated`.**
   Supabase's default privileges grant `ALL` on every new table and view in `public` to
   `anon` and `authenticated`. Without the revoke the grants below would be additive.
3. **`grant select on ipo_public to ipo_api`** (`20261204000000`) is the only data privilege
   the backend holds. `anon`/`authenticated` lost theirs in `20261204000100`.
4. **The view uses `security_invoker = false`** (owner rights). It reads `ipos` as its owner,
   which is also the table owner and therefore not subject to RLS. This is what lets the
   backend read the view while holding no privilege at all on `ipos`.
5. **The view filters `where not needs_review` with `security_barrier = true`.** Flagged
   rows are hidden from every reader. Because the filter is now a security boundary, the
   barrier guarantees that caller-supplied conditions (including functions that could print
   their arguments) are never evaluated before it.

Things to know about this design:

- The revoke on the view is security-critical, not housekeeping. A single-table view like
  this is auto-updatable, and with owner rights a write through it bypasses RLS on `ipos`.
  If `anon` kept the default `INSERT`/`UPDATE`/`DELETE` on the view, anyone with the anon key
  could modify `ipos`.
- Supabase's database linter reports `security_definer_view` for `ipo_public`. That is
  expected here; do not "fix" it by switching to `security_invoker = true`, which would
  require granting `anon` access to `ipos` itself.
- Do not run `alter table ipos force row level security`. The view owner would then be
  subject to RLS, and with no policies the view returns zero rows.
- The view must be owned by the same role that owns `ipos` (whoever runs the migration,
  normally `postgres`).
- `create or replace view` can only append columns. Add new public columns at the end of
  the select list. It also resets every view option it does not restate: always write
  `with (security_invoker = false, security_barrier = true)` and `where not needs_review`.
  A static test fails if the latest definition of `ipo_public` loses either.
- Rows with `needs_review = true` are hidden from the app (since `20261204000100`). An IPO
  that is open for subscription disappears until a person clears its flag, so the review
  backlog must be watched (see section 2).
- Supabase Realtime does not publish changes for views. If the app later needs live
  updates, that needs a separate decision.

The alternative considered was column-level grants on `ipos` (`grant select (col, ...)`)
plus a `using (true)` policy. It avoids the linter warning, but `select=*` from the app then
fails with a permission error, and one broad `grant select on ipos` later would silently
expose everything. The view fails closed instead.

## 2. Review flags

- `ipos.needs_review`: a human should look at this IPO.
- `ipos.review_history`: append-only list of why, one entry per change:
  `{"at", "event", "note", "source", "source_symbol", "open_date"}`.
  Events: `flagged` (first time), `reevaluated` (result changed on a later sync),
  `orphan_blocked_match` (see below), `cleared` (written by the database trigger).
- `ipo_sources.match_method = 'ambiguous'` and `ipo_sources.review_note`: the latest reason
  for that source record.

The Go sync (section 10) never writes `needs_review` or `review_history`. Flags are set and
cleared by a person in the SQL editor. Flags and `ambiguous` source records written by the old
Python sync (removed) can still be in the table and are resolved the same way.

To resolve a flag by hand: set `ipo_sources.match_method = 'manual'`, repoint `ipo_id` if the
records are the same issue, then set `ipos.needs_review = false`.

The trigger `ipos_guard_review` enforces two things in the database: clearing
`needs_review` appends a `cleared` entry with the database role that did it, and an update
is rejected unless the old `review_history` is an exact prefix of the new one (entries
cannot be removed, edited or reordered; only appended). The Go sync writes `ipos` in one
transaction, so a failed row write rolls the whole run back; the next run succeeds.

### Watching the backlog

Flagged IPOs are hidden from the app, so the backlog has to be watched. Nothing automates
this yet.

- Run M1 and M2 from `supabase/scripts/verify_access.sql` daily (saved snippets in the
  Supabase SQL editor, as `postgres`), and after any sync that reports new flags. M1's
  `flagged_live` counts flagged IPOs that are upcoming or open: treat anything above 0 as
  urgent, because users cannot see that IPO.
- Reviewing and clearing happens only in the SQL editor or psql with a privileged role.
  `ipo_api` cannot read `ipos` or `ipo_sources` (it gets `permission denied`), and
  `review_history`, `needs_review` and the other private columns do not exist in
  `ipo_public`. There is no admin API.
- Known gap: the trigger's `cleared` entry records `current_user`, which is `postgres` for
  everyone using the SQL editor, so it does not say which person cleared a flag. Fixing this
  needs per-person login roles (a later decision).

## 3. Read completeness and sync runs (old Python sync, removed)

The Python sync read whole tables over PostgREST and wrote with separate requests; its rules
(page counting, `orphans_after`, exit codes) no longer apply. The Go sync reads and writes in
one Postgres transaction under an advisory lock: section 10.

## 4. Keys and configuration

| Variable | What it holds | Used by |
|---|---|---|
| `DATABASE_URL` | Postgres URL for `ipo_api` through the transaction pooler, with TLS (section 6) | API |
| `DATABASE_APP_URL` | Postgres URL for `ipo_app` (applications, admin, queue) | API, `cmd/allotment` |
| `SYNC_DATABASE_URL` | Postgres URL of the writer role (session pooler) | `cmd/sync` |

- Local runs read these from `backend-go/.env` (never committed; see `backend-go/.env.example`).
  On the server each service has its own env file (`docs/deploy.md`).
- No Supabase secret or publishable key is needed: everything goes over Postgres roles, and
  `anon` has no access to `ipo_public` after `20261204000100`.

## 5. Concurrency

The Go sync takes `pg_try_advisory_xact_lock` first and writes everything in one transaction
(section 10). A second sync exits before touching NSE. The systemd timer also never starts a
second run while one is active (`docs/deploy.md`).

If a second writer (for example BSE) is ever added, it must take the same lock inside its own
transaction. Session-level `pg_advisory_lock` does not survive transaction pooling and must not
be used. Unique `(source, source_symbol, open_date)` and deterministic UUIDv5 ids remain the
last line of defence.

## 6. The backend role `ipo_api`

Created by `20261204000000_create_ipo_api_role.sql`. The migration creates the role or fails:
it never adopts an existing `ipo_api`, because memberships, default privileges, settings or a
password on a same-named role would survive any `ALTER`/`REVOKE` it could run.

| | |
|---|---|
| Attributes | `LOGIN`, `NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`, `CONNECTION LIMIT 20` |
| Data privileges | `SELECT` on `public.ipo_public`; `USAGE` on schema `public` |
| Session defaults | `default_transaction_read_only=on`, `statement_timeout=5s`, `lock_timeout=2s`, `idle_in_transaction_session_timeout=15s` |
| Memberships | none, in either direction (except the creator's automatic ADMIN-only grant) |
| Password | none in any file; set out of band |

- **Schema USAGE.** The migration grants it only if the role running the migration can (owner
  of `public` or `WITH GRANT OPTION`); otherwise `GRANT` would silently do nothing. In both
  cases the post-check requires *effective* USAGE, which may come from PUBLIC, and aborts
  otherwise.
- **Memberships, both directions.**
  - If `ipo_api` were a member of another role, it could `SET ROLE` to it. `NOINHERIT` does
    not prevent `SET ROLE`, and on PostgreSQL 16+ inheritance is decided per membership
    grant, not by the role attribute. Example: membership in `service_role` with SET would
    let the API read `review_history` and write `ipos`.
  - If another role were a member of `ipo_api`, it could `SET ROLE ipo_api` and act as the
    API in audit trails, and with INHERIT it would gain whatever `ipo_api` is granted later.
    With ADMIN it could also change `ipo_api`'s password or grant it onward. In particular
    `authenticator` (PostgREST) must never be a member, or a request could switch to
    `ipo_api`.
  - PostgreSQL 16+ automatically gives the creating role (`postgres`) an ADMIN-only grant on
    every role it creates (no INHERIT, no SET). The post-check allows exactly that grant and
    nothing else. ADMIN still lets `postgres` grant itself SET or INHERIT on `ipo_api` later;
    the migration cannot prevent that, so P1 in `verify_access.sql` (both directions) belongs
    in every access review. Superusers can `SET ROLE` to any role without membership; that is
    not something a migration can restrict either.
- **Read-only default** is defence in depth: the role can switch it off for its own
  session. The privileges are the real boundary.
- **Password.** Generate it locally (for example
  `openssl rand -base64 32`), and set it with psql over
  a direct connection as `postgres`: `\password ipo_api`. psql sends a SCRAM hash, so the
  plaintext never reaches the server, its statement log or the SQL editor's history. Do not
  use `ALTER ROLE ... PASSWORD '...'`. Store it only in the backend's secret store.
- **Connection** (backend `DATABASE_URL`), through the transaction pooler with full TLS
  verification:
  `postgresql://ipo_api.<project_ref>:<password>@aws-0-<region>.pooler.supabase.com:6543/postgres?sslmode=verify-full&sslrootcert=<path to Supabase CA>`.
  The backend disables prepared statements (`prepare_threshold=None`) for the pooler and
  refuses privileged roles and non-TLS URLs in staging/production. Through Supavisor the
  server-side `application_name` is `Supavisor`, not the client's value, and the role's
  session defaults (read-only, timeouts) still apply (both seen on the local stack).
- Rollback: `supabase/scripts/rollback_20261204000000_create_ipo_api_role.sql`, after rolling
  back `20261204000100`, and only if query R0 shows no unexpected dependencies. It uses a
  plain `DROP ROLE`, never `DROP OWNED`, and terminates open `ipo_api` sessions, including
  pooled ones.
- The rollback scripts do not touch the migration history. After rolling back, the history
  still lists the migration as applied and the CLI will never apply it again. Record it with
  `supabase migration repair --status reverted <version>` (against production only with
  explicit approval) before re-applying.

## 7. Function policy

PostgreSQL grants `EXECUTE` on every new function to PUBLIC, so every role (including
`ipo_api` and `anon`) can call it. Supabase's default privileges for `postgres` in schema
`public` additionally grant `EXECUTE` to `anon`, `authenticated` and `service_role`. A
`SECURITY DEFINER` function runs with its owner's rights, so an unintended `EXECUTE` is a
privilege escalation.

The built-in PUBLIC default is **not** changed globally (that would also affect functions
created in Supabase-managed schemas). A per-schema `ALTER DEFAULT PRIVILEGES ... IN SCHEMA
public REVOKE EXECUTE ... FROM PUBLIC` does not help either: per-schema default privileges
can only add to the global ones, never remove them. (Checked on the local Supabase stack: after
such a per-schema revoke, a new function in `public` was still executable by PUBLIC and
`anon`.) Instead, every migration that creates a function must:

1. Immediately after `create function`, run
   `revoke all on function public.<name>(<args>) from public, anon, authenticated;`
   and then grant `EXECUTE` only to the roles that need it (for example `service_role`).
2. For `SECURITY DEFINER`: set `set search_path = ''` (schema-qualify everything inside),
   keep the body minimal, and never grant it to `ipo_api`, `anon` or `authenticated` unless
   that is the explicit purpose.
3. Prefer putting internal `SECURITY DEFINER` functions in a separate schema that `ipo_api`,
   `anon` and `authenticated` have no `USAGE` on and that the Data API does not expose.
   Calling a function needs schema `USAGE` as well, so this holds even if a revoke is
   forgotten.

Enforcement:

- A static test (`backend-go/internal/db/supabase_static_test.go`) fails if any `public` function
  in a migration lacks that revoke from `public, anon, authenticated`, or is `SECURITY
  DEFINER` without `set search_path`.
- `20261204000000` refuses to finish if `ipo_api` can execute any `SECURITY DEFINER`
  function in `public` at that moment.
- Query F1 (all functions in `public` and who can execute them) and P3 (`SECURITY DEFINER`
  functions `ipo_api` can execute anywhere it has schema `USAGE`) belong in every access
  review.

## 8. Migration history and the re-run hazard

**Never re-run `20261202000000_create_ipos.sql` by hand after `20261204000100`.** Its
`create or replace view public.ipo_public` restates neither `security_barrier` nor the
filter, and its grants re-add `anon`/`authenticated`. Re-running it would, without any
error, make flagged IPOs visible again, reset `security_barrier`, and re-grant `SELECT` to
`anon`/`authenticated`. The file carries this warning at the top.

How it could happen:

- `supabase db push` when `20261202000000` is not recorded in
  `supabase_migrations.schema_migrations`. The canonical schema was first applied in
  production with the old `replace_ipos.sql` script (since deleted) in the SQL editor, so it may
  not be recorded. The CLI
  applies every local migration missing from that table.
- Pasting the file into the SQL editor or running it with psql.

**Detection:** the DRIFT block in `verify_access.sql` raises an error if the hardening was
undone. Run it after any manual SQL session and with the daily M1/M2 check.
**Recovery:** before `20261208000100`: re-apply `20261204000100` (it is re-runnable), then V8/V9.
After `20261208000100`, both `20261202000000` and `20261204000100` fail at their
`create or replace view` (`cannot drop columns from view`): the view keeps its 27 columns,
filter and `security_barrier`. But `20261202000000` is not one transaction, so in the SQL editor
or psql the statements after the error still run and re-grant `SELECT` on `ipo_public` to
`anon`/`authenticated`. Recovery then: `revoke all on public.ipo_public from public, anon,
authenticated;`, then DRIFT and V9. Never re-run `20261204000100` after `20261208000100`.

### If `20261202000000` is missing from the history

Check with H1–H3 in `verify_access.sql`, or the read-only `supabase migration list`.

1. Freeze CLI writes to production: no `supabase db push` and no migration command that
   targets the hosted project (`--remote` in CLI 3.x, `--linked` in 2.x). Never run a remote
   `supabase db reset`; it wipes the database.
   **Never accept the CLI's suggestion to add `--include-all`.** When later migrations are
   recorded but `20261202000000` is not, `db push` refuses with `DbPushMissingRemoteError` and
   suggests `--include-all`; with it, the push would re-run `20261202000000` (seen in a local
   dry run). With an empty history, a plain `db push` would apply all three files, the first
   one included.
2. Prove production matches the migration: V12 equals its commented values; V9 shows exactly
   the 26 columns, `{security_invoker=false}`, the same owner for both objects, RLS on and
   FORCE RLS off; V8 matches the migration's end state. If anything differs, stop. Do not
   record a migration that is not really in place.
3. Record it with the supported command `supabase migration repair --status applied
   20261202000000` (plus `--remote` in CLI 3.x). It inserts a history row and does not
   execute the file; if the history table does not exist, it creates it (both checked on the
   local stack). Do not insert
   rows into `supabase_migrations.schema_migrations` by hand; its columns vary by CLI
   version. Running repair against production needs explicit approval.
4. Afterwards H2 must return one row, and `supabase db push --dry-run` must list only the
   migrations that are really pending (never `20261202000000`).
5. From then on, apply every production migration the same way (CLI with history), so the
   history stays complete.

## 9. Verifying access

All queries are in `supabase/scripts/verify_access.sql`. They are read-only (a static test
checks this). Run them in the Supabase SQL editor as `postgres`, section by section.

| When | Queries | Must show |
|---|---|---|
| Before `20261204000000` | V1–V12, H1–H3, D1 | V2 empty; no `public.*` rows in V4–V6; V9 = 26 columns (27 after `20261208000100`); V12 = commented values; H2 = 1 row |
| After `20261204000000` | P1–P3, D1 | P1 as in section 6, members of `ipo_api` = only the creator (ADMIN, no INHERIT/SET); P2 = only `ipo_public`; P3 empty; D1 unchanged |
| After `20261204000100` | V8, V9, DRIFT, D1 | `anon`/`authenticated` `view_select = f`; `{security_invoker=false,security_barrier=true}`; filter on; DRIFT silent; D1 unchanged |
| Before rolling back `20261204000000` | R0 | only `a` rows for `ipo_public` and schema `public` |
| Daily | M1, M2, DRIFT, F1 | `flagged_live = 0`; DRIFT silent; no unexpected executors |

D1 fingerprints `ipos` and `ipo_sources`. None of the migrations or rollbacks writes table
data; compare D1 before and after each one, outside the `ipo-sync.timer` slots (`docs/deploy.md` §4).

## 10. Go sync (`backend-go/cmd/sync`) and subscriptions

The Go sync reads NSE eIPO (`ipomaster`, and `catwise` for IPOs open today in IST) and writes
in one transaction as the role in `SYNC_DATABASE_URL` (session pooler, `postgres`).

- **One sync at a time:** `pg_try_advisory_xact_lock(0x0049504F53594E43)` first. If it is held,
  the run exits 1 before touching NSE.
- **ipo_id:** the existing `ipo_sources` row for (`nse`, symbol, open_date), else
  UUIDv5(`6f1d3b1e-...`, `nse|SYMBOL|YYYY-MM-DD`), the same as the old Python resolver, so existing ids stay the same.
- **`ipos`:** writes only company_name, symbol, isin, board, price_min, price_max, face_value,
  lot_size, issue_size_shares, registrar, open_date, close_date, min_bid_quantity (and name_key). A value eIPO does
  not send keeps the old one (`coalesce`). `issue_type` = `unknown` and `primary_source` = `nse`
  only on insert. `updated_at` moves only when a data column really changed. Changed fields are
  marked `"nse"` in `field_sources`. Never written: listing_date, issue_price, allotment_date,
  lead_managers, rhp_url, needs_review, review_history.
- **Status:** every run recomputes `status` for all rows from IST today, including IPOs no longer
  in ipomaster (`statusExpr` in SQL, `StatusNow` in Go; a test checks they agree). Since Phase 5:
  `listed` once set stays `listed`; otherwise `listed` when `coalesce(listing_date,
  est_listing_date) <= today`. No source sets `listing_date` yet, so **`listed` is an estimate**
  (close + 3 working days, §13). `archived` only when 31+ days after close there is still no
  listing date at all (real or estimated), e.g. while `nse_holidays` is empty.

- **`ipo_sources`:** `parsed` and `payload` are merged (old keys stay); `payload.eipo` is the raw
  ipomaster row. `match_method` is `created` on insert and never changed afterwards.
- **Snapshots:** one `captured_at` per run. `ipo_subscription_latest` returns the newest row per
  ipo + category + sub_category, only for IPOs visible in `ipo_public`
  (`security_barrier`, owner rights). `ipo_api` and `service_role` can read the view;
  `ipo_api` has no privilege on the table. `anon`/`authenticated` have nothing.
- `--dry-run` runs the same SQL (except snapshot inserts) and rolls back.

The migration records its own version in `supabase_migrations.schema_migrations` only if that
table exists (it inserts `version` and `name`). Rollback:
`supabase/scripts/rollback_20261208000000_create_ipo_subscriptions.sql` (deletes all snapshots).

### `min_bid_quantity` (`20261208000100`)

eIPO `minBidQuantity`: the smallest bid in shares. Mainboard IPOs usually have one lot, SME IPOs
two (for example lot 1200, minimum bid 2400). The sync stores it only when it is a whole number
from 1 to 2147483647; otherwise it is NULL and, as for every column, an existing value is kept.
The API computes `min_investment = price_max * coalesce(min_bid_quantity, lot_size)`.

Order matters: apply this migration **before** running the new API or the new sync. Both read or
write `min_bid_quantity` and fail without it (the API answers 500 on the IPO endpoints; the sync
aborts and rolls back).
The migration is not re-runnable (`add column` fails the second time) and records
`20261208000100` in `supabase_migrations.schema_migrations` if that table exists.
Rollback: `supabase/scripts/rollback_20261208000100_add_min_bid_quantity.sql`. It drops and
recreates `ipo_subscription_latest` and `ipo_public` (26 columns, same options and grants),
then drops the column (its data is lost; snapshots are kept). Checked on a local PostgreSQL 18:
apply, rollback, apply again, and a second apply fails cleanly.Since `20261209000100` the rollback refuses to run while role `ipo_app` exists (it would recreate
`ipo_public` without `ipo_app`'s SELECT): roll back the two `20261209*` migrations first.

## 11. IPO applications (`20261209000000`, `20261209000100`)

Phase 4 (apply through NSE eIPO). Two migrations, applied by hand in the SQL Editor, in this order.

### `20261209000000_create_applications.sql`

| Object | What it holds |
|---|---|
| `applications` | one user's UPI application for one IPO: status (`pending` / `submitted` / `failed` / `cancelled`), NSE answer (status, reason code/text, DP verification, UPI payment flag, amount blocked, `nse_timestamp` for cancel), allotment result, idempotency key + request hash |
| `application_bids` | 1-3 bids per application (`bid_no`), NSE `bid_reference_number`, per-bid status/reason |
| `application_events` | append-only audit: masked NSE requests/responses and callbacks |
| `eipo_job_state` | checkpoint of `cmd/allotment` (last window, last call: NSE allows one per 15 min) |
| `application_number_seq` | sequence behind the application number (prefix from app config, at most 16 characters) |

Investor data: PAN, depository, DP id, BO id, UPI id and name exist **only** inside
`investor_enc` (AES-256-GCM in the Go app; the key `APP_ENCRYPTION_KEY` never reaches the
database, so it is not in SQL text or Postgres logs). In clear there is only `pan_last4`
(e.g. `234F`, shown as `XXXXXX234F`), `pan_hmac` (keyed hash, for "one active application per PAN
per IPO") and `upi_masked`. There is deliberately no `pan`/`upi`/`dp_id` column.

Constraints that protect money: `application_number` unique; `(user_id, idempotency_key)` unique;
one `pending`/`submitted` application per `(user_id, ipo_id)` and per `(pan_hmac, ipo_id)`;
cut-off or a price on every bid; `ipo_id` must exist in `ipos`.

RLS is on for all four tables and this migration adds **no** policy. `PUBLIC`, `anon`,
`authenticated` and `ipo_api` have no table, column or sequence privilege (checked in the
migration). `service_role` has all.

### `20261209000100_create_ipo_app_role.sql`

Creates the login role **`ipo_app`** for the API's apply features (`DATABASE_APP_URL`). Like
`ipo_api` it is created or the migration fails (never adopted), has no password (set it out of
band: `\password ipo_app`), is `noinherit nobypassrls`, connection limit 20, `statement_timeout`
10s.

| Object | `ipo_app` may |
|---|---|
| `applications`, `application_bids`, `eipo_job_state` | SELECT, INSERT, UPDATE (no DELETE/TRUNCATE) |
| `application_events` | SELECT, INSERT only (append-only) |
| sequences of these tables | USAGE (`nextval`), no `setval` |
| `ipo_public` | SELECT |
| `ipos`, `ipo_sources`, snapshots, everything else | nothing |

Because `ipo_app` does not bypass RLS, the migration adds policies `USING (true)` **for `ipo_app`
only** (select/insert/update; select/insert on events). No other role gets a policy. The
foreign key to `ipos` still works without any privilege on `ipos` (PostgreSQL runs FK checks as
the table owner). `ipo_api` stays read-only and cannot see the new tables.

### `20261209000200_applications_dry_run.sql`

Adds `dry_run boolean not null default false` (`APPLY_DRY_RUN`: rows that were never sent to NSE)
and recreates both "one active application" indexes with `and not dry_run`, so a test row never
blocks a real application. No grant or policy change (`ipo_app` grants are table-level). Rollback
`rollback_20261209000200_applications_dry_run.sql` deletes the dry-run rows (with their bids and
events), drops the column and restores the old indexes; the `ipo_app` role rollback now refuses to
run while the column exists.

### Deploy order

1. `20261209000000_create_applications.sql`, then `20261209000100_create_ipo_app_role.sql`, then `20261209000200_applications_dry_run.sql`.
2. Set the `ipo_app` password; build `DATABASE_APP_URL` (pooler, `sslmode=require`).
3. Run `verify_access.sql`: V13 shows the matrix (`ipo_app`: select/insert/update true, delete
   false; everyone else false) and the policies (only `ipo_app`).
4. Only then deploy API code that uses the tables, with `APPLY_ENABLED=false` first.

### Rollback (reverse order)

0. `rollback_20261209000200_applications_dry_run.sql`.
1. `rollback_20261209000100_create_ipo_app_role.sql`: drops the policies, grants and role
   (terminates `ipo_app` sessions; turn the apply feature off first).
2. `rollback_20261209000000_create_applications.sql`: refuses while `ipo_app` exists, and refuses
   while `applications` has any row, because those are real NSE orders. To drop anyway, take a
   backup and run `set ipo_kasauti.drop_applications = 'yes';` in the same session first.

Any future migration that recreates `ipo_public` must grant SELECT back to `ipo_app` as well as
`ipo_api` and `service_role`; the drift check in `verify_access.sql` now accepts `ipo_app`.

Checked on a throwaway local PostgreSQL 18: both migrations apply after the earlier five; as
`ipo_app` inserts/updates work and delete, events update, `setval`, `create table`, reading
`ipos`/`ipo_sources`/snapshots are refused; `anon`, `authenticated`, `ipo_api` are refused; the
partial unique indexes, checks and FK refuse bad rows; rollback in the wrong order and rollback
with rows are refused; rollback then re-apply works; a second apply fails cleanly; the existing
integration tests pass with both migrations applied.

## 12. Registrars (`20261210000000`)

NSE ipomaster gives only a short registrar code (`KARVY`, `LINK`, `MAS` ...). Table
`public.registrars (code pk, full_name, website, created_at, updated_at)` maps it to a name;
`ipo_public` gets `registrar_name = coalesce(registrars.full_name, ipos.registrar)` as its
**last** column (28 columns), joined on `upper(btrim(ipos.registrar))`. An unmapped code shows as
itself.

| code | full_name | Source |
|---|---|---|
| `BIGSHARE` | Bigshare Services | seen in ipomaster (2026-12-08) |
| `KARVY` | KFin Technologies | seen |
| `LINK` | MUFG Intime India (Link Intime) | seen |
| `MAS` | MAS Services | seen |
| `INTEGRATED` | Integrated Registry Management | seen |
| `MSPL` | Maashitla Securities | code seen (IEMLRR); **which registrar it is, is a guess** |
| `SKYLINE`, `CAMEO`, `PURVA` | Skyline Financial Services, Cameo Corporate Services, Purva Sharegistry | **codes are guesses** (not seen yet) |

`website` stays NULL until confirmed URLs are added.

- Grants: RLS on, nothing for PUBLIC/anon/authenticated/`ipo_api`/`ipo_app`; `service_role`
  all. The view is owner-rights, so `ipo_api` reads `registrar_name` without any grant on the
  table. The view's grants (`ipo_api`, `ipo_app`, `service_role` SELECT) are unchanged.
- Sync: after every run it lists codes in `ipos` (visible rows) that have no row in
  `registrars`, logs a warning per code (`registrar mapping nahi`) and prints them in the report.
  If the table does not exist yet it warns once and carries on.
- New mapping: insert a row (as `service_role`/owner, or in a new migration); no deploy needed.
- Order: apply **before** the new API (the API reads `registrar_name` and answers 500 on the IPO
  endpoints without it). Not re-runnable. Rollback:
  `supabase/scripts/rollback_20261210000000_create_registrars.sql` (drops and recreates both views
  with the 27-column `ipo_public` and every grant, including `ipo_app` when the role exists, then
  drops the table). `verify_access.sql` V14 checks it.
- Checked on a local PostgreSQL 18: apply, `ipo_api` reads `registrar_name` but is refused on
  `registrars`, rollback, apply again.

## 13. NSE holidays and estimated dates (`20261210000100`)

- `public.nse_holidays (holiday_date pk, description, segments text[], fetched_at)`: filled by
  `cmd/sync` from NSE `holidaymaster` once per IST day (range today−30 … today+365; rows in that
  range missing from NSE's answer are deleted). An answer without a single valid holiday is
  treated as suspect: nothing changes, a warning is logged and the next sync asks again.
  RLS on, nothing for PUBLIC/anon/authenticated/

  `ipo_api`/`ipo_app`, `service_role` all.
- `ipos.est_allotment_date`, `ipos.est_listing_date` (nullable): **estimates** written by the
  sync (SEBI T+3): allotment = close + 1 working day, listing = close + 3 working days. A working
  day is Mon–Fri and not an NSE holiday whose `segments` include `IPO`. The close day itself never
  counts. Recomputed on every sync for IPOs that closed in the last 20 days or close later; only
  changed rows are written (`field_sources` marks them `derived`).
- If `nse_holidays` is empty (first sync failed to fetch, or migration just applied), the sync
  writes **no** estimates (warning `nse_holidays khaali`) rather than guessing without holidays.
  If a day's fetch fails, the old rows are used and the run continues.
- `ipo_public` gets two more columns at the end (30 columns):
  `expected_allotment_date = coalesce(allotment_date, est_allotment_date)` and
  `expected_listing_date = coalesce(listing_date, est_listing_date)` — the real date when we
  have one, otherwise the estimate.
- Order: after `20261210000000`, before the new API and sync (both read/write these columns).
  Not re-runnable. Rollback: `supabase/scripts/rollback_20261210000100_nse_holidays_expected_dates.sql`
  (rebuilds both views in the `20261210000000` shape with every grant, drops the two columns and the
  table). Run it before `rollback_20261210000000` (which refuses otherwise). `verify_access.sql`
  V15 checks it.
- Checked on a local PostgreSQL 18: apply, rollback, apply again; a second apply fails cleanly.

## 14. Access token hook for Google Sign-In (`20261211000000`)

Login is Google Sign-In only (`docs/apply.md` §1). The API requires a top-level `email_verified`
claim of `true`. Supabase access tokens do not carry one. `user_metadata.email_verified` exists,
but users can change it themselves with `updateUser`, so the API ignores it.

- `public.access_token_email_verified(event jsonb) returns jsonb`: a Supabase **Custom Access
  Token** hook. It sets `claims.email_verified = (auth.users.email_confirmed_at is not null)` for
  `event.user_id`. An unknown user gets `false`. Every other claim is kept.
- The function is `security invoker` with `search_path = ''`. It runs as `supabase_auth_admin`,
  the owner of `auth.users`. Only `supabase_auth_admin` may execute it; PUBLIC, anon,
  authenticated, ipo_api and ipo_app may not, and the migration checks this.
- After applying, enable it in Dashboard > Authentication > Hooks > Customize Access Token (JWT)
  Claims > Postgres > `public.access_token_email_verified`. Until it is on, every token gets 403
  `sign_in_not_allowed`. New claims appear only in tokens issued after that, on the next refresh
  (within an hour), or right away after a fresh login.
- No table changes. No table ever had a phone column (`applications` keys on `user_id` = token
  `sub`), so nothing replaces one.
- Not re-runnable (fails if the function exists).
- Rollback: `supabase/scripts/rollback_20261211000000_access_token_email_verified.sql`. **First**
  disable the hook in the dashboard, then run `set ipo_kasauti.hook_disabled = 'yes';` in the same
  session. Without that switch the script refuses: a missing hook function breaks every login.
- `verify_access.sql` V16 checks the grants.
- Checked on a local PostgreSQL 18 with a mock `auth.users` and the `supabase_auth_admin` role:
  - confirmed user → `true`; unconfirmed or unknown → `false`;
  - other roles get permission denied;
  - a second apply fails cleanly;
  - rollback refuses without the switch, then works; apply again works.

## 15. Admin settings and audit (`20261212000000`)

Per-IPO application number prefix for the admin API (`docs/admin.md`).

- `public.ipo_settings (ipo_id pk → ipos.id, application_number_prefix text null check ^[A-Z]{1,4}$,
  updated_at, updated_by)`. `NULL` prefix = use the env default `APPLICATION_NUMBER_PREFIX`.
  The apply flow reads it with `ipo_public left join ipo_settings`, so **apply this migration before
  deploying the Go server that uses it**.
- `public.admin_audit_log (id bigserial, at, admin_email, action, ipo_id, old_value, new_value)`.
  Only the `ipo_settings` triggers write it, so Table Editor/SQL changes are recorded as well as API ones:
  - `BEFORE INSERT OR UPDATE` sets `updated_at = now()`. For any role other than `ipo_app`, when
    `updated_by` is not given (insert) or not changed (update), it sets `updated_by = 'db:' || current_user`.
  - `AFTER INSERT OR UPDATE OR DELETE` writes one audit row (`ipo.prefix.insert|update|delete`) only
    when the prefix actually changed. `admin_email` = `updated_by` (delete: `db:<role>`).
  - Append-only: no role has UPDATE/DELETE/TRUNCATE grants, and `BEFORE UPDATE OR DELETE` /
    `BEFORE TRUNCATE` triggers raise for every role, the owner included (only dropping the trigger
    gets around it).
- RLS on both. anon/authenticated/ipo_api: nothing. ipo_app: settings select/insert/update, audit
  select/insert (policies for ipo_app only). service_role: settings all, audit select/insert.
- Trigger functions are `security invoker`, `search_path = ''`, EXECUTE revoked from PUBLIC.
- Changing a prefix never rewrites existing `applications.application_number`.
- Not re-runnable. `verify_access.sql` V17 checks it.
- Rollback: `supabase/scripts/rollback_20261212000000_admin_ipo_settings.sql`. It refuses while
  either table has rows unless `set ipo_kasauti.drop_admin_settings = 'yes';` is run first in the
  same session (export the audit log before).
- Not run against a database here: the file was only written and checked by the static test in
  `backend-go/internal/admin/migration_test.go`. `store_integration_test.go` covers it once
  `TEST_DATABASE_URL` points at a disposable database with the migrations applied.

## 16. Pre-apply queue (`20261213000000`)

Applications outside the bidding window wait in the database until the next bidding day (`docs/apply.md` §4).

- `applications.status` check now also allows `queued` (validated, not sent to NSE) and
  `submitting` (claimed by the sender). New check: `status <> 'queued' or queued_for is not null`.
- New columns: `queued_for date` (next bidding day, IST), `sent_at timestamptz` (sender claim; the
  reconcile window and the 10-minute "not on NSE = failed" rule count from it) and
  `fail_code text` (`^[a-z_]{3,40}$`, e.g. `price_band_changed`).
- Both one-active-application partial unique indexes (user, PAN) now cover
  `pending, submitted, queued, submitting` (still `not dry_run`). New indexes: queued by
  `(queued_for, created_at, id)` and pending/submitting by `coalesce(sent_at, created_at)`.
- `ipo_app` gets SELECT on `nse_holidays` (plus an ipo_app-only RLS policy) to count bidding days.
  No write grant. anon/authenticated/ipo_api still get nothing.
- The claim is `update ... set status = 'submitting' where id = $1 and status = 'queued'`. One row
  changes for exactly one caller, so two API processes never send the same application.
- Not re-runnable. `verify_access.sql` V18.
- Rollback: `supabase/scripts/rollback_20261213000000_applications_queue.sql`. Set
  `QUEUE_ENABLED=false` first. With queued/submitting rows it refuses unless
  `set ipo_kasauti.drop_queue = 'yes';`. With the switch, queued rows become `cancelled` (never sent)
  and submitting rows become `pending` (reconcile decides).
- Not run against a database here. Static test: `TestQueueMigrationText`. DB test:
  `TestIntegrationQueueStore` (needs `TEST_DATABASE_URL`).

## 17. Application number series (`20261214000000`)

Per-IPO number range from the merchant banker (`docs/admin.md` §6).

- `ipo_settings` gets `series_prefix`, `series_width`, `series_start`, `series_end`, `series_next`
  (all NULL or all set; one check constraint keeps `series_next` between start and end + 1 and the
  full number within 16 characters).
- Apply takes a number with `update ... set series_next = series_next + 1 where series_next <= series_end
  returning ...` inside the create transaction: the row lock hands out one number per application and
  a rollback gives it back.
- `ipo_settings_audit` now also writes `ipo.series.*` rows; `ipo_settings_before_write` leaves
  `updated_at` alone when only `series_next` moves.
- No new table, role, grant or policy.
- Rollback: `supabase/scripts/rollback_20261214000000_ipo_number_series.sql` (deploy the old server
  first; refuses while a series is set unless `set ipo_kasauti.drop_number_series = 'yes';`).
- Run against a local Postgres 18 only (migration, rollback, re-apply), not against Supabase. Static
  test: `TestSeriesMigrationText`. DB tests: `TestIntegrationSeries`, `TestIntegrationSeriesNumbers`.

## 18. Admin users view (`20261215000000`)

`public.admin_users`: a view over `auth.users` with only `id, email, name, created_at, last_sign_in_at`
(`name` = Google `full_name` / `name` from `raw_user_meta_data`). The admin dashboard uses it to show who
applied (`docs/admin.md` §7).

- Owner-rights view (not `security_invoker`), so `ipo_app` needs nothing on the `auth` schema.
- `select` for `ipo_app` only; `anon`, `authenticated`, `ipo_api`, `service_role` get nothing (the
  migration's DO block checks this), so PostgREST does not expose it.
- Apply before deploying the server: `GET /admin/applications` joins this view.
- Rollback: `supabase/scripts/rollback_20261215000000_admin_users_view.sql` (deploy the old server first).
- Run against a local Postgres 18 only (with a stand-in `auth.users`), not against Supabase.
  DB test: `TestIntegrationApplications`.

## 19. Many PANs per account in one IPO (`20261216000000`)

The app now applies with every saved PAN at once, one application per PAN.

- Drops `applications_one_active_per_user_ipo` (one active application per user per IPO).
- `applications_one_active_per_pan_ipo` stays: the same PAN cannot have two active applications in
  one IPO, whichever account sends it. `409 application_exists` now means only this.
- Apply before shipping the new app: without it the second PAN of the same account gets 409.
- The per-user rate limit went from 10 to 60 new attempts an hour (`perUserPerHour`).
- Rollback: `supabase/scripts/rollback_20261216000000_applications_many_pans_per_user.sql` (fails while
  any user has two active applications in one IPO).
- Run against a local Postgres 18 only. DB test: `TestIntegrationStoreLifecycle`.

## 20. IPO logo and company website (`20261216000100`)

Admin-uploaded company logos (`docs/admin.md` §8).

- `ipo_settings` gets `logo_url` and `company_website` (nullable, `https://`, at most 200 characters so
  they fit the audit log's value columns).
- `ipo_settings_audit` now also writes `ipo.logo.*` and `ipo.website.*` rows.
- `ipo_public` is redefined with a `left join` on `ipo_settings` and one new last column, `logo_url`
  (31 columns). It is still an owner-rights view, so `ipo_api` gets nothing on `ipo_settings` (the DO
  block checks this). `company_website` is not in the view.
- Creates the public Storage bucket `ipo-logos` (500 KB, PNG/JPG/WebP/SVG). No `storage.objects` policy:
  only the backend's Storage S3 key (`STORAGE_*`) can write, which means only the admin API.
- No new table, role, grant or policy.
- Apply before deploying the server: `GET /ipos` selects `logo_url`.
- Rollback: `supabase/scripts/rollback_20261216000100_ipo_logo.sql` (deploy the old server first;
  refuses while a logo or website is set unless `set ipo_kasauti.drop_ipo_logo = 'yes';`; the bucket
  and its files stay, remove them in the dashboard).
- Run against a local Postgres 18 only (stand-in `storage.buckets`; migration, rollback, re-apply), not
  against Supabase. Static test: `TestLogoMigrationText`. DB test: `TestIntegrationLogoAndWebsite`.

## 21. Job runs and NSE session log (`20261217000000`)

- `public.job_runs`: `id`, `job` (`sync`/`holidays`/`allotment`), `trigger` (`schedule`/`manual`),
  `triggered_by` (manual par admin ka email), `started_at`, `finished_at`, `status`, `summary jsonb`, `error`.
  Index `(job, started_at desc)`; unique index `(job) where status = 'running'` (ek job ka ek hi chalu run).
- `public.nse_session_log`: `id`, `at`, `kind` (`login_ok`/`login_failed`). Koi login ID, token ya password nahi.
- RLS on; sirf `ipo_app` (job_runs: select/insert/update/delete; nse_session_log: select/insert/delete).
  `anon`, `authenticated`, `ipo_api`, `service_role` ko kuch nahi.
- 90 din se purani rows sync ke ant me API hatati hai.
- Rollback: `supabase/scripts/rollback_20261217000000_job_runs.sql` (guard `set ipo_kasauti.drop_job_runs = 'yes'`).

## 22. Saved PANs on the account (`20261218000000`)

- `public.saved_investors`: `id` (app/website banata hai, UUID), `user_id`, `investor_enc` (naam, PAN,
  depository, DP id, client/BO id, UPI: AES-256-GCM, `APP_ENCRYPTION_KEY`, AAD `saved:<user_id>:<id>`),
  `enc_key_version`, `pan_last4`, `pan_hmac` (keyed), `created_at`, `updated_at`.
  Unique `(user_id, pan_hmac)`: ek account me ek PAN ek hi baar. Ek account me zyada se zyada 20.
- RLS on; sirf `ipo_app` (select/insert/update/delete). `anon`, `authenticated`, `ipo_api`, `service_role` ko kuch nahi.
- API: `GET /api/v1/me/investors` (poori values, sirf maalik ko), `PUT /api/v1/me/investors/{id}` (add/edit),
  `DELETE /api/v1/me/investors/{id}`. Code: `backend-go/internal/apply/saved.go`.
- Pehle ye list sirf phone (secure storage) / browser (localStorage) me thi. Naya app aur website pehli
  login par wahan ki list yahan bhejte hain aur device se hata dete hain.
- **Account delete karte waqt** (abhi haath se): `delete from public.saved_investors where user_id = '<id>';`
  (auth.users par foreign key nahi hai).
- Rollback: `supabase/scripts/rollback_20261218000000_saved_investors.sql` (guard
  `set ipo_kasauti.drop_saved_investors = 'yes'`; pehle purana server, app aur website).
