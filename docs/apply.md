# IPO apply: server ki taraf ka flow

Ye document server team ke liye hai (Flutter ke liye `api.md`). Phase 4 ke hisse jaise-jaise
banenge, yahan judte jaayenge.

## 1. Login: sirf Google Sign-In (Supabase Auth)

```
App --google_sign_in--> Google --idToken, accessToken--> App
App --signInWithIdToken(google, idToken, accessToken)--> Supabase Auth --> session (access token)
   (Supabase token banate waqt "Custom Access Token" hook: email_verified claim)
App --Authorization: Bearer <access token>--> hamari API /api/v1/me, /api/v1/applications...
```

Phone OTP, email OTP, MSG91 aur Send SMS hook ka saara code hata diya gaya hai. Hamara server
login ka koi hissa nahi chalata; sirf Supabase ka access token jaanchta hai.

**Token ki jaanch** (`internal/auth`). Inme se koi bhi galat ho to **401** `unauthorized`:
- Sirf Supabase ke **asymmetric** JWT signing keys (RS256 / ES256), JWKS
  (`https://<ref>.supabase.co/auth/v1/.well-known/jwks.json`) se. Dashboard me "JWT Signing
  Keys" chalu karni hongi; purane HS256 tokens 401 paate hain.
- `iss` = `https://<ref>.supabase.co/auth/v1`, `aud` = `authenticated`, `exp`, `iat`, `sub`
  (khaali nahi), `role` = `authenticated`, `is_anonymous` true nahi. 60 second skew.
- JWKS keys response ke `Cache-Control: max-age` tak cache (1 min se 24 ghante); anjaan `kid`
  par minute me zyada se zyada ek refresh.

**Login ke niyam.** Token sahi ho par inme se koi na maane to **403** `sign_in_not_allowed`:
- `app_metadata.provider` ya `app_metadata.providers[]` me `ALLOWED_AUTH_PROVIDERS` (default
  `google`) me se koi ho. `app_metadata` sirf Supabase server badal sakta hai.
- Top-level claim `email_verified` ki value JSON `true` ho. Ye claim migration
  `20261211000000` ka hook `auth.users.email_confirmed_at` se daalta hai.
  `user_metadata.email_verified` nahi padha jaata, kyunki user use `updateUser` se khud badal
  sakta hai.
- `email` claim sahi email ho. Server use lowercase + trim karta hai. `APPLY_ALLOWED_EMAILS` aur
  `AUTH_DEV_EMAIL` bhi isi tarah milaaye jaate hain.

Poora email kabhi log nahi hota. `/me` sirf `a***@gmail.com` lautata hai.

### Settings

| Variable | Value |
|---|---|
| `AUTH_JWKS_URL` | `https://<ref>.supabase.co/auth/v1/.well-known/jwks.json` |
| `AUTH_ISSUER` | `https://<ref>.supabase.co/auth/v1` |
| `AUTH_AUDIENCE` | `authenticated` |
| `ALLOWED_AUTH_PROVIDERS` | comma list, default `google` |
| `APPLY_ALLOWED_EMAILS` | apply ki ijazat wale emails, comma se (`*` = sab; staging/prod me live NSE ke saath mana). `APPLY_ALLOW_ALL=true` par ignore |
| `AUTH_DEV_TOKEN` / `AUTH_DEV_EMAIL` | sirf `APP_ENV=development`: nakli login (JWKS ke bina) |

Auth ke teeno (`AUTH_JWKS_URL`, `AUTH_ISSUER`, `AUTH_AUDIENCE`) saath set hon ya koi nahi. Auth
band ho to `/api/v1/me` 503 `auth_not_configured` deta hai.

Ye purane variables ab nahi padhe jaate: `APPLY_ALLOWED_PHONES`, `AUTH_DEV_PHONE`,
`SUPABASE_SMS_HOOK_SECRET`, `MSG91_AUTH_KEY`, `MSG91_TEMPLATE_ID`, `SMS_HOOK_MAX_PER_HOUR`. Inme se
koi bhi set ho to server **start nahi hota**, taaki purani `.env` chupchaap galat na chale.

### Supabase dashboard

1. **Migration** `supabase/migrations/20261211000000_access_token_email_verified.sql` ko SQL
   Editor me chalao.
