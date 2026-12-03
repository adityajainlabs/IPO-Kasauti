# IPO Kasauti backend

FastAPI backend for the IPO Kasauti Flutter app. The app talks only to this API, never to
PostgreSQL or Supabase directly.

Stack: FastAPI, Pydantic v2 / pydantic-settings, SQLAlchemy 2.x (sync) with psycopg 3,
PostgreSQL managed by Supabase. The schema lives in `../supabase/migrations`. This service
never creates or migrates tables.

## Layout

```
app/
  main.py               application factory (create_app)
  core/
    config.py           settings from environment / backend/.env
    logging.py          stdout logging (text or JSON) with request ids
    middleware.py       request id, access log, last-resort 500 handler
    exceptions.py       AppError hierarchy + handlers -> error envelope
    responses.py        {"data": ...} / {"error": {...}} envelopes
  db/
    base.py             declarative Base (no models yet)
    session.py          engine, session factory, DbSession dependency, SELECT 1 check
  api/
    health.py           GET /health, GET /health/ready (unversioned, for probes)
    v1/router.py        everything under /api/v1 (empty in Phase 1)
tests/
```

Feature modules added in later phases follow `api/v1/<module>.py` (router) →
`services/` → `repositories/` → `schemas/`, created when the first module needs them.

## Local setup

Requires Python 3.12+ (CI for the scrapers uses 3.13).

```bash
cd backend
python -m venv .venv
# Windows: .venv\Scripts\activate    macOS/Linux: source .venv/bin/activate
pip install -e ".[dev]"
cp .env.example .env     # then fill in values locally; .env is git-ignored
```

All variables are documented in `.env.example`. Without `DATABASE_URL` the app still starts:
`/health` returns 200 and `/health/ready` returns 503 (`database_not_configured`).

### Database credentials

`DATABASE_URL` must point at a **dedicated, restricted PostgreSQL role** for the API. Never use
the Supabase secret/service-role key or the `postgres` user. In `staging`/`production` the app
refuses to start if the URL uses a privileged role (`postgres`, `service_role`,
`supabase_admin`, `authenticator`, ...) or lacks `sslmode=require`.

`postgresql://` URLs are rewritten to `postgresql+psycopg://`. Prepared statements are disabled
(`prepare_threshold=None`) so the Supabase transaction pooler (port 6543) works.

## Run

```bash
uvicorn app.main:create_app --factory --reload --no-access-log
```

`--no-access-log` is recommended. The app also disables uvicorn's access logger itself,
because that log includes query strings. The app's own access log records method, path,
status and duration only.

- http://127.0.0.1:8000/health
- http://127.0.0.1:8000/health/ready
- http://127.0.0.1:8000/docs (disabled in production unless `DOCS_ENABLED=true`)

## Tests and checks

```bash
pytest              # unit tests; integration tests skip without TEST_DATABASE_URL
ruff check .
mypy
```

Real-database tests (use a local or disposable database, never production):

```bash
TEST_DATABASE_URL=postgresql://user@127.0.0.1:5432/postgres pytest -m integration
```

## API conventions

- Versioned routes live under `/api/v1`. Health probes are unversioned.
- Success: `{"data": ...}`.
- Error: `{"error": {"code", "message", "details", "request_id"}}`. Validation errors list
  `loc`/`message`/`type` only and never echo submitted values.
- Every response carries `X-Request-ID`. A valid incoming value (`[A-Za-z0-9._-]{1,64}`) is
  kept; otherwise one is generated.

## Data-handling rules

- Never log query strings, headers or request bodies. HTTP client libraries (httpx/httpx2)
  are held at WARNING because they log full URLs.
- SQL parameters are hidden from SQLAlchemy errors (`hide_parameters=True`).
- PANs never reach this backend.
