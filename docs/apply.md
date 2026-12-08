# IPO apply: server ki taraf ka flow

Ye document server team ke liye hai (Flutter ke liye `api.md`). Phase 4 ke hisse jaise-jaise
banenge, yahan judte jaayenge. Abhi: login aur OTP SMS.

## 1. Login: Supabase Auth (phone OTP) + MSG91

```
App --signInWithOtp(+91...)--> Supabase Auth --"Send SMS" hook--> hamari API /hooks/supabase/send-sms --> MSG91 --> SMS
App --verifyOTP--> Supabase Auth --> session (access token)
App --Authorization: Bearer <access token>--> hamari API /api/v1/me, /api/v1/applications...
```

- OTP Supabase banata aur jaanchta hai. Hamara server sirf SMS bhejta hai, OTP kahin save nahi
  karta.
- API sirf Supabase ke **asymmetric** JWT signing keys (RS256 / ES256) maanti hai, JWKS
  (`https://<ref>.supabase.co/auth/v1/.well-known/jwks.json`) se. Supabase dashboard me
  "JWT Signing Keys" chalu karni hongi; purane HS256 (shared secret) tokens 401 paate hain.
- Token ki jaanch: `iss` = `https://<ref>.supabase.co/auth/v1`, `aud` = `authenticated`, `exp`,
  `iat`, `sub` (khaali nahi), `role` = `authenticated`, `is_anonymous` true nahi. 60 second skew.
- JWKS keys response ke `Cache-Control: max-age` tak cache (1 min se 24 ghante); anjaan `kid` par
  minute me zyada se zyada ek refresh.
- `phone` claim Supabase aksar bina `+` ke deta hai (`919876543210`); server use E.164
  (`+919876543210`) me badalta hai. `APPLY_ALLOWED_PHONES` bhi isi tarah milaaya jaayega.

### Settings

| Variable | Value |
|---|---|
| `AUTH_JWKS_URL` | `https://<ref>.supabase.co/auth/v1/.well-known/jwks.json` |
| `AUTH_ISSUER` | `https://<ref>.supabase.co/auth/v1` |
| `AUTH_AUDIENCE` | `authenticated` |
| `SUPABASE_SMS_HOOK_SECRET` | Supabase hook ka secret, `v1,whsec_<base64>` (rotation: `a\|b`) |
| `MSG91_AUTH_KEY` | MSG91 auth key |
| `MSG91_TEMPLATE_ID` | MSG91 OTP template id (DLT approved, text me `##OTP##`) |
| `SMS_HOOK_MAX_PER_HOUR` | saare numbers ke kul OTP SMS / ghanta (default 300) |

Auth ke teeno, aur hook ke teeno, saath set hon ya koi nahi. Auth band = `/api/v1/me` 503
`auth_not_configured`; hook band = `/hooks/supabase/send-sms` 404.

### Supabase dashboard

1. Authentication > Sign In / Providers > Phone chalu. SMS provider koi bhi chuno (hook usse
   pehle chalta hai).
2. Authentication > Hooks > **Send SMS hook** > HTTPS, URL
   `https://<api-host>/hooks/supabase/send-sms`. "Generate secret" se bana secret
   `SUPABASE_SMS_HOOK_SECRET` me.
3. Authentication > Rate Limits: SMS ki seema aur **captcha** chalu rakhein (IP ki seema wahi lagti
   hai, neeche dekhein).

## 2. `POST /hooks/supabase/send-sms`

Supabase Auth ka "Send SMS" HTTP hook. JWT nahi; Standard Webhooks signature se pehchaan.

**Request** (Supabase se): body `{"user": {..., "phone": "..."}, "sms": {"otp": "123456"}}`,
headers `webhook-id`, `webhook-timestamp`, `webhook-signature`.

**Signature:** `base64(HMAC-SHA256(key, "<webhook-id>.<webhook-timestamp>.<raw body>"))`, key =
secret ke `whsec_` ke baad wale base64 ka decode. Header `v1,<sig>` (kai ho to space se alag; ek
bhi mile to theek). Constant-time compare. Timestamp ±5 minute se bahar, ya signature galat/na ho
= **401**, MSG91 ko kuch nahi jaata.

