# IPO Kasauti API (v1)

Flutter app ke liye. App sirf is API se baat karta hai, kabhi seedhe database se nahi.
Saare examples ka data **nakli** hai; shape asli jaisa hai.

- Base URL (local): `http://127.0.0.1:8000`
- Saare versioned routes `/api/v1` ke neeche hain. IPO wale endpoints (`/api/v1/ipos...`) bina
  login ke chalte hain. `/api/v1/me` aur `/api/v1/applications...` ke liye login chahiye (neeche
  "Login" dekhein).
- Poori machine-readable spec: `GET /openapi.json` (aur browser me `/docs`). Production me ye
  dono band rehte hain jab tak server par `DOCS_ENABLED=true` na ho.

## Har response ka dhaancha

Kamyaab (2xx):

```json
{"data": ...}
```

Galti (4xx/5xx):

```json
{
  "error": {
    "code": "not_found",
    "message": "IPO not found.",
    "details": null,
    "request_id": "9f1c2e7a0b3d4c5e8f6a7b8c9d0e1f2a"
  }
}
```

- `code` par logic likhein, `message` par nahi (message badal sakta hai).
- Har response me header `X-Request-ID` aata hai, error body ke `request_id` jaisa hi. Bug report
  me yahi bhejein. App chahe to apna `X-Request-ID` (`A-Z a-z 0-9 . _ -`, 64 tak) bhej sakta hai.

## Login (sirf Google Sign-In, Supabase Auth)

Login **sirf Google** se hota hai, Supabase Auth ke Google provider ke through. Phone OTP aur email
OTP/password band hain. App seedhe Google aur Supabase se login karta hai; hamari API ko sirf
Supabase ka **access token** milta hai. Google ka token ya koi password kabhi hamari API par nahi
aata.

Flutter (`google_sign_in` 7.x + `supabase_flutter` 2.x; app ka asli code `app/lib/auth/supabase_auth.dart`,
dashboard checklist `docs/google-login-setup.md`):

```dart
import 'package:google_sign_in/google_sign_in.dart';
import 'package:supabase_flutter/supabase_flutter.dart';

final supabase = Supabase.instance.client;

Future<void> signInWithGoogle() async {
  // google_sign_in v7: initialize sirf ek baar. serverClientId = Google Cloud ka "Web application"
  // OAuth client id (wahi jo Supabase ke Google provider me hai). iOS par clientId = iOS client id.
  await GoogleSignIn.instance.initialize(serverClientId: webClientId, clientId: iosClientId);
  final account = await GoogleSignIn.instance.authenticate(); // cancel = GoogleSignInException(canceled)
  final idToken = account.authentication.idToken;
  if (idToken == null) throw 'Google ne idToken nahi diya';

  await supabase.auth.signInWithIdToken(provider: OAuthProvider.google, idToken: idToken);
}

// Har protected request me Supabase ka access token (Google ka nahi).
final token = supabase.auth.currentSession!.accessToken;
final r = await http.get(
  Uri.parse('$baseUrl/api/v1/me'),
  headers: {'Authorization': 'Bearer $token'},
);
```

```
Authorization: Bearer <session.accessToken>
```

- Har request se pehle `supabase.auth.currentSession!.accessToken` padhein (token khud store na
  karein). `supabase_flutter` session apne device par rakhta hai aur access token expire hone se
  pehle **khud refresh** karta hai, isliye user app band-chalu karne par bhi login rehta hai.
  `401` aaye to `await supabase.auth.refreshSession()` karke **ek baar** dobara bhejein; phir bhi
  `401` ho to user ko dobara Google login karaayein.
- `403 sign_in_not_allowed`: token sahi hai, par login Google se nahi hua, ya email verified
  nahi hai. Dobara try karne se kuch nahi badlega: `supabase.auth.signOut()` karke Google se login
  karaayein.
- Logout: `await supabase.auth.signOut();` aur `await GoogleSignIn().signOut();`.
- Server aur mobile ki ghadi me 60 second tak ka antar chal jaata hai.
- Token kabhi URL/query me na bhejein, sirf header me.

| HTTP | `code` | Kab |
|---|---|---|
| 401 | `unauthorized` | header nahi, ya token galat/expire/dusre Supabase project ka. Response me `WWW-Authenticate: Bearer` |
| 403 | `sign_in_not_allowed` | token sahi, par Google login nahi, ya email verified nahi |
| 503 | `auth_not_configured` | server par login set nahi (server team ko batayein) |