2. Authentication > Hooks > **Customize Access Token (JWT) Claims** > Postgres, schema `public`,
   function `access_token_email_verified` > Enable. Hook on hone tak API har token par 403 deti hai.
3. Authentication > Sign In / Providers:
   - **Google** chalu karo. Client IDs me Google Cloud ka Web client id daalo, aur Android/iOS
     client ids bhi (comma se). Client secret bhi Web client ka.
   - Native `signInWithIdToken` ke liye "Skip nonce check" tabhi chalu karo jab app nonce na
     bheje.
   - **Phone** aur **Email** providers band karo. Agar wo chalu bhi rahe, unke token par API 403
     degi.
4. Purana Send SMS hook (Authentication > Hooks) band karo, aur MSG91 key rotate/delete karo.
5. Jaanch: `supabase/scripts/verify_access.sql` ka V16.

Rollback: **pehle** step 2 wala hook band karo, phir
`set ipo_kasauti.hook_disabled = 'yes';` ke baad
`supabase/scripts/rollback_20261211000000_access_token_email_verified.sql` chalao. Hook on rehte
function hataya to Supabase naye token nahi de paayega.

## 3. Applications (`/api/v1/applications`)

### Switches

| Variable | Default | Matlab |
|---|---|---|
| `APPLY_ENABLED` | `false` | band = har applications endpoint 403 `apply_disabled`, `/me` me `can_apply: false` |
| `APPLY_DRY_RUN` | `true` | NSE ko **koi** call nahi. ipomaster `APPLY_IPOMASTER_FILE` se, `transactions/add` ka jawab nakli ("DRY RUN"), rows `dry_run = true`. `false` par hi `NSE_*` padhe jaate hain |
| `APPLY_ALLOW_ALL` | `false` | `true` = har logged-in Google user (`email_verified`) apply kar sakta hai, `APPLY_ALLOWED_EMAILS` ignore. Startup par WARNING "apply sabke liye khula hai". Asli orders ke saath NSE config (`NSE_*` + `EIPO_ENV`) poora na ho to server start nahi hota ([deploy.md](deploy.md) "sabke liye kholna") |
| `APPLY_ALLOWED_EMAILS` | khaali | sirf in Google emails ko apply (lowercase + trim karke milaate hain); `*` = sab (staging/production me asli orders ke saath mana; wahan `APPLY_ALLOW_ALL=true`) |
| `APPLY_MAX_AMOUNT` | — | rupee, 1 se 500000; sabse badi bid par |
| `APPLICATION_NUMBER_PREFIX` | — | `[A-Z]{1,4}`; number = prefix + sequence, kul 16 (`KAS0000000000042`). Default: IPO-wise override `ipo_settings` me ([admin.md](admin.md)) |
| `APP_ENCRYPTION_KEY` | — | base64 32 byte. HKDF se do keys: AES-256-GCM (investor data) aur HMAC (PAN, request). Kabhi badalna mat |
| `DATABASE_APP_URL` | — | role `ipo_app` |
| `AUTH_DEV_TOKEN`, `AUTH_DEV_EMAIL` | — | sirf `APP_ENV=development`: Supabase ke bina ek dev user |
| `QUEUE_ENABLED` | `false` | bidding samay ke bahar ki application `queued` (neeche "Pre-apply queue"). Migration 20261213000000 zaroori |
| `QUEUE_BATCH` | `100` | sender ek DB query me kitni le (1-1000) |
| `QUEUE_TICK_MAX` | `10m` | sender ke ek tick ki kul seema (1m-60m; `90` = seconds); bachi agli tick me |

Live mode (`APPLY_DRY_RUN=false`): eIPO client API ke saath banta hai par login pehli zaroorat par;
ghante me max 30 login; har login se pehle `.eipo_login_failures` (24 ghante me 2 failed = band).

### `POST /api/v1/applications` ka kram

1. Login + switch + allowlist (403). Header `Idempotency-Key` (8-64 `[A-Za-z0-9_-]`).
2. Wahi key pehle aa chuki: body same = wahi application (200, `Idempotent-Replayed: true`, naya
   order nahi, window band ho to bhi); body alag = 422 `idempotency_key_reused`.