**Kram:**

1. Signature (401).
2. Body: `sms.otp` 4–10 ank, `user.phone` sirf +91 aur 6–9 se shuru 10 ank (`+91...` ya `91...`);
   warna **400** "Only Indian (+91) mobile numbers are supported."
3. Wahi `webhook-id` 10 min me pehle kamyaab ho chuka: 200, SMS dobara nahi.
4. Seema (har koshish gini jaati hai, MSG91 fail ho tab bhi):
   - ek phone: **10 min me 3**, **24 ghante me 10**;
   - saare phone mila kar: `SMS_HOOK_MAX_PER_HOUR` / ghanta.
   Seema par **429**.
5. MSG91 Send OTP v5: `POST https://control.msg91.com/api/v5/otp?template_id=..&mobile=91XXXXXXXXXX&otp=..`,
   header `authkey`, 4s timeout. MSG91 galti HTTP 200 par bhi bhejta hai, isliye body ka
   `"type":"success"` zaroori. Fail = **500**.
6. Kamyaab = **200** `{}`.

**Error body** (Supabase ka format, `Content-Type: application/json`):

```json
{"error": {"http_code": 429, "message": "Too many OTP requests for this number. Please try again after 10 minutes."}}
```

`retry-after` header kabhi nahi bhejte, taaki Supabase khud dobara na bheje (SMS do baar na jaaye).

**IP ki seema:** hook ko Supabase ka server bulata hai aur payload me user ka IP nahi hota, isliye
hook har-IP seema nahi laga sakta. IP ki seema aur bot se bachav Supabase ki apni SMS rate limit
aur captcha se; hook me kul ghante ki chhat (`SMS_HOOK_MAX_PER_HOUR`) kharche ko bandh kar rakhti
hai.

**Logs:** sirf `phone_last4`, nateeja aur MSG91 galti ki kism (HTTP status, `type`). OTP, poora
number, auth key, secret, aur MSG91 ka URL (usme OTP hota hai) kabhi nahi.

**Seemayein memory me hain:** ek API process ke liye sahi. Kai instances chalein to har instance
ki alag ginti hogi (tab DB ya Redis me le jaana hoga).

## 3. Applications (`/api/v1/applications`)

### Switches

| Variable | Default | Matlab |
|---|---|---|
| `APPLY_ENABLED` | `false` | band = har applications endpoint 403 `apply_disabled`, `/me` me `can_apply: false` |
| `APPLY_DRY_RUN` | `true` | NSE ko **koi** call nahi. ipomaster `APPLY_IPOMASTER_FILE` se, `transactions/add` ka jawab nakli ("DRY RUN"), rows `dry_run = true`. `false` par hi `NSE_*` padhe jaate hain |
| `APPLY_ALLOWED_PHONES` | khaali | sirf in E.164 numbers ko apply; `*` = sab (staging/production me asli orders ke saath mana) |
| `APPLY_MAX_AMOUNT` | — | rupee, 1 se 500000; sabse badi bid par |
| `APPLICATION_NUMBER_PREFIX` | — | `[A-Z]{1,4}`; number = prefix + sequence, kul 16 (`KAS0000000000042`) |
| `APP_ENCRYPTION_KEY` | — | base64 32 byte. HKDF se do keys: AES-256-GCM (investor data) aur HMAC (PAN, request). Kabhi badalna mat |
| `DATABASE_APP_URL` | — | role `ipo_app` |
| `AUTH_DEV_TOKEN`, `AUTH_DEV_PHONE` | — | sirf `APP_ENV=development`: Supabase ke bina ek dev user |

Live mode (`APPLY_DRY_RUN=false`): eIPO client API ke saath banta hai par login pehli zaroorat par;
ghante me max 6 login; har login se pehle `.eipo_login_failures` (24 ghante me 2 failed = band).

