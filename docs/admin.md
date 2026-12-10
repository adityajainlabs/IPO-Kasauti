# Admin: IPO-wise application number prefix

Har IPO ke liye application number ka prefix alag rakha ja sakta hai. Override na ho to env
`APPLICATION_NUMBER_PREFIX` (default) lagta hai. Application number = prefix + zero-padded
sequence, kul theek 16 akshar (NSE `applicationNumber` String(16)), jaise `AB00000000000042`.

> **Chetavani:** prefix badalne se purani applications ke number **nahi** badalte. Naya prefix sirf
> uske baad bani applications par lagta hai. NSE par purane number waise hi rehte hain.

## 1. Setup

1. Migration `supabase/migrations/20261212000000_admin_ipo_settings.sql` Supabase SQL Editor me
   chalayein (20261209000100 `ipo_app` ke baad). Jaanch: `supabase/scripts/verify_access.sql` ka V17.
   Rollback: `supabase/scripts/rollback_20261212000000_admin_ipo_settings.sql`.
   **Pehle migration, phir naya server deploy**: apply ab IPO padhte waqt `ipo_settings` join karta hai.
2. `.env` me:
   ```
   ADMIN_EMAILS=boss@gmail.com,ops@example.in
   DATABASE_APP_URL=postgresql://ipo_app.<project_ref>:<password>@<pooler_host>:6543/postgres?sslmode=require
   ```
   - Comma list, case/space se fark nahi. `*` mana hai.
   - `ADMIN_EMAILS` set ho to `DATABASE_APP_URL` (role `ipo_app`) zaroori hai, `APPLY_ENABLED=false` ho tab bhi.
   - Login wahi Google Sign-In token (`Authorization: Bearer <session.accessToken>`). Email list me
     nahi = `403 admin_only`.
   - Development: `AUTH_DEV_TOKEN` wala dev user tabhi admin hai jab `AUTH_DEV_EMAIL` bhi
     `ADMIN_EMAILS` me ho. Dev token sirf `APP_ENV=development` me chalta hai.

## 2. Endpoints

Sab `/api/v1/admin/...`, login + admin zaroori, jawab `Cache-Control: private, no-store`.
Kram: token nahi/galat = 401 (ya 503 `auth_not_configured`), admin nahi = 403 `admin_only` (body
padhne se pehle), phir validation.

### `GET /api/v1/admin/ipos?limit=100`

IPO list (naye pehle, `limit` 1–500, default 100).

```json
{"data": [{
  "id": "11111111-1111-4111-8111-111111111111",
  "company_name": "Guj Victory Ltd", "symbol": "GUJVICTORY", "status": "open",
  "open_date": "2026-12-09", "close_date": "2026-12-11",
  "application_number_prefix": "AB",
  "default_prefix": "KAS",
  "effective_prefix": "AB",
  "real_applications": 3,
  "submitted_applications": 2
}]}
```

- `application_number_prefix`: is IPO ka override, `null` = default.
- `default_prefix`: `APPLICATION_NUMBER_PREFIX` (`null` = set nahi, jaise apply band ho).
- `effective_prefix`: nayi applications par yahi lagega.
- `real_applications`: asli (dry run nahi) applications, koi bhi status; `submitted_applications`: inme se NSE par submitted.

### `PUT /api/v1/admin/ipos/{id}/settings`

```json
{"application_number_prefix": "AB"}
{"application_number_prefix": null}
```

- 1–4 capital letters (`A-Z`). Galat (`"ab"`, `"ABCDE"`, `"A1"`, `""`), field gayab ya galat JSON = `422 validation_error`
  (`details: [{"field": "application_number_prefix", "code": "invalid_prefix"}]`).
- `null` = override hatao, default par wapas.
- IPO `ipo_public` me nahi / id galat = `404 not_found`.
- Wahi value dobara = `200`, `"changed": false`, kuch nahi likha jaata (audit row bhi nahi).