3. Per user 60 nayi koshish ghante me (429; process ke andar, ek instance ke liye).
4. Validation, NSE se pehle (422; `details` me sirf field aur code, value kabhi nahi):
   - investor: PAN `[A-Z]{5}[0-9]{4}[A-Z]` aur 4th akshar `P`; NSDL: `dp_id` `IN` + 6 ank,
     `client_ben_id` 8 ank; CDSL: `client_ben_id` 16 ank, `dp_id` nahi; UPI `naam@handle` (45 tak);
     naam optional (50 tak, sirf akshar).
   - IPO `ipo_public` me ho aur ipomaster me (sirf `EQUITY`; rights aur discount abhi nahi).
   - har bid: quantity ≥ `minBidQuantity` aur `lotSize` ka multiple; price band ke andar, tick par,
     2 decimal tak; cut-off par price nahi, amount = quantity × `cutOffPrice`; 1-3 bids, duplicate nahi.
   - **sabse badi bid** ka amount jis IND + UPI band (`minValue`..`maxValue`) me aaye wahi `ca_code`
     (RETAIL / INDIV / NIB). Us band ke `allowCutOff`, `maxQuantity`, `maxUpiLimit` aur
     `APPLY_MAX_AMOUNT` laagu.
   - samay IST: bidding dates ke beech, us category ke `startTime`..`endTime`; aakhri din
     `lastDayEndTime` (SME me 16:00). `QUEUE_ENABLED` par samay ke bahar = queue (neeche), baaki
     saari jaanch waisi hi.
5. DB me `pending` row (investor data encrypted, `pan_hmac`, bids, `application.created` event),
   **commit**. Ek PAN ki ek IPO me pehle se chalti application = 409 `application_exists` (ek user kai PAN se
   apply kar sakta hai, `20261216000000`)
   (dry run rows nahi gini jaati).
6. NSE `transactions/add` **ek baar** (15 s). App ka connection toot jaaye to bhi nateeja save hota hai.

| NSE ka nateeja | Row | HTTP |
|---|---|---|
| application success, saari bids success | `submitted` | 201 |
| application failed, koi bid success nahi | `failed` | 201 |
| adhura (kuch bids success, kuch failed) | `pending` | 202 |
| request NSE tak nahi gayi, ya NSE ne 4xx diya | `failed` | 201 |
| timeout, 5xx, 401, samajh na aaya jawab | `pending` (dobara add **kabhi nahi**) | 202 |

### Pending aur payment kaise pakke hote hain

`GET /api/v1/applications/{id}` sirf DB padhta hai; **NSE fetch GET par nahi hota**. Row ko taaza
rakhna background reconciler (neeche) aur NSE ke callbacks ka kaam hai. `transactions/fetch` me
application mile to NSE ke jawab se update (`submitted` wapas nahi girta, sirf DP/UPI flags
badalte hain; jawab me koi flag na ho to purana rehta hai).