### `GET /api/v1/me` — login hua user

```bash
curl -s -H "Authorization: Bearer $ACCESS_TOKEN" "http://127.0.0.1:8000/api/v1/me"
```

```json
{"data": {"user_id": "8ccaa7af-909f-44e7-84cb-67cdccb56be6", "email_masked": "a***@gmail.com", "can_apply": false, "is_admin": false}}
```

| Field | Matlab |
|---|---|
| `user_id` | Supabase user id (UUID) |
| `email_masked` | Google account ka email, pehle akshar ke baad chhupa. Poora email API kabhi nahi lautati (app ke paas `supabase.auth.currentUser!.email` hai) |
| `can_apply` | is user ke liye IPO apply chalu hai ya nahi. `false` ho to apply button na dikhaayein |
| `is_admin` | email `ADMIN_EMAILS` me hai: app me Admin screen dikhayein. Asli rok `/admin` endpoints par hai (`docs/admin.md`) |

`Cache-Control: private, no-store` (cache na karein).

**Badlaav:** pehle `phone_masked` aata tha; ab nahi aata. Uski jagah `email_masked` hai.

## Values ke niyam

| Kism | Kaise aata hai | Example |
|---|---|---|
| Tareekh (date) | string `YYYY-MM-DD` | `"2026-12-10"` |
| Samay (timestamp) | ISO 8601, IST offset | `"2026-12-08T16:00:00+05:30"` |
| Paisa / price | JSON number (string nahi), rupaye me | `100.50`, `15000` |
| Ginti (shares, lot) | JSON number (integer) | `148` |
| Value nahi pata | `null` (field hamesha maujood rehta hai) | `"listing_date": null` |
| id | UUID string, lowercase | `"7c9e6679-7425-40de-944b-e07fc1f90ae7"` |

Price ke decimals waise hi aate hain jaise database me hain (`100.50`, `100.5` nahi). Dart me
`num` padhein aur `toDouble()` karein.

`status` ki values: `upcoming` (abhi khula nahi), `open` (bid chal rahi), `closed` (bid band,
allotment/listing baaki), `listed`, `archived` (band hue 30+ din, koi listing date nahi mili).

**`listed` abhi anumaan hai:** asli listing date ka source abhi nahi hai, isliye `listed` tab
lagta hai jab `expected_listing_date` (asli, warna anumaanit: close + 3 working day) aaj ya pehle
ho. Ek baar `listed` hua to hamesha `listed` rehta hai. `archived` sirf un IPOs ka jo close ke
30 din baad bhi bina kisi listing date (asli ya anumaanit) ke hon.

`board`: `mainboard` ya `sme`.

## Caching

200 responses par `Cache-Control` aata hai. App isse zyada der tak data na rakhe:

| Endpoint | Cache-Control |
|---|---|
| `GET /api/v1/ipos` | `public, max-age=60` |
| `GET /api/v1/ipos/{id}` | `public, max-age=60` |
| `GET /api/v1/ipos/{id}/subscription` | `public, max-age=30` |

Errors par `Cache-Control` nahi hota; unhe cache na karein.

---

## 1. `GET /api/v1/ipos` — IPO list

### Query params

| Param | Default | Matlab |
|---|---|---|
| `status` | `open,upcoming,closed` (`q` ke saath: saare) | Ek ya zyada status, comma se (bina space): `status=open,upcoming`. Values: `open`, `upcoming`, `closed`, `listed`, `archived`. |
| `board` | dono | `mainboard` ya `sme`. |
| `limit` | `20` | Ek page me kitne item, 1 se 100. |
| `cursor` | — | Pichhle page ka `next_cursor`. Pehle page par mat bhejein. |
| `q` | — | Search: `company_name` ya `symbol` me, case-insensitive, aage-peeche ke space hata kar 2–50 akshar (`q=gujarat`, `q=gujvic`). `%` aur `_` literal hain. `q` ho aur `status` na diya ho to **saare status** khoje jaate hain (listed/archived bhi). Chhota/lamba `q` = 422 (`loc` `["query","q"]`). |

### Kram (order)

1. Status: `open` pehle, phir `upcoming`, phir `closed`, phir `listed`, phir `archived`.
2. Status ke andar `open_date`:
   - `open` aur `upcoming`: jo pehle khula/khulega woh upar (purani tareekh pehle).
   - `closed`, `listed`, `archived`: sabse taaza upar (nayi tareekh pehle).