### `POST /api/v1/applications` ka kram

1. Login + switch + allowlist (403). Header `Idempotency-Key` (8-64 `[A-Za-z0-9_-]`).
2. Wahi key pehle aa chuki: body same = wahi application (200, `Idempotent-Replayed: true`, naya
   order nahi, window band ho to bhi); body alag = 422 `idempotency_key_reused`.
3. Per user 10 nayi koshish ghante me (429; process ke andar, ek instance ke liye).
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
     `lastDayEndTime` (SME me 16:00).
5. DB me `pending` row (investor data encrypted, `pan_hmac`, bids, `application.created` event),
   **commit**. Ek user ya ek PAN ki ek IPO me pehle se chalti application = 409 `application_exists`
   (dry run rows nahi gini jaati).
6. NSE `transactions/add` **ek baar** (15 s). App ka connection toot jaaye to bhi nateeja save hota hai.

| NSE ka nateeja | Row | HTTP |
|---|---|---|
| application success, saari bids success | `submitted` | 201 |
| application failed, koi bid success nahi | `failed` | 201 |
| adhura (kuch bids success, kuch failed) | `pending` | 202 |
| request NSE tak nahi gayi, ya NSE ne 4xx diya | `failed` | 201 |
| timeout, 5xx, 401, samajh na aaya jawab | `pending` (dobara add **kabhi nahi**) | 202 |

### Pending kaise pakka hota hai

`GET /api/v1/applications/{id}` par, agar row `pending` ya `submitted` hai (dry run nahi) aur
pichhli jaanch 30 s se purani hai, to `transactions/fetch`. Mila = NSE ke jawab se update
(`submitted` wapas nahi girta, sirf DP/UPI flags badalte hain).

**`failed` sirf saaf "No Records Found" par:** `pending` application 10 min se purani ho aur
`transactions/fetch` saaf `{"status":"failed","reason":"No Records Found"}` de (client ise
`eipo.ErrNoRecords` banata hai), tabhi `failed` ("NSE par application nahi mili"); tab user dobara
apply kar sakta hai. Baaki sab me application **`pending` hi rehti hai** aur agli baar phir dekhi
jaati hai: network, timeout, 5xx, 429, login/auth error, samajh na aane wala jawab, aur "success"
jawab jisme hamara number na ho (event `nse.fetch.missing`).

**Background reconcile (API process):** live NSE ke saath (`APPLY_ENABLED=true`,
`APPLY_DRY_RUN=false`) server ek loop chalata hai:

- har **2 min** (pehla tick start ke 2 min baad);
- sirf pichhle **15 min** me bani, asli (dry run nahi) `pending` applications, saare users ki;
  purani pehle, ek tick me **zyada se zyada 50**; tick ka timeout 90 s;
- har ek par wahi jaanch jo GET me hai (30 s throttle, upar wala `failed` niyam). Fetch NSE limit
  (25/s) ke andar client ke limiter se;
- log me sirf ginti (`checked`, `settled`) aur `error_type`; koi PAN/UPI nahi;
- shutdown par `App.Close` pehle loop band karta hai aur uske khatam hone ka intezaar karta hai
  (beech ka fetch ruk jaata hai, application `pending` rehti hai), phir DB aur NSE session.

Dry run me ya apply band ho to loop chalta hi nahi. 15 min se purani `pending` sirf user ke GET
par dekhi jaati hai.


### Kya kahan jaata hai

- `investor_enc`: PAN, depository, DP id, BO id, UPI, naam (AES-256-GCM, AAD = application id).
- saaf: `pan_last4`, `pan_hmac` (keyed), `upi_masked` (`in***@okhdfc`).
- `application_events`: request ka saar (symbol, ca_code, bids, amount) aur NSE jawab (status,
  reason codes, bid reference). Reason text `RedactPII` ke baad. Investor values kabhi nahi.
- Logs: application id aur error type. PAN, UPI, token kabhi nahi.

### Cancel (`POST /applications/{id}/cancel`, `CANCEL_ENABLED`, default false)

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
