# IPO Kasauti backend (Go)

Go port of the FastAPI backend in `../backend` (Phase 1: foundation only). The Flutter app
talks only to this API, never to PostgreSQL or Supabase directly. The Python version stays in
place until this one is reviewed; the HTTP behaviour of the two is meant to be identical.

Stack: Go 1.26+, [chi](https://github.com/go-chi/chi) router, [Huma v2](https://huma.rocks)
for typed handlers, validation and OpenAPI, [pgx v5](https://github.com/jackc/pgx) pool,
`log/slog`. PostgreSQL is managed by Supabase. The schema lives in `../supabase/migrations`;
this service never creates or migrates tables.

## Layout

```
cmd/api/main.go            entry point: load config, serve, graceful shutdown
cmd/allotment/             NSE allotment window -> our applications (eipo_job_state)
internal/
  config/                  settings from environment / ./.env, with validation
  logging/                 slog (text or JSON) with request id on every record
  apierr/                  {"data": ...} / {"error": {...}} envelopes and error constructors
  db/                      pgx pool, SELECT 1 + ipo_public readiness checks, error classification
  ipos/                    GET /api/v1/ipos, /ipos/{id}, /ipos/{id}/subscription (views only)
  auth/                    Supabase access token (Google Sign-In only; RS256/ES256, JWKS cache) middleware; GET /api/v1/me
  apply/                   /api/v1/applications: validation, AES-GCM investor data, ipo_app store, NSE add
  server/
    server.go              App (New): router, Huma config, error mapping, /api/v1 group
    middleware.go          request id, nosniff, access log, panic -> 500 envelope
    cors.go                CORS for browser clients
    health.go              GET /health, GET /health/ready (unversioned, for probes)
```

Feature modules added in later phases register on `App.V1` (the `/api/v1` group), with
`internal/<module>/` holding handlers â†’ services â†’ repositories.

## Local setup

```bash
cd backend-go
cp .env.example .env     # fill in values locally; .env is git-ignored
go run ./cmd/api
```

All variables are documented in `.env.example`; the names are the same as the Python version's,
plus `HOST` / `PORT` (default `127.0.0.1:8000`). Without `DATABASE_URL` the app still starts:
`/health` returns 200 and `/health/ready` returns 503 (`database_not_configured`).

Build a binary: `go build -o bin/api ./cmd/api`.

### Database credentials

`DATABASE_URL` must point at a **dedicated, restricted PostgreSQL role** for the API. Never use
the Supabase secret/service-role key or the `postgres` user. In `staging`/`production` the app
refuses to start if the URL uses a privileged role (`postgres`, `service_role`,
`supabase_admin`, `authenticator`, ...) or lacks `sslmode=require`.

Prepared statements are off (`QueryExecModeExec`, no statement cache) so the Supabase
transaction pooler (port 6543) works. The pool opens connections lazily and holds at most
`DB_POOL_SIZE + DB_MAX_OVERFLOW` of them.

- http://127.0.0.1:8000/health
- http://127.0.0.1:8000/health/ready
- http://127.0.0.1:8000/docs (disabled in production unless `DOCS_ENABLED=true`)

`/health/ready` checks `SELECT 1` and that the role can read `ipo_public`
(`select 1 from ipo_public limit 1`); either failing is a 503 with `details.checks`.

## IPO endpoints (Phase 3)

Full client docs: `../docs/api.md`. OpenAPI: `/openapi.json`.

- `GET /api/v1/ipos` – `status` (comma list, default `open,upcoming,closed`), `board`,
  `limit` (1–100, default 20), `cursor`. Opaque keyset cursor tied to the filters.
- `GET /api/v1/ipos/{id}` – every `ipo_public` column plus `min_investment`
  (`price_max * coalesce(min_bid_quantity, lot_size)`).
- `GET /api/v1/ipos/{id}/subscription` – `ipo_subscription_latest`; 404 if the IPO is not in
  `ipo_public`, 200 with an empty list if it has no data yet.

The API reads only the views `ipo_public` and `ipo_subscription_latest` (role `ipo_api`),
never tables. It needs migration `20261208000100_add_min_bid_quantity.sql` (the sync too):
apply it before running either, otherwise the IPO endpoints answer 500. Every query runs under `DB_QUERY_TIMEOUT_SECONDS` (default 5). Connection
failures and timeouts are 503 `database_unavailable`; other database errors (missing grant, SQL
bug) are a generic 500 and only the SQLSTATE / error type is logged.

## Login (Google Sign-In only, via Supabase Auth)

Protected routes (`/api/v1/me`, `/api/v1/applications`) need
`Authorization: Bearer <Supabase access token>`. Set `AUTH_JWKS_URL`, `AUTH_ISSUER`,
`AUTH_AUDIENCE` (Supabase values in `.env.example`); unset = those routes answer 503
`auth_not_configured`. Only RS256/ES256 keys from the JWKS (HS256 refused); `iss`, `aud`, `exp`,
`iat`, a non-empty `sub`, `role=authenticated` and non-anonymous users are checked with 60 s
leeway; a bad token is 401. A valid token is still 403 `sign_in_not_allowed` unless
`app_metadata.provider`/`providers` holds an `ALLOWED_AUTH_PROVIDERS` entry (default `google`),
the top-level `email_verified` claim is `true` (set by the Custom Access Token hook from migration
`20261211000000`; enable it in the Supabase dashboard), and `email` is a valid address (lowercased
and trimmed). JWKS keys are cached for the response's `max-age` (1 min to 24 h); an unknown `kid`
triggers at most one refresh per minute. Tokens and full email addresses are never logged; `/me`
returns `email_masked` (`a***@gmail.com`). Phone OTP, email OTP and the MSG91 SMS hook are gone;
the old variables (`APPLY_ALLOWED_PHONES`, `AUTH_DEV_PHONE`, `SUPABASE_SMS_HOOK_SECRET`, `MSG91_*`,
`SMS_HOOK_MAX_PER_HOUR`) make the server refuse to start. Details: `../docs/apply.md`; Flutter
sign-in: `../docs/api.md`.

Development only: `AUTH_DEV_TOKEN` (32+ characters) logs in a fixed dev user (`AUTH_DEV_EMAIL`)
without Supabase. Any other `APP_ENV` refuses to start with it set.

## IPO apply (`/api/v1/applications`)

Off unless `APPLY_ENABLED=true`, and then only for `APPLY_ALLOWED_EMAILS`. `APPLY_DRY_RUN`
defaults to **true**: everything runs (validation against a saved ipomaster file
`APPLY_IPOMASTER_FILE`, encryption, database rows marked `dry_run`) but nothing is sent to NSE.
Only `APPLY_DRY_RUN=false` reads `NSE_*`/`EIPO_ENV` and builds the eIPO client (login on first
use, at most 6 logins an hour, nseguard failure counter). `transactions/add` is sent once per
application and never retried. Tables are written as role `ipo_app` (`DATABASE_APP_URL`). Flow
and rules: `../docs/apply.md`.

## NSE eIPO client

`internal/eipo` is the client for the NSE eIPO member APIs (WEB API v1: login, heartbeat, logout,
ipomaster, transactions/add, transactions/fetch, allotment/fetch, allotment/{from}/{to}; query
server: demand, catwise). Bid rules:

- `transactions/add` is sent exactly once: never retried, not even after a 401 or a timeout. A
  missing or unclear answer is `eipo.ErrUnknownOutcome`; the caller confirms with
  `transactions/fetch`. HTTP 4xx is `eipo.ErrRejected`. `eipo.NotSent(err)` means the request never
  left (bad field, login guard, limiter).
- Investor values (PAN, UPI, DP/BO id, name) are `eipo.Sensitive` (always `****` when printed,
  logged or marshalled). Response structs do not decode the echoed investor fields, and NSE reasons
  pass through `eipo.RedactPII`.
- Per-endpoint spacing: login 500 ms, add 100 ms, fetch 50 ms, allotment/fetch 125 ms;
  `allotment/{from}/{to}` once per 15 minutes per client (a second call fails locally).
- `WithLoginLimit(max, per)` replaces the lifetime cap for long-running processes;
  `nseguard.Gate` refuses a login after 2 failed logins in 24 hours.

It is configured by `EIPO_ENV` (`uat` | `production`, no default), optional `EIPO_BASE_URL`,
and `NSE_MEMBER` / `NSE_LOGIN_ID` / `NSE_PASSWORD`; with none of the `NSE_*` set it is off.
Only the NSE commands read these, through `config.LoadEIPO()`. The API server (`config.Load()`)
never does, so a missing or partial NSE config does not affect it.

- A failed or expired-password login is `eipo.ErrAuth` and is never retried (5 wrong passwords
  lock the account). By default one client logs in at most twice (CLIs).
- HTTP 401 on a WEB API call: one re-login, the call repeated once. HTTP 429: `eipo.ErrRateLimited`.
- Calls are at least 600 ms apart. Redirects are not followed.
- Passwords, tokens and auth headers never appear in errors or logs.

Probe (run from `backend-go/`, needs a whitelisted IP):

```bash
go run ./cmd/eipo-probe                       # ipomaster summary
go run ./cmd/eipo-probe --symbol XYZ --save   # + catwise/demand; raw JSON in eipo_samples/ (git-ignored)
```

Before logging in, the probe prints the server, environment, member code and a masked login id,
then asks `Login karein? (yes/no)` (`--yes` skips it; without a terminal `--yes` is required).
It refuses to log in when `.eipo_login_failures` (git-ignored) holds 2 or more failed logins from
the last 24 hours. A successful login empties that file; `--reset-failures` empties it and exits
without logging in.

Exit codes: 0 ok, 1 eIPO error, 2 config/auth error or login not attempted.

## Sync (`cmd/sync`)

Reads NSE eIPO and writes `ipos`, `ipo_sources` and `ipo_subscription_snapshots` in one
transaction (details: `../docs/database.md`, section 10). Needs `SYNC_DATABASE_URL` (writer role)
plus the NSE variables; the API server reads neither.

```bash
go run ./cmd/sync --dry-run          # what would change; nothing is saved (ROLLBACK)
go run ./cmd/sync --yes --skip-subscription   # real run (catwise abhi band: NSE se GET par status=error)
```

It has the probe's login guards (target shown first, `yes` or `--yes`, stop after 2 failed logins
in 24 hours). It connects to the database and takes the advisory lock before it logs in to NSE.
Exit codes: 0 ok, 1 sync/DB error (including "another sync is running"), 2 config/auth error.

## Allotment job (`cmd/allotment`)

`go run ./cmd/allotment --yes` fetches allotment results for our submitted applications with one
NSE `allotment/{from}/{to}` call per run (NSE allows one per 15 minutes; the job keeps
`eipo_job_state`). It reads `DATABASE_APP_URL` (role `ipo_app`) and `NSE_*`; when there is nothing
to fetch or the last call was under 15 minutes ago it exits without touching NSE. Same login guards
as `cmd/sync`. Details: `../docs/apply.md`.

## Tests and checks

```bash
go test ./...        # integration tests skip without TEST_DATABASE_URL
go vet ./...
```

Real-database tests (local or disposable database, never production):

```bash
TEST_DATABASE_URL=postgresql://user@127.0.0.1:5432/postgres go test ./...
```

The sync and ipos integration tests need all migrations applied in that database; the ipos tests
also need a role that can insert seed rows and `SET ROLE ipo_api` (a local superuser). Each test runs inside a
transaction that is rolled back.

## API conventions

- Versioned routes live under `/api/v1`. Health probes are unversioned.
- Success: `{"data": ...}`.
- Error: `{"error": {"code", "message", "details", "request_id"}}`. Validation errors are 422
  with `loc`/`message`/`type` only and never echo submitted values.
- Handlers return `*apierr.Error` for client-visible failures. Any other error becomes a generic
  500 and only its Go type is logged.
- Every response carries `X-Request-ID`. A valid incoming value (`[A-Za-z0-9._-]{1,64}`) is
  kept; otherwise one is generated.

## Data-handling rules

- Never log query strings, headers or request bodies. The access log records method, path,
  status and duration only.
- Database failures log the error type only: driver messages can contain host and user names.
- Investor data (PAN, DP id, BO id, UPI id, name) reaches the backend only in
  `POST /api/v1/applications`, because NSE `transactions/add` needs it. It is stored only
  encrypted (`investor_enc`, AES-256-GCM, key `APP_ENCRYPTION_KEY` outside the database); in clear
  only `pan_last4`, a keyed `pan_hmac` and a masked UPI id. It is never logged, never in an error
  message, never in `application_events`, and responses show only `XXXXXX1234` style masks.

## Differences from the Python version

- Logs use slog's `key=value` text form (or JSON with keys `ts`, `level`, `logger`, `message`,
  `request_id`) instead of Python's `asctime level name [request_id] message` line.
- Validation `type` is always `value_error` (Pydantic used finer-grained types).
- The pool has one hard cap (`DB_POOL_SIZE + DB_MAX_OVERFLOW`) instead of a base pool plus overflow.
- `/docs` uses Stoplight Elements instead of Swagger UI. `/openapi.json` is OpenAPI 3.1.
- The panic stack trace is logged, but not the panic value or a plain error's message.