3. Ek hi tareekh par `id` se (sirf kram pakka rakhne ke liye).

### Example

```bash
curl -s "http://127.0.0.1:8000/api/v1/ipos?status=open,upcoming&limit=2"
```

```json
{
  "data": {
    "items": [
      {
        "id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
        "company_name": "Saffron Tiles Ltd",
        "symbol": "SAFFTILE",
        "board": "mainboard",
        "status": "open",
        "price_min": 95,
        "price_max": 100.50,
        "lot_size": 148,
        "min_bid_quantity": 148,
        "open_date": "2026-12-07",
        "close_date": "2026-12-09",
        "issue_size_shares": 12500000,
        "min_investment": 14874.00,
        "registrar_name": "KFin Technologies",
        "expected_allotment_date": "2026-12-10",
        "expected_listing_date": "2026-12-14",
        "logo_url": "https://<ref>.supabase.co/storage/v1/object/public/ipo-logos/7c9e6679-7425-40de-944b-e07fc1f90ae7/3f2a9c1b7d4e.png",
        "initials": "ST"
      },
      {
        "id": "a3f1b2c4-1d2e-4f50-8a9b-0c1d2e3f4a5b",
        "company_name": "Neelgiri Agro Foods Ltd",
        "symbol": "NEELAGRO",
        "board": "sme",
        "status": "upcoming",
        "price_min": 76,
        "price_max": 80,
        "lot_size": 1600,
        "min_bid_quantity": 3200,
        "open_date": "2026-12-12",
        "close_date": "2026-12-16",
        "issue_size_shares": 4800000,
        "min_investment": 256000,
        "registrar_name": "MAS Services",
        "expected_allotment_date": "2026-12-17",
        "expected_listing_date": "2026-12-21",
        "logo_url": null,
        "initials": "NA"
      }
    ],
    "next_cursor": "eyJ2IjoxLCJyIjoxLCJrIjoyMDgwMCwiaSI6ImEzZjFi..."
  }
}
```

`min_bid_quantity` = kam se kam kitne shares ki bid lag sakti hai (NSE eIPO se). Mainboard me aam
taur par 1 lot, SME me aksar **2 lot** (upar ke example me lot 1600, min bid 3200). NSE ne na
diya ho to `null`.

`min_investment` = sabse chhoti valid bid ki keemat, upper price par:

`
min_investment = price_max × (min_bid_quantity, ya woh null ho to lot_size)
`

`price_max` `null` ho, ya `min_bid_quantity` aur `lot_size` dono `null` hon, to
`min_investment` bhi `null`. App ise khud na nikaale; yahi value dikhaaye.

`logo_url` = company ka logo (PNG, JPG, WebP ya SVG, 500 KB tak), hamare Storage par. Admin ne logo na
chadhaya ho to `null`; tab app `initials` dikhaye. Logo badle to URL bhi badalta hai, isliye URL ko
jitna chahe cache karein. SVG bhi aa sakta hai: app me SVG na dikhe to bhi `initials` par aa jaayein.

`initials` = `company_name` ke 1-2 bade akshar ("Saffron Tiles Ltd" → `ST`; ek hi shabd ho to uske pehle
do, jaise "Zomato Limited" → `ZO`). Aakhir ke Limited / Ltd / Private / Pvt nahi gine jaate. Hamesha
bhara aata hai. `/ipos`, `/ipos/{id}` aur `/calendar` ke har event me dono field hain.

### Agla page kaise laayein

```
cursor = null
do {
  GET /api/v1/ipos?status=open,upcoming&limit=20[&cursor=<cursor>]
  items dikhao
  cursor = data.next_cursor
} while (cursor != null)
```

- `next_cursor` ek band (opaque) string hai: use padhne ya badalne ki koshish na karein, bas URL
  me waise hi wapas bhejein (URL-encode karke).
- `next_cursor` usi `status`, `board` aur `q` ke saath chalta hai jisse woh bana tha. Filter badle to
  pehle page se shuru karein (cursor ke bina); purana cursor bhejne par 422 milega.
- `limit` pages ke beech badal sakta hai.
- Aakhri page par `next_cursor: null`. Khaali nateeja: `{"data":{"items":[],"next_cursor":null}}`.

---

## 2. `GET /api/v1/ipos/{id}` — ek IPO ki poori jaankari