**`failed` sirf saaf "record nahi mila" par:** `pending` application 10 min se purani ho aur
`transactions/fetch` `status: failed` ke saath "No Records Found", "No data found." ya
"Record not exist." de (client ise `eipo.ErrNoRecords` banata hai), tabhi `failed` ("NSE par
application nahi mili"); tab user dobara apply kar sakta hai. Baaki sab me application
**`pending` hi rehti hai** aur agli baar phir dekhi jaati hai: network, timeout, 5xx, 429,
login/auth error, samajh na aane wala jawab, aur "success" jawab jisme hamara number na ho
(event `nse.fetch.missing`).

**UPI payment ka haal (`nse.payment_state`, sirf asli `submitted` par):** NSE ke
`upiPaymentStatusFlag` se. Application ka `status` `submitted` hi rehta hai.

| `upi_payment_status` | `payment_state` | Matlab |
|---|---|---|
| null, 0, 10, anjaan | `mandate_pending` | investor ne mandate abhi approve nahi kiya |
| 100 | `blocked` | approve ho gaya, paisa block (`upi_amount_blocked`): app me "Applied" |
| 1, 11, 12, 13, 21, 22, 31 | `failed` | mandate fail / reject |
| 110 | `released` | block chhoot gaya (order cancel) |

**Background reconcile (API process):** live NSE ke saath (`APPLY_ENABLED=true`,
`APPLY_DRY_RUN=false`) server ek loop chalata hai:

- har **2 min** (pehla tick start ke 2 min baad);
- asli (dry run nahi) applications, saare users ki: `pending`, aur `submitted` jinka
  `payment_state` abhi `mandate_pending` hai. `blocked` / `failed` / `released` final hain: phir
  nahi dekhi jaatin;
- ek application par: bhejne ke 30 min tak har ~2 min (100 s), uske baad har **10 min**, IPO ki
  `close_date` ke 1 din baad tak (IST). Koi 15 min wali seema nahi;
- sabse purani jaanch pehle, ek tick me **zyada se zyada 50** (= 25 fetch/minute tak; NSE limit
  25/s); tick ka timeout 90 s;
- log me sirf ginti (`checked`, `settled`) aur `error_type`; koi PAN/UPI nahi;
- shutdown par `App.Close` pehle loop band karta hai aur uske khatam hone ka intezaar karta hai
  (beech ka fetch ruk jaata hai, application `pending` rehti hai), phir DB aur NSE session.

Dry run me ya apply band ho to loop chalta hi nahi.


### Kya kahan jaata hai

- `investor_enc`: PAN, depository, DP id, BO id, UPI, naam (AES-256-GCM, AAD = application id).
- saaf: `pan_last4`, `pan_hmac` (keyed), `upi_masked` (`in***@okhdfc`).
- `application_events`: request ka saar (symbol, ca_code, bids, amount) aur NSE jawab (status,
  reason codes, bid reference). Reason text `RedactPII` ke baad. Investor values kabhi nahi.
- NSE ki galti (`nse.add.unknown`, `nse.add.rejected`, `nse.fetch.error`, `nse.cancel.*`): column
  `http_status` (NULL = HTTP jawab mila hi nahi) aur payload me `nse_error`, `not_sent`,
  `nse_status`, `nse_reason_code`, `nse_reason`, `response_keys`, `body_kind`, `body`, aur transport
  galti par `transport_type` / `transport_error`. `body` = `eipo.MaskBody`: keys ke naam rehte hain,
  PAN, UPI, naam, DP/BO id, account, token ki values `"****"`, 4000 bytes tak. `nse.fetch.error`
  ek application par wahi galti 10 min me ek baar.
- Logs: application id aur wahi fields. PAN, UPI, token kabhi nahi.

### Cancel (`POST /applications/{id}/cancel`, `CANCEL_ENABLED`, default false)

`CANCEL_ONLY_SIMPLE` (default true): NSE par cancel sirf us application ka jisme ek hi bid ho aur wo cut-off par ho (yahi NSE production par parkha gaya hai). Baaki par 422 `cancel_not_supported`, message "Is application ka cancel abhi app se nahi ho sakta, broker se sampark karein."; NSE ko kuch nahi jaata. Queue wali application par yeh niyam nahi lagta.

**Niyam kaam-chalau hai** (NSE ke asli cancel samples aane tak isiliye band):

1. Sirf apni `submitted` application, us category ke bidding samay me (ipomaster se, IST).
   `nse_timestamp` aur NSE par lagi (`success`) bids zaroori.
2. `investor_enc` khol kar `transactions/add`: wahi application number, `timestamp` = pichhla
   `nse_timestamp`, har lagi bid `activityType: "cancel"` + `bidReferenceNumber` (quantity, price,
   amount wahi). Bhejne se pehle `cancel_requested_at` DB me. **Ek baar**, kabhi dobara nahi.
3. NSE doc ke sample me cancel hui bid jawab me nahi aati. Isliye: jawab `success` aur hamari koi
   bid jawab me `success` (aur `cancel` nahi) na bachi = `cancelled`.
4. NSE ne mana kiya (application `failed` ya bid bachi) = 409 `cancel_rejected`, application waisi
   hi, `cancel_requested_at` hat jaata hai. NSE tak nahi gaya / 4xx = 503 `cancel_not_sent`.
5. Pakka jawab nahi (timeout, 5xx) = 202; `cancel_requested_at` rehta hai. Baad ki har jaanch
   `transactions/fetch` karti hai; hamari koi bid na bache = `cancelled`. Dobara cancel call kuch
   nahi bhejti.

Asli samples aane par pakka karna: cancel request me price/amount chahiye ya nahi (doc ke sample me
nahi hain; hum bhejte hain), aur fetch me cancel hui bid kaise dikhti hai.

### Allotment (`GET /applications/{id}/allotment`)

Sirf apni `submitted` application. `allotment/fetch {symbol, applicationNumber}` (PAN se kabhi nahi),
ek application par 5 min me ek baar; jawab me hamara application number mila to
`allotted_quantity`, `allotment_price`, `allotment_checked_at` save. Nateeja mil gaya (0 bhi) to
pakka, dobara NSE nahi. Na mila = `not_available`, sirf `allotment_checked_at`. Jawab ki baaki rows
(agar hon) na save, na log. Dry run: NSE nahi; nakli nateeja (pehli bid poori, usi bhav par).
Bulk nateeje `cmd/allotment` laata hai.

### `cmd/allotment` (bulk nateeje)

```
cd backend-go
go run ./cmd/allotment --dry-run   # NSE poochho, kuch save nahi (15 min phir bhi gine jaate hain)
go run ./cmd/allotment --yes       # asli run (cron me --yes zaroori)
```

- Config: `DATABASE_APP_URL` (role `ipo_app`) aur `NSE_*` + `EIPO_ENV`. API ke `APPLY_*` nahi chahiye.
- **DB pehle, NSE baad me.** Window: `eipo_job_state.last_to` se ab tak; pehli baar sabse purani
  asli `submitted` application (bina nateeje) ke `created_at` se. Koi aisi application nahi, ya
  pichhla window call 15 min se kam pehle = **NSE ko chhuye bina** exit 0.
- `last_run_at` ek conditional update se "claim" hota hai (do run saath chalen to ek hi NSE tak
  jaata hai), NSE call se **pehle**. Call fail ho ya login fail ho, tab bhi agla run 15 min baad.
- `allotment/{from}/{to}` **ek baar**. Sirf hamari asli `submitted` applications (number + symbol)
  par `allotted_quantity`, `allotment_price`, `allotment_checked_at` + event. Baaki rows (doosre
  channels; `panNumber` kabhi padha hi nahi jaata) na save, na log; sirf ginti.
- 25000 rows (NSE ki seema) aayein to `last_to` aage nahi badhta aur exit 1: window chhota karke
  ya per-application endpoint se baaki dekhna.
- Login se pehle sync jaisi hifazat: target dikhana, "yes" (ya `--yes`), 24 ghante me 2 failed login
  par ruk jaana (`--reset-failures`). Exit: 0 ok / kuch karna nahi, 1 DB/NSE, 2 config/login.

### NSE callbacks (`/eipo/callback/v1/*`, `EIPO_CALLBACK_PASSWORD`)

NSE hamare server ko POST karta hai (JWT nahi; NSE ka apna header):

| Path | Body | Hum kya karte hain |
|---|---|---|
| `appdpstatus` | `symbol, applicationNumber, dpVerStatusFlag (P/S/F), dpVerFailCode, dpVerReason` | `dp_ver_*` update + event |
| `apppaystatus` | `symbol, applicationNumber, upiPaymentStatusFlag, upiAmtBlocked, upiPayReason` | `upi_payment_status`, `upi_amt_blocked`, `upi_pay_reason` + event |
| `notification` | `type (1/2/3), symbol, data.category, timestamp` | sirf event (application se juda nahi) |

- `EIPO_CALLBACK_PASSWORD` (≥ 8 akshar, sirf `APPLY_ENABLED=true` ke saath) set na ho = teeno
  routes 404. Wahi password NSE ko dena hai (member portal par callback URL ke saath).
- Header `Authorization` = `base64(hex(sha256(hex(sha1(password)))))`, server start par ek baar
  banta hai, `subtle.ConstantTimeCompare`. Galat/missing = 401, DB tak nahi pahunchta.
- Body ≤ 64 KB. Application = `applicationNumber` + `symbol`, sirf asli (dry run nahi). Na mile =
  200 `{"status":"failed","reason":"Application no does not exist"}` (NSE doc jaisa) + event.
- Jawab NSE format me (`{"status":"success"}`), apierr envelope nahi. DB error = 503.
- Reason text me PAN jaisi cheez `reasonOf` se mask hoti hai; header ya password kabhi log nahi.
- Abhi tak sirf doc ke samples se bana hai: asli NSE callback aane par events dekh kar pakka karna.

### Abhi baaki

Asli NSE samples se cancel detection aur callbacks pakke karna; modify bids; dusri categories.


## 4. Pre-apply queue (`QUEUE_ENABLED`, default false)

Bidding samay ke bahar ki application poori validation ke baad `queued` hoti hai; API process ka
sender agle bidding din NSE ko bhejta hai. Migration `20261213000000_applications_queue.sql`
(statuses `queued`/`submitting`, `queued_for`, `sent_at`, `fail_code`; ipo_app ko `nse_holidays`
par SELECT) **pehle**, phir `QUEUE_ENABLED=true` wala server.

### Kab queue, kab mana

Bidding din = ipomaster `biddingStartDate..biddingEndDate` ke working days (Sat/Sun nahi, aur
`nse_holidays` me "IPO" segment wali chhutti nahi). Category ka samay `startTime..endTime`,
aakhri din `lastDayEndTime`.

| Abhi (IST) | Nateeja |
|---|---|
| bidding din, window khuli | pehle jaisa: turant NSE |
| bidding shuru hone se pehle (upcoming) | queue, `queued_for` = pehla bidding din |
| bidding din, category start se pehle | queue, aaj |
| bidding din, band hone ke baad, aage bidding din bacha | queue, agla working day |
| chhutti/weekend, aage bidding din bacha | queue, agla working day |
| aakhri din band hone ke baad, ya end date ke baad, ya aage koi working day nahi | 422 `bidding_closed` |

- `nse_holidays` khaali ho ya padh na saken: queue nahi, pehle wala 422 (log me warning).
- IPO ipomaster me na ho (bahut pehle): 422 `not_open_on_nse`; price band jaane bina jaanch nahi ho sakti.
- Queue me: DB row `status = 'queued'`, event `application.queued` (masked, `queued_for` ke saath). NSE call nahi.
  Application number abhi hi banta hai (us waqt ka prefix).
- "Ek user/PAN, ek IPO, ek chalti application" me `queued` aur `submitting` bhi gini jaati hain.

### Sender (`internal/apply/queue.go`)

API process me har minute ek tick, dry run me bhi (tab `DryRunNSE`, NSE ko kuch nahi).

1. `submitting` jo 5 min se atki ho (sender beech me ruka) → `pending`; reconcile NSE se pakka karega.
2. Aaj working day nahi → kuch nahi. Ipomaster ek baar taaza (cache todkar); na mile to tick chhodo.
3. `queued_for <= aaj` wali, purani pehle, `QUEUE_BATCH` ke batch me jab tak queue khaali na ho ya
   `QUEUE_TICK_MAX` na ho jaaye. Ek process me ek hi tick ek waqt me.
4. Har application:
   - Window abhi nahi khuli, ya category start + **1 min** nahi hua → agli tick. Aaj ka din nikal
     gaya (server band tha) → `queued_for` agle working day par. Bidding hi khatam → `failed` `bidding_closed`.
   - **Claim**: `queued → submitting` (`sent_at`), sirf jab row abhi bhi queued ho. Kai API instance
     hon to bhi ek application ek hi baar NSE jaati hai.
   - Investor data decrypt + dobara jaanch, bids taaza ipomaster se dobara jaanch. Koi bid amount,
     sabse bada amount ya category badli → `failed` + `fail_code` (`price_band_changed`,
     `category_changed`, ya validation ka code), event `queue.failed`, NSE nahi.
   - Warna `transactions/add` **ek baar**, Submit jaisa. Jawab pakka na ho → `pending`; reconcile
     (`sent_at` se ginti, created_at se nahi) pakka karta hai; NSE par na mile to 10 min baad `failed`.
5. NSE rate limit: eipo client ka add limiter; sender sequential.
6. Log har tick: `queue sender sent=.. failed=.. waiting=.. swept=.. remaining=..` (koi PAN/UPI/naam nahi).

### Cancel

`queued` → turant `cancelled` (DB, NSE nahi, `CANCEL_ENABLED` ki zaroorat nahi, event
`application.queue_cancelled`). Agar usi pal sender ne claim kar liya → 409 `cannot_cancel`.
`submitting` → 409. NSE par gayi applications ka niyam (`CANCEL_ENABLED`) waisa hi.

### Admin

`GET /api/v1/admin/ipos` me `queued_applications` (asli, dry run nahi).
`verify_access.sql` V18 me `stuck_submitting` 0 hona chahiye.