```json
{"data": {"ipo_id": "1111...", "application_number_prefix": "AB", "default_prefix": "KAS",
  "effective_prefix": "AB", "changed": true, "updated_at": "2026-12-08T10:00:00Z", "updated_by": "boss@gmail.com"}}
```

### `GET /api/v1/admin/audit?limit=50`

Aakhri badlaav (naye pehle, `limit` 1–200, default 50).

```json
{"data": [{"id": 7, "at": "2026-12-08T10:00:00Z", "admin_email": "boss@gmail.com",
  "action": "ipo.prefix.update", "ipo_id": "1111...", "old_value": "AB", "new_value": null}]}
```

`old_value`/`new_value` `null` = default. `action`: `ipo.prefix.insert | update | delete`.

### curl

```sh
TOKEN='<Google Sign-In session.accessToken>'   # kabhi commit/share nahi
API=http://127.0.0.1:8000/api/v1

curl -s -H "Authorization: Bearer $TOKEN" "$API/admin/ipos?limit=20"

curl -s -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"application_number_prefix":"AB"}' "$API/admin/ipos/<ipo_id>/settings"

curl -s -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"application_number_prefix":null}' "$API/admin/ipos/<ipo_id>/settings"

curl -s -H "Authorization: Bearer $TOKEN" "$API/admin/audit?limit=50"
```

## 3. Supabase Table Editor se badalna

1. Table Editor → `ipo_settings`.
2. IPO ki row na ho to **Insert row**: `ipo_id` = IPO ka id (`ipos.id`), `application_number_prefix`
   = jaise `AB`. Row ho to `application_number_prefix` edit karein. Default par wapas = cell **NULL** karein
   (khaali string nahi; check constraint `^[A-Z]{1,4}$` use rokta hai).
3. `updated_by` me **apna email likhna achha hai**. Na likhein/na badlein to trigger `db:<role>`
   (jaise `db:postgres`) likh deta hai. `updated_at` trigger khud bharta hai.

Table Editor ka badlaav bhi audit me aata hai: `ipo_settings` par trigger har prefix badlaav
(insert/update/delete) ki row `admin_audit_log` me likhta hai, chahe API se ho ya Table Editor/SQL se.
Prefix wahi rahe (sirf `updated_by` badle) to row nahi banti.

`admin_audit_log` append-only hai: UPDATE/DELETE/TRUNCATE kisi role ko nahi (trigger owner ko bhi
rokta hai). Ise Table Editor se edit na karein; error aayega.

## 4. 16 akshar ki seema

Prefix 1–4 akshar, baaki digits sequence (`application_number_seq`, sab IPOs ke liye ek). 4 akshar
ke prefix par 12 digits bachte hain. Number 16 se lamba bane, ya prefix galat ho (jaise
`APPLICATION_NUMBER_PREFIX` set nahi aur override bhi nahi), to apply
`500 application_number_unavailable` deta hai. Tab tak kuch DB me commit nahi hota aur NSE ko kuch nahi jaata.
Server log me `application number unavailable` (ipo_id, prefix ki lambai) dikhega.

## 5. Kaun kya kar sakta hai (database)

| Role | `ipo_settings` | `admin_audit_log` |
|---|---|---|
| anon / authenticated / ipo_api | kuch nahi | kuch nahi |
| ipo_app (Go API) | select, insert, update | select, insert |
| service_role | select, insert, update, delete | select, insert |

RLS on hai; policies sirf `ipo_app` ke liye.

## 6. Application number series (merchant banker ki range)

Merchant banker har IPO ke liye form number ki range deta hai, jaise `JBL121690001` se
`JBL121691001`. Series set ho to us IPO ki har **asli** application ka number isi range se, ek-ek
badhkar, aata hai. Wahi number NSE ko `applicationNumber` me aur har bid ke `remark` me jaata hai
(merchant banker isi se ginti karta hai). Setup: migration
`supabase/migrations/20261214000000_ipo_number_series.sql` (pehle migration, phir naya server).