`id` UUID hona chahiye (`8-4-4-4-12` hex). Galat id par 422, na mile to 404.

```bash
curl -s "http://127.0.0.1:8000/api/v1/ipos/7c9e6679-7425-40de-944b-e07fc1f90ae7"
```

```json
{
  "data": {
    "id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
    "company_name": "Saffron Tiles Ltd",
    "symbol": "SAFFTILE",
    "isin": "INE0ABC01012",
    "board": "mainboard",
    "issue_type": "ipo",
    "status": "open",
    "price_min": 95,
    "price_max": 100.50,
    "issue_price": null,
    "face_value": 10,
    "lot_size": 148,
    "min_bid_quantity": 148,
    "issue_size_shares": 12500000,
    "fresh_issue_shares": 10000000,
    "ofs_shares": 2500000,
    "fresh_issue_amount": null,
    "ofs_amount": null,
    "pricing_method": "Book Building",
    "open_date": "2026-12-07",
    "close_date": "2026-12-09",
    "allotment_date": "2026-12-10",
    "listing_date": null,
    "registrar": "KARVY",
    "lead_managers": "Example Capital Ltd",
    "rhp_url": "https://example.com/rhp/safftile.pdf",
    "updated_at": "2026-12-08T11:45:00+05:30",
    "min_investment": 14874.00,
    "registrar_name": "KFin Technologies",
    "expected_allotment_date": "2026-12-10",
    "expected_listing_date": "2026-12-14",
    "logo_url": "https://<ref>.supabase.co/storage/v1/object/public/ipo-logos/7c9e6679-7425-40de-944b-e07fc1f90ae7/3f2a9c1b7d4e.png",
    "initials": "ST"
  }
}
```

| Field | Matlab |
|---|---|
| `issue_type` | `ipo`, `fpo` ya `unknown` |
| `registrar` / `registrar_name` | `registrar` = NSE ka chhota code (`KARVY`); `registrar_name` = poora naam (`KFin Technologies`). Hamare paas mapping na ho to `registrar_name` me code hi aata hai; registrar pata na ho to dono `null`. App `registrar_name` dikhaaye. List me bhi `registrar_name` aata hai. |
| `min_bid_quantity` / `min_investment` | list wale jaise (upar dekhein) |
| `issue_price` | final price (allotment ke baad); tab tak `null` |
| `allotment_date` / `listing_date` | asli tareekh, jab humare paas ho; warna `null` |
| `expected_allotment_date` / `expected_listing_date` | **Anumaan** (list me bhi aata hai): asli tareekh ho to wahi, warna SEBI T+3 ke hisaab se close ke baad 1 / 3 working day (Sat/Sun aur NSE ki IPO chhuttiyan chhod kar). Close date na ho ya NSE holidays abhi na aaye hon to `null`. App ise "anumaanit" likh kar dikhaaye. |

| `fresh_issue_shares` / `ofs_shares` | naye shares / Offer For Sale shares |
| `fresh_issue_amount` / `ofs_amount` | rupaye me, jab NSE shares ki jagah amount de |
| `updated_at` | humare paas ye record aakhri baar kab badla |

---

## 3. `GET /api/v1/ipos/{id}/subscription` — category-wise demand

NSE ka sabse taaza category / sub-category wise data: kitne shares ke liye bid aayi (`quantity`)
aur kitni bids (`bid_count`).

```bash
curl -s "http://127.0.0.1:8000/api/v1/ipos/7c9e6679-7425-40de-944b-e07fc1f90ae7/subscription"
```

```json
{
  "data": {
    "ipo_id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
    "captured_at": "2026-12-08T16:00:00+05:30",
    "categories": [
      {"category": "QIB", "sub_category": null, "quantity": 1250000, "bid_count": 34, "captured_at": "2026-12-08T16:00:00+05:30"},
      {"category": "RETAIL", "sub_category": "IND", "quantity": 5480000, "bid_count": 41200, "captured_at": "2026-12-08T16:00:00+05:30"}
    ]
  }
}
```

- `categories` category, phir sub_category ke kram me. `sub_category` na ho to `null`.
- Upar wala `captured_at` = categories me sabse naya samay ("last updated" dikhane ke liye).
- **IPO hai par abhi data nahi** (jaise upcoming IPO): `200` aur khaali list. App "abhi data
  nahi" dikhaye:

```json
{"data": {"ipo_id": "a3f1b2c4-1d2e-4f50-8a9b-0c1d2e3f4a5b", "captured_at": null, "categories": []}}
```

