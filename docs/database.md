# IPO Kasauti database notes

Covers the schema in `supabase/migrations/20261202000000_create_ipos.sql` and how
`scrapers/ipo_scrapers/sync_ipos.py` uses it.

## 1. What the app can see

| Object | Who reads it | Who writes it |
|---|---|---|
| `public.ipo_public` (view) | `anon`, `authenticated`, `service_role` | nobody |
| `public.ipos` (table) | `service_role` only | `service_role` only |
| `public.ipo_sources` (table) | `service_role` only | `service_role` only |

The app must query `ipo_public`, never `ipos`. The view lists its columns explicitly, so a
column added to `ipos` later stays private until someone adds it to the view (a test fails
until every `ipos` column is classified as public or private).

Private columns, absent from the view: `name_key`, `field_sources`, `needs_review`,
`review_history`, `primary_source`, `created_at`.

### Grants and RLS, and why

1. **RLS is enabled on both tables with no policies.** For `anon` and `authenticated` that
   means deny everything. `service_role` has `BYPASSRLS`, so the scraper is unaffected.
2. **`revoke all` on both tables and on the view from `public`, `anon`, `authenticated`.**
   Supabase's default privileges grant `ALL` on every new table and view in `public` to
   `anon` and `authenticated`. Without the revoke the grants below would be additive.
3. **`grant select on ipo_public to anon, authenticated`** is the only privilege the app
   roles hold.
4. **The view uses `security_invoker = false`** (owner rights). It reads `ipos` as its owner,
   which is also the table owner and therefore not subject to RLS. This is what lets the app
   read the view while holding no privilege at all on `ipos`.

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
  the select list.
- Rows with `needs_review = true` are still visible in the view. Hiding them is a product
  decision (add `where not needs_review`); it is not done today.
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

Rules the sync follows:

- It never sends `needs_review = false`. Only a person clears the flag.
- A record whose `match_method` is `ambiguous` is re-evaluated on every sync. If the result
  is the same as the last history entry nothing is written, so a flag a person cleared stays
  cleared. If the result changed, a new history entry is appended and the flag is set again.
- Re-evaluation never moves a source record to another IPO, even when the match now looks
  safe (`resolvable_isin` / `resolvable_name_date`). Merging is a manual step.
- A canonical IPO with no source record (an orphan) is never an auto-merge target. The
  incoming record gets its own IPO with `candidate_has_no_source`, and the orphan itself is
  flagged with an `orphan_blocked_match` entry.
- After a partial write (`ipos` written, `ipo_sources` not), the next sync restores
  `match_method = 'ambiguous'` and the reason from `ipos.review_history`.

To resolve a flag by hand: set `ipo_sources.match_method = 'manual'` (stops re-evaluation
for that record), repoint `ipo_id` if the records are the same issue, then set
`ipos.needs_review = false`.

The trigger `ipos_guard_review` enforces two things in the database: clearing
`needs_review` appends a `cleared` entry with the database role that did it, and an update
is rejected unless the old `review_history` is an exact prefix of the new one (entries
cannot be removed, edited or reordered; only appended). One consequence: if a person clears
a flag while a sync is between its read and its write, that sync's write to the row fails
and the sync aborts; the next run succeeds.

## 3. Read completeness

The resolver's decisions are only valid if it saw every existing row. A truncated read
makes existing IPOs look new. `SupabaseStore.select` therefore either returns the whole
table or raises `IncompleteReadError`:

- every page is requested with `Prefer: count=exact`, and reading continues until the
  number of rows equals the reported total (a short page is not treated as the last page,
  because the server's `max-rows` can be smaller than the requested limit);
- it fails if `Content-Range` is missing or has no total, the total changes between pages,
  a page's range does not match what was requested, a page is not a JSON list, pages run
  out early, or a unique key appears twice.

`read_existing` adds a cross-check: every `ipo_sources.ipo_id` must be present in the
`ipos` rows that were read. All reads and checks happen before the first write.

## Sync run: what it writes and how it ends

- `ipos.updated_at` means "the data in this row changed". Before writing, the sync compares
  each canonical row with what is in the database and does not send rows that are identical,
  so their `updated_at` stays as it was. `created_at` and `ipo_sources.first_seen_at` are
  never sent. `ipo_sources.last_seen_at` moves on every sync.
- After all writes the sync re-reads both tables and counts canonical IPOs that have no
  source record. The count is in the summary as `orphans_after`.
- Exit codes: `0` success (requires `orphans_after == 0`), `1` the sync failed, `2`
  configuration is wrong. A failed run logs one `sync fail (...)` line and never logs `done:`.
  An orphan failure happens after the writes, which are not rolled back: it means "a person
  must look before the next run", not "nothing was written".
- Error lines carry the PostgREST error code and message only (not the row that was sent),
  and the key and project URL are redacted. An unexpected exception logs a redacted traceback.

## 4. Keys and configuration

| Variable | What it holds | Used by |
|---|---|---|
| `SUPABASE_URL` | project URL | scraper |
| `SUPABASE_SECRET_KEY` | secret key (`sb_secret_...`) or the legacy `service_role` JWT | scraper only |

- Local runs read these from `scrapers/.env` (never committed; see `scrapers/.env.example`).
  The scheduled workflow reads repository secrets with the same two names.
- The publishable (anon) key belongs to the app only. The scraper refuses to start if
  `SUPABASE_SECRET_KEY` holds a publishable key or a JWT whose role is not `service_role`,
  and it does not fall back to the old name `SUPABASE_SERVICE_KEY`.
- The secret key bypasses RLS. It must never be shipped in the app or printed in logs.

## 5. Concurrency (not implemented yet)

### Today

The sync is read, decide in Python, then write, over separate HTTP requests. Two syncs
running at once can both decide a record is new, or one can overwrite the other's
decision. The only protection is the `concurrency: group: sync-ipos` setting in
`.github/workflows/sync-ipos.yml`. That covers that one workflow. It does not cover a
second workflow, or someone running the job from a laptop. For the NSE-only phase this is
acceptable as long as nobody runs the job by hand while the schedule is active.

### Recommended for NSE + BSE

A lock taken over PostgREST cannot be held across requests, because each request is its
own transaction. So the lock has to live inside a single database call, and the write has
to become one transaction.

1. **One RPC does the whole write.** A `security definer` function, executable only by
   `service_role`, for example `ingest_batch(expected_generation bigint, ipos jsonb,
   sources jsonb, orphan_flags jsonb)`. It upserts `ipos` and `ipo_sources` in one
   transaction. This also removes partial writes.
2. **Advisory lock inside it.** First statement:
   `perform pg_advisory_xact_lock(hashtext('ipo_kasauti.ingest'));`
   Transaction-scoped locks are released on commit or rollback and work through the
   Supabase connection pooler. Session-level `pg_advisory_lock` does not survive
   transaction pooling and must not be used.
3. **Generation check for the read-decide-write gap.** A one-row table
   `sync_state(generation bigint)`. The scraper reads `generation` along with its other
   reads. The RPC, after taking the lock, raises if `generation` differs from
   `expected_generation`; otherwise it writes and increments it. A scraper that loses the
   race re-reads and re-resolves. The lock makes writers take turns; the generation check
   makes sure nobody writes decisions based on data another writer has since changed.
4. **Run each source as its own job with the same lock and check**, rather than one job per
   exchange assuming it is alone.

Unique constraints remain the last line of defence: `(source, source_symbol, open_date)`
already prevents duplicate source rows, and deterministic UUIDv5 ids prevent duplicate
canonical rows for the same source key. Neither prevents two different sources creating
two canonical rows for one issue at the same time; the lock and generation check do.

A lease row (`sync_locks(name, holder, expires_at)`) was considered and not recommended:
it needs expiry and fencing logic to be safe when a job dies, and the generation check is
needed anyway.