### `PUT /api/v1/admin/ipos/{id}/series`

```json
{"start": "JBL121690001", "end": "JBL121691001"}
{"start": null, "end": null}
```

- Dono number: wahi capital letters (0–8), utne hi ank, kul 16 tak, `end >= start`. Galat =
  `422 validation_error` (`details: [{"field": "series", "code": "invalid_series"}]`).
- Dono `null` = series hatao (prefix + sequence par wapas).
- Wahi range dobara = `"changed": false`, ginti nahi chhedi jaati.
- Nayi range me jo number pehle kisi application ko mil chuke, unke baad se shuru hota hai (number
  kabhi dobara nahi).

```json
{"data": {"ipo_id": "1111...", "changed": true,
  "series": {"start": "JBL121690001", "end": "JBL121691001", "next": "JBL121690001",
             "total": 1001, "used": 0, "remaining": 1001}}}
```

`GET /api/v1/admin/ipos` ki har row me bhi yahi `series` (ya `null`). `next: null` = series khatam.

### Niyam

- **Dry run** (`APPLY_DRY_RUN=true`) series ka number kharch nahi karta; prefix wala number banta hai.
- **Queue** hui application ko number turant milta hai (NSE ko baad me jaati hai). Cancel/fail hui
  application ka number wapas nahi aata.
- **Series khatam** ho jaaye to apply rukta nahi: number prefix + sequence se banta hai, remark
  `b1`..`b3`, aur server log me `number series exhausted, used prefix` (ipo_id). Aisi applications
  merchant banker ki ginti me nahi aayengi, isliye `remaining` par nazar rakhein aur nayi range daalein.
- Series badalne se purani applications ke number/remark nahi badalte.
- Audit: `admin_audit_log` me `ipo.series.insert | update`, value `START-END` (`null` = series nahi).
  Number allot hona audit me nahi aata.
- App: Profile → Admin (sirf `/me` ka `is_admin: true` ho tab dikhta hai).

## 7. Admin dashboard (React, `admin/`)

Browser ka dashboard: `admin/` (Vite + React + TypeScript). Login Google se (Supabase), phir `/me` ka
`is_admin` dekhta hai. Page (saaf paths, `#` nahi): `/overview`, `/applications` (`?ipo=`, `?user=`, `?open=<id>`), `/ipos`
(logo, website, series), `/users`, `/jobs`, `/audit`, `/login`. Purana `#/ipos` jaisa link khulte hi `/ipos` ban jaata hai.
Overview ke aankde browser me bante hain, `GET /admin/applications` ke sabse naye 1,000 rows se (alag stats endpoint abhi nahi).
Rang `app/lib/theme.dart` ke `Pal` se (`admin/src/styles.css` ke upar), logo `admin/src/brand.tsx` + `admin/public/` ki icon files.

### `GET /api/v1/admin/applications?ipo_id=&user_id=&status=&q=&limit=50&offset=0`

Sab applications, naye pehle. `q` = application number ka hissa, symbol, ya PAN ke aakhri 4 (A-Z 0-9, 16 tak).
Jawab: `{items, total, counts}`; `counts` har status ki ginti hai (status filter ke bina, tabs ke liye).
PAN/UPI sirf masked: admin ko bhi poora PAN/UPI nahi milta (`investor_enc` nahi khulta). Har row me
`user_email` aur `user_name` (Google login se, `admin_users` view); `user_id` se ek user ki applications.

### `GET /api/v1/admin/applications/{id}`

Ek application, uski `bids` (NSE bid reference, remark) aur `events` (aakhri 100, naye pehle).

### `POST /api/v1/admin/applications/{id}/refresh`

Is application ko NSE se dobara poochho (`transactions/fetch`; ek application par ek minute me ek baar, section 9):
DP check, UPI flags aur status taaza. Jawab = taaza detail. Apply band ho to 503 `apply_disabled`.

### `POST /api/v1/admin/applications/{id}/cancel`