- **IPO hi nahi mila**: `404 not_found`. Galat id: `422`.

---

## 3b. `GET /api/v1/calendar` — din-wise IPO calendar

Login nahi chahiye. Har din ke IPO events: `open`, `close`, `expected_allotment`,
`expected_listing`.

| Param | Default | Matlab |
|---|---|---|
| `from` | aaj (IST), ya `to` − 30 din | Pehla din, `YYYY-MM-DD` |
| `to` | `from` + 30 din | Aakhri din (shaamil), `YYYY-MM-DD` |

- `from` se `to` tak (dono din shaamil) **zyada se zyada 62 din**. Zyada, ulti range (`to` <
  `from`) ya galat tareekh (`2026-02-30`) = 422 (`loc` `["query","from"]` ya `["query","to"]`).
- Sirf wahi din aate hain jinme koi event ho (`days` kabhi `null` nahi; kuch na ho to `[]`).
- Din ke andar kram: `open`, `close`, `expected_allotment`, `expected_listing`, phir `symbol`.
- `expected_*` IPO detail wale `expected_allotment_date` / `expected_listing_date` se aate hain:
  asli tareekh ho to wahi, warna **anumaan** (close + 1 / 3 working day). App inhe "anumaanit"
  dikhaaye.
- Cache: `public, max-age=60`.

```bash
curl -s "http://127.0.0.1:8000/api/v1/calendar?from=2026-12-07&to=2026-12-14"
```

```json
{
  "data": {
    "from": "2026-12-07",
    "to": "2026-12-14",
    "days": [
      {
        "date": "2026-12-09",
        "events": [
          {"event": "close", "ipo_id": "7c9e6679-7425-40de-944b-e07fc1f90ae7", "symbol": "SAFFTILE", "company_name": "Saffron Tiles Ltd", "board": "mainboard"}
        ]
      },
      {
        "date": "2026-12-10",
        "events": [
          {"event": "expected_allotment", "ipo_id": "7c9e6679-7425-40de-944b-e07fc1f90ae7", "symbol": "SAFFTILE", "company_name": "Saffron Tiles Ltd", "board": "mainboard"}
        ]
      },
      {
        "date": "2026-12-12",
        "events": [
          {"event": "open", "ipo_id": "a3f1b2c4-1d2e-4f50-8a9b-0c1d2e3f4a5b", "symbol": "NEELAGRO", "company_name": "Neelgiri Agro Foods Ltd", "board": "sme"}
        ]
      },
      {
        "date": "2026-12-14",
        "events": [
          {"event": "expected_listing", "ipo_id": "7c9e6679-7425-40de-944b-e07fc1f90ae7", "symbol": "SAFFTILE", "company_name": "Saffron Tiles Ltd", "board": "mainboard"}
        ]
      }
    ]
  }
}
```

---

## 4. Applications (IPO apply, login zaroori)


Sab par `Authorization: Bearer <accessToken>`. Pehle `GET /api/v1/me` dekhein: `can_apply: false` ho
to apply ka button na dikhaayein (server 403 `apply_disabled` dega). `dry_run: true` wali
application NSE ko nahi gayi (testing); app me "TEST" jaisa saaf likhein.

### `POST /api/v1/applications` — apply

Header `Idempotency-Key`: har naye apply par nayi random value (8-64 akshar `A-Z a-z 0-9 _ -`,
jaise UUID). Network toot jaaye to **usi key** aur usi body se dobara bhejein: naya order nahi
banta, wahi application milti hai (`200`, header `Idempotent-Replayed: true`). Key ko apply screen
par ek baar banayein, har tap par nahi.

```json
{
  "ipo_id": "0f6c1d0e-3b0a-4b8e-9a3f-2c7d9e1f4a55",
  "bids": [
    {"quantity": 98, "at_cut_off": true},
    {"quantity": 196, "at_cut_off": false, "price": 150}
  ],
  "investor": {
    "pan": "ABCPE1234F",
    "depository": "NSDL",
    "dp_id": "IN301234",
    "client_ben_id": "12345678",
    "upi": "name@okhdfc",
    "client_name": "Asha Verma"
  }
}
```

