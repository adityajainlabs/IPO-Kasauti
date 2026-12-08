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

## 3. Abhi baaki (aage ke commits)

Applications (`/api/v1/applications`), NSE status codes, callbacks, allotment job: apply ke
commits ke saath yahan judenge.