User ki taraf se cancel. Niyam wahi jo user ke cancel ke (`docs/apply.md`): `queued` turant (NSE nahi);
NSE par gayi application ke liye server par `CANCEL_ENABLED=true` chahiye (warna 403 `cancel_disabled`),
bidding window ke andar, ek hi baar bheja jaata hai. Pehle `admin_audit_log` me `application.cancel`
row (admin email, IPO, application number); row na likhe to cancel bhi nahi.

### `GET /api/v1/admin/users?q=&limit=50&offset=0`

Login kiye hue users: `id, email, name, created_at, last_sign_in_at`, asli applications ki ginti
(`applications`, `submitted`) aur `last_applied_at`. Jisne haal me apply kiya woh pehle. `q` = email ya
naam ka hissa. Chahiye: `supabase/migrations/20261215000000_admin_users_view.sql` (**pehle migration,
phir naya server**: applications list bhi isi view ko padhti hai).

### Chalana aur deploy

```bash
cd admin
cp .env.example .env.local   # VITE_API_BASE, VITE_SUPABASE_URL, VITE_SUPABASE_ANON_KEY
npm install
npm run dev                  # http://localhost:5173
npm run build                # dist/ (static files)
```

Deploy (Cloudflare Pages ya koi bhi static host): root `admin`, build `npm run build`, output `dist`,
aur teeno `VITE_*` build variables. Saath me:

- API server par `CORS_ALLOW_ORIGINS=https://admin.ipolagao.com` (CORS ab `GET, PUT, POST` aur `Authorization`
  header deta hai; cookies nahi).
- Supabase → Authentication → URL Configuration → Redirect URLs me `https://admin.ipolagao.com`.
- Admin ka email `ADMIN_EMAILS` me.

Seedha `/ipos` kholne ya refresh par 404 na aaye, iske liye host ko har anjaan path par `index.html` dena hota hai:
`wrangler.jsonc` me `not_found_handling: "single-page-application"` yahi karta hai.

Bina backend ke UI dekhna (nakli data, sirf dev; production build me nahi jaata):
`VITE_MOCK=1 VITE_API_BASE=http://mock.local VITE_DEV_TOKEN=mock npm run dev`.

Local me Google login ke bina: backend `APP_ENV=development` + `AUTH_DEV_TOKEN`, aur `.env.local` me
`VITE_DEV_TOKEN` (sirf `npm run dev` me padha jaata hai, production build me nahi).

## 8. Logo aur company website

Migration: `supabase/migrations/20261216000100_ipo_logo.sql` (**pehle migration, phir naya server**:
naya server `ipo_public.logo_url` padhta hai). Yahi migration Storage ka public bucket `ipo-logos`
banati hai (500 KB, sirf PNG/JPG/WebP/SVG). Bucket par koi policy nahi: file sirf yeh API chadha sakti
hai, backend ki Storage S3 key se (`STORAGE_*`, `docs/deploy.md` §1.6).

### `PUT /api/v1/admin/ipos/{id}/logo`

Body = file ke bytes (multipart nahi). `Content-Type` = `image/png`, `image/jpeg`, `image/webp` ya
`image/svg+xml`.

```sh
curl -X PUT "$API/api/v1/admin/ipos/$IPO/logo" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: image/png" --data-binary @logo.png
```

```json
{"data": {"ipo_id": "…", "logo_url": "https://<ref>.supabase.co/storage/v1/object/public/ipo-logos/<ipo_id>/<hash>.png", "changed": true}}
```

| Status | Code | Kab |
|---|---|---|
| 413 | `payload_too_large` | 500 KB se badi |
| 415 | `unsupported_media_type` | `Content-Type` chaar me se nahi |
| 422 | `validation_error` (`invalid_image`) | file us kism ki nahi, ya SVG me script / event handler / `foreignObject` |
| 404 | `not_found` | IPO `ipo_public` me nahi |
| 503 | `logo_storage_not_configured` | `STORAGE_*` set nahi |
| 503 | `logo_storage_unavailable` | Storage ne file nahi li; dobara koshish |