- `bids`: 1 se 3. Cut-off par `price` mat bhejein. Price rupee me, 2 decimal tak.
- CDSL: `"depository": "CDSL"`, `client_ben_id` 16 ank, `dp_id` mat bhejein.
- Category server tay karta hai: sabse badi bid ka amount jis band me aaye (2 lakh tak RETAIL,
  SME me INDIV, upar NIB). Jawab ke `ca_code` me.

Jawab (`201` = NSE ne jawab de diya, `202` = abhi pakka nahi, ya queue me; neeche "Pre-apply"):

```json
{
  "data": {
    "id": "6b0e2f43-9a51-4c1e-8f1d-0b9c1a2d3e4f",
    "application_number": "KAS0000000000042",
    "ipo_id": "0f6c1d0e-3b0a-4b8e-9a3f-2c7d9e1f4a55",
    "symbol": "GUJVICTORY",
    "status": "submitted",
    "dry_run": false,
    "category": "IND",
    "ca_code": "RETAIL",
    "amount": 29400,
    "pan_masked": "XXXXXX234F",
    "upi_masked": "na***@okhdfc",
    "upi": null,
    "nse": {
      "status": "success", "reason_code": 0, "reason": null,
      "dp_verification": "pending", "dp_ver_fail_code": null, "dp_ver_reason": null,
      "upi_payment_status": null, "upi_amount_blocked": null, "payment_state": "mandate_pending",
      "checked_at": "2026-12-09T05:30:02Z"
    },
    "bids": [
      {"bid_no": 1, "quantity": 98, "at_cut_off": true, "price": null, "amount": 14896,
       "bid_reference_number": "2026120900000011", "status": "success", "reason_code": null, "reason": null},
      {"bid_no": 2, "quantity": 196, "at_cut_off": false, "price": 150, "amount": 29400,
       "bid_reference_number": "2026120900000012", "status": "success", "reason_code": null, "reason": null}
    ],
    "created_at": "2026-12-09T05:30:00Z",
    "updated_at": "2026-12-09T05:30:02Z"
  }
}
```

| `status` | Matlab | App kya kare |
|---|---|---|
| `queued` | bidding abhi band hai; server ne poori jaanch karke application rakh li, **NSE ko abhi nahi gayi** | `message` dikhaayein ("Bidding khulne par bheja jaayega; UPI mandate tab aayega") aur `queued_for` din. Mandate us din aayega, abhi nahi |
| `submitting` | bidding khulte hi server NSE ko bhej raha hai (kuch second) | "Bheja ja raha hai"; thodi der baad `GET` |
| `submitted` | NSE ne application le li | `nse.payment_state` dekhein: `mandate_pending` = "UPI app me mandate approve karein"; `blocked` = "Applied" (paisa block, `nse.upi_amount_blocked`); `failed` = "Payment failed"; `released` = block chhoot gaya. Server ise khud taaza karta hai (GET par NSE fetch nahi) |
| `pending` | NSE ka pakka jawab nahi aaya | "Pakka ho raha hai" + thodi der baad `GET /applications/{id}`; **dobara apply mat karayein** |
| `failed` | NSE ne nahi li / NSE tak nahi gayi / queue se bhejne se pehle jaanch fail (`fail_code`) | `nse.reason` ya `fail_code` dikhaayein; naye `Idempotency-Key` se dobara apply ho sakta hai |
| `cancelled` | user ne cancel kiya, NSE ne maana | "Cancelled" dikhaayein; naya apply ho sakta hai |

`bid_reference_number` string hai (16 ank, JS number me na toote). PAN jawab me kabhi poora nahi.
`upi`: poora UPI ID sirf `GET /applications/{id}` me (apni application); list, apply aur cancel ke jawab
me `null` (wahan `upi_masked` dikhaayein). Log aur events me UPI hamesha masked.

Har application me teen aur fields: `queued_for` (`"2026-12-09"` ya `null`), `message` (sirf
`queued` par) aur `fail_code` (`null`, ya queue se bhejne se pehle ki galti).

### Pre-apply (queue): bidding samay ke bahar

Server par `QUEUE_ENABLED` chalu ho to bidding band hone par bhi apply ho sakta hai:
- IPO abhi khula nahi (upcoming, par NSE ipomaster me aa chuka),
- aaj bidding ka din hai par samay se pehle (10:00 se pehle) ya band hone ke baad (17:00 ke baad), aur aage bidding din bacha hai,
- aaj chhutti/weekend hai aur aage bidding din bacha hai.

Saari jaanch abhi hi hoti hai (lot, price band, amount, PAN, UPI). Sab theek ho to jawab **`202`**:

```json
{"data": {"id": "...", "application_number": "KAS0000000000043", "status": "queued",
  "queued_for": "2026-12-09", "message": "Bidding khulne par bheja jaayega; UPI mandate tab aayega",
  "fail_code": null, "nse": {"status": null, "...": "..."}, "bids": [{"bid_reference_number": null, "...": "..."}]}}
```

App kya dikhaaye: "Application save ho gayi. `queued_for` ko bidding khulte hi (10:01 ke baad) NSE
ko bheji jaayegi; **UPI mandate tab aayega**, aaj nahi." Phir us din `GET /applications/{id}` se
`submitted` / `failed` dekhein (push abhi nahi hai).

- Queue me rehte hue bhi "ek PAN, ek IPO me ek chalti application" ka niyam lagta hai: usi PAN se dobara apply = `409 application_exists`.
- Bhejne se pehle server NSE se IPO ki taaza jaankari dobara jaanchta hai. Price band ya cut-off price
  badla (amount badal jaata), ya category badli, to application `failed` hoti hai, `fail_code`
  `price_band_changed` / `category_changed` / `bidding_closed` / `ipo_not_on_nse`. NSE ko kuch nahi jaata;
  user naye amount se dobara apply kar sakta hai.
- Cancel: `queued` application turant cancel hoti hai (NSE ko kuch nahi jaata, `cancel_disabled` lagu nahi). `submitting` par `409 cannot_cancel`; minute bhar baad dobara.
- Kab mana (422, queue nahi): aakhri bidding din ka samay nikal gaya ya IPO band ho gaya
  (`bidding_closed`); IPO NSE ipomaster me hi nahi (`not_open_on_nse`). Queue band ho to pehle jaisa
  `bidding_not_started` / `outside_bidding_hours`.

### `GET /api/v1/applications` — meri applications

Aakhri 50, nayi pehle. Har item upar jaisa.

### `GET /api/v1/applications/{id}` — ek application

`pending`/`submitted` par server NSE se taaza haal le aata hai (30 s me ek baar). Doosre user ki
application = 404.

### `POST /api/v1/applications/{id}/cancel` — poori application cancel

`queued` application (NSE ko nahi gayi) hamesha turant cancel hoti hai: `200`, `status: "cancelled"`,
NSE ko kuch nahi jaata. Baaki ke liye abhi server par band hai (`403 cancel_disabled`): NSE ke asli
jawab dekh kar chalu hoga. Body nahi. Sirf `submitted` application, aur sirf us IPO ki bidding ke samay. Saari bids ek saath cancel
hoti hain; UPI block NSE/bank chhodta hai (`upi_payment_status` 110).

| HTTP | Matlab |
|---|---|
| 200 | `status: "cancelled"` (pehle se cancelled ho to bhi 200, dobara kuch nahi bhejta) |
| 202 | NSE ka pakka jawab nahi; `cancel_requested_at` set. Thodi der baad `GET /applications/{id}` (ya yahi call): dobara bhejti nahi, sirf haal dekhti hai |
| 403 | `cancel_disabled` |
| 409 | `cannot_cancel` (submitted nahi / NSE par bid nahi / `submitting`: abhi NSE ko bheji ja rahi hai) ya `cancel_rejected` (NSE ne mana kiya; `message` me wajah) |
| 422 | `validation_error`, `details[0].code`: `bidding_closed`, `outside_bidding_hours` ... |
| 503 | `cancel_not_sent`: NSE tak nahi pahuncha, dobara try kar sakte hain |

### `GET /api/v1/applications/{id}/allotment` — allotment ka nateeja

Sirf `submitted` application (baaki par 409 `no_allotment`). Server NSE se poochhta hai (ek
application par 5 min me ek baar) aur nateeja save karta hai; nateeja mil jaane ke baad dobara NSE
nahi jaata. Har application ke jawab me bhi yahi `allotment` object hota hai (saved haal).

```json
{"data": {"status": "allotted", "allotted_quantity": 98, "price": 152, "amount": 14896,
          "checked_at": "2026-12-12T12:00:00Z", "dry_run": false}}
```

| `status` | Matlab |
|---|---|
| `allotted` | `allotted_quantity` shares mile |
| `not_allotted` | nateeja aaya, shares nahi mile (UPI block chhoot jaata hai) |
| `not_available` | NSE ke paas abhi nateeja nahi (allotment date ke baad dobara dekhein) |