- File ka naam `<ipo_id>/<content hash>.<ext>`: naya logo = naya URL, isliye app ka purana cache apne aap
  bekaar. Purani file Storage me rehti hai (Dashboard se hata sakte hain).
- Logo hatane ka endpoint nahi hai; galat logo ho to sahi wala dobara chadhayein.
- Public API me `logo_url` (aur `initials`, jo logo na hone par app dikhaata hai): `docs/api.md` §1.

### `PUT /api/v1/admin/ipos/{id}/website`

Body `{"company_website": "https://www.example.com"}` ya `{"company_website": null}` (hatao). Sirf
`https://`, 200 akshar tak; galat = `422` (`invalid_website`). Yeh sirf admin ke liye hai, public API me
nahi jaati. `GET /api/v1/admin/ipos` ki har row me `logo_url` aur `company_website` dono aate hain.

### Audit

`admin_audit_log` me `ipo.logo.insert | update` aur `ipo.website.insert | update`, purani aur nayi
value ke saath (DB trigger, usi transaction me). Table Editor se badlein to `admin_email` = `db:<role>`.

## 9. Jobs (`JOBS_ENABLED=true`, migration `20261217000000`)

Sync, holidays aur allotment ka har run `public.job_runs` me darj hota hai (schedule ho ya manual):
`running` → `success` / `failed` / `skipped`, `summary` (ginti) aur `error` (secret-free, URL ki query
kati hui, 500 akshar tak). API restart par bachi `running` rows `failed` ("interrupted") ho jaati hain.
90 din se purani rows (aur `nse_session_log`) sync ke ant me hatti hain. `JOBS_ENABLED` na ho to
teeno endpoint 503 `jobs_disabled`.

### `GET /api/v1/admin/jobs`

`jobs[]`: `sync`, `holidays`, `allotment` ke cards (`running`, `schedule`, `next_at`, `last` run,
`cooldown_seconds`, `blocked` = `running` / `busy` / `cooldown` / `nse_login_failed` / khaali).
`holidays` ka apna schedule nahi: wo sync ke saath din me ek baar aati hain; manual run unhe dobara laata hai.
`reconciler`: `watching` (applications jinka final haal abhi nahi), aakhri tick. `queue`: `queued`,
`next_send_on`. `session`: `last_login_at`, `logins_today` (IST), `failures_24h` (sirf jaankari),
`failure_counter` (nseguard ki counter file) aur `manual_blocked`. Token ya login ID kabhi nahi.

### `GET /api/v1/admin/jobs/runs?job=&status=&from=&to=&limit=50&cursor=`

Itihaas, naya pehle. `from`/`to` RFC 3339. `next_cursor` null = aakhri panna.

### `POST /api/v1/admin/jobs/{job}/run`

Sirf `sync`, `holidays`, `allotment`; 202 aur `run_id` turant, kaam background me, API ke chalu NSE
session se (naya login tabhi jab session ho hi na). Inkaar:

| HTTP | code | kab |
|---|---|---|
| 400 | `job_not_manual` | `queue`, `reconciler` ya anjaan job |
| 423 | `nse_login_failed` | nseguard ki failed-login counter file > 0 (ya padhi na jaaye) |
| 409 | `job_running` | koi bhi job chal raha hai (ek waqt me ek hi; schedule bhi isi taale se) |
| 429 | `job_cooldown` | isi job ka pichhla manual run `JOBS_MANUAL_COOLDOWN` (default 5m) ke andar; `details.retry_after_seconds` |

Har safal trigger par audit row `job.run` (`new_value` = job), run se theek pehle; audit na likhe to run nahi.

### `POST /api/v1/admin/applications/{id}/refresh`

Ab ek application par ek minute me ek baar (429 `refresh_cooldown`, `details.retry_after_seconds`) aur
audit row `application.refresh`.