503 `service_unavailable` = NSE abhi jawab nahi de raha. `dry_run: true` = nakli nateeja (pehli bid
poori allot), NSE ko nahi poocha.

### Apply ke error

| HTTP | `code` | Kab |
|---|---|---|
| 403 | `apply_disabled` | is account ke liye apply band |
| 409 | `application_exists` | is IPO me is PAN ki application pehle se chal rahi hai (ek account kai PAN se apply kar sakta hai) |
| 422 | `validation_error` | galat field; `details`: `[{"field": "bids[0].price", "code": "outside_price_band"}]` |
| 422 | `idempotency_key_reused` | wahi key, alag body |
| 429 | `rate_limited` | ek ghante me 60 se zyada koshish |
| 503 | `service_unavailable` | NSE ka IPO data abhi nahi mila; thodi der baad |
| 500 | `application_number_unavailable` | is IPO ka application number nahi ban saka (prefix galat ya 16 akshar se lamba). NSE ko kuch nahi gaya; server team ko batayein |

`validation_error` ke `code`: `invalid_pan`, `pan_not_individual`, `invalid_depository`,
`invalid_dp_id`, `not_allowed_for_cdsl`, `invalid_client_ben_id`, `invalid_upi`,
`invalid_client_name`, `unknown_ipo`, `not_open_on_nse`, `issue_type_not_supported`,
`bidding_not_started`, `bidding_closed`, `outside_bidding_hours`, `one_to_three_bids`,
`must_be_positive`, `below_min_bid_quantity`, `not_multiple_of_lot`, `invalid_price`,
`outside_price_band`, `not_on_tick`, `not_allowed_with_cut_off`, `cut_off_not_allowed`,
`duplicate_bid`, `amount_outside_category_bands`, `above_upi_limit`, `above_apply_max_amount`,
`above_max_quantity`, `discount_not_supported`, `ipo_master_incomplete`, `invalid_idempotency_key`.

## 5. Admin (`/api/v1/admin/...`)

Flutter app ke liye nahi: sirf `ADMIN_EMAILS` wale accounts. IPO-wise application number prefix
aur audit log. Poori jaankari: [admin.md](admin.md).

## Error codes

| HTTP | `code` | Kab | App kya kare |
|---|---|---|---|
| 422 | `validation_error` | galat query param / id / cursor | request theek karein; `details` me `loc` batata hai kaunsa (jaise `["query","status[1]"]`, `["path","id"]`, `["query","cursor"]`) |
| 401 | `unauthorized` | login wale endpoint par token nahi / galat / expire | `refreshSession()` ke baad ek baar dobara; phir login screen |
| 404 | `not_found` | IPO nahi mila, ya galat URL | "IPO nahi mila" dikhaayein |
| 405 | `method_not_allowed` | GET ke alawa koi method | — |
| 503 | `database_unavailable` | database abhi jawab nahi de raha (timeout/down) | thodi der baad dobara (retry with backoff) |
| 503 | `database_not_configured` | server ka database set nahi | server team ko batayein |
| 503 | `auth_not_configured` | server par login (Supabase) set nahi | server team ko batayein |
| 403/409/429 | apply ke codes | `POST /applications` | section 4 dekhein |
| 403 | `admin_only` | `/api/v1/admin/...` par admin nahi | — (Flutter app ke liye nahi; [admin.md](admin.md)) |
| 500 | `internal_error` | server ki galti | `request_id` ke saath report karein |

422 ka example (submitted value kabhi wapas nahi bheji jaati):

```json
{
  "error": {
    "code": "validation_error",
    "message": "The request is invalid.",
    "details": [
      {"loc": ["query", "status[0]"], "message": "expected value to be one of \"open, upcoming, closed, listed, archived\"", "type": "value_error"}
    ],
    "request_id": "0a1b2c3d4e5f60718293a4b5c6d7e8f9"
  }
}
```

## Health (app ke liye nahi, server monitoring ke liye)

- `GET /health` — process zinda hai: `{"data":{"status":"ok"}}`
- `GET /health/ready` — database jawab de raha hai aur API ka role `ipo_public` padh sakta hai:
  `{"data":{"status":"ready","checks":{"database":"ok","ipo_public":"ok"}}}`. Warna `503` aur
  `details.checks` me kaunsa check fail hua (`database_unavailable`, `ipo_public_unreadable`,
  `not_checked` ...).
