# NSE eIPO APIs

Do NSE documents (repo me commit nahi hote, `.gitignore` dekho):

| Doc | Server | Login | Hamare kaam ki calls |
|---|---|---|---|
| EIPO-WEB API v1.20.7 | `eipo.nseindia.com/eipo` (UAT: `uat-ipo.nseindia.com/eipo`) | `POST /v1/login` -> token, header `Access-Token` | `ipomaster`, `holidaymaster`, `allotment/fetch` |
| EIPO Query API v1.0.3.1 | wahi base URL, `/mktdata/v1/...` | `Authorization: Basic base64(member^login:password)` | `demand/{symbol}`, `catwise/{symbol}` |

Sirf v1 (Basic Security) use hota hai. Bid wali calls me se sirf `transactions/add`,
`transactions/fetch` aur cancel (apply ke liye, `docs/apply.md`) hain; `eforms/*`, `ncb/*`,
`sgb/*`, `tender/*` jaan-boojh kar nahi.

## Code kahan hai (Go)

Pehle ka Python client (`scrapers/ipo_scrapers/eipo_client.py`, `sync_ipos.py`, `eipo_probe.py`)
hata diya gaya hai. Ab sab `backend-go` me:

* `internal/eipo`: login, token (idle par expire hone par ek re-login), logout, heartbeat,
  har call type ka apna rate limit (`limiter.go`), query server ka Basic auth, `ipomaster`,
  `holidaymaster`, `demand` / `catwise`, `transactions/*`, `allotment/fetch`. Galat login kabhi
  dobara try nahi.
* `internal/nseguard`: login se pehle target dikhana + "yes", aur failed-login counter
  (24 ghante me 2 fail par ruk jaana).
* `cmd/sync` (+ `internal/ipsync`): `ipomaster` -> `ipos` / `ipo_sources`, khule IPO ke liye
  `catwise`, chhuttiyan. `database.md` §10.
* `cmd/eipo-probe`: jaanchne ka tool, database nahi chhoota; `--save` par JSON `eipo_samples/` me.
* `cmd/allotment`: allotment window job.

## Pehle UAT par jaancho

Har command asli NSE login karta hai: project owner ki haan ke baad hi.

```
cd backend-go
# .env me EIPO_ENV=uat, NSE_MEMBER, NSE_LOGIN_ID, NSE_PASSWORD
go run ./cmd/eipo-probe --save
go run ./cmd/eipo-probe --symbol <SYMBOL> --save
go run ./cmd/sync --dry-run
```

Server par probe sirf `deploy/probe.sh` se (`docs/deploy.md`). `eipo_samples/` ke JSON se fixtures
banao (PAN ya client data ho to nahi).

## Production me lagane ke niyam

* NSE credentials server ki env files me (`/etc/ipo-kasauti/*.env`, 600), git me kabhi nahi.
  Login IP: server ka fixed public IP NSE whitelist me.
* Login fail par run band hoti hai, par timer agli baar phir chalega. NSE 5 galat password par
  account lock karta hai; counter 2 fail par sab rok deta hai. Fail dikhe to usi din password
  theek karo ya timers band karo (`systemctl disable --now ipo-sync.timer ipo-allotment.timer`).
* Password 365 din me expire hota hai: tareekh calendar me likh lo.

## Aage

1. Subscription: `ipo_subscription_snapshots` table (symbol, waqt, category, sub-category,
   quantity, bid_count) aur sync me khule IPO ke liye `catwise`. Times-subscribed nikalne ke liye
   har category ka offered quantity chahiye, jo `catwise` nahi deta: woh RHP/basis se ya
   `ipomaster.categoryDetails` se aayega. UAT data dekh kar tay karna.
2. Go API: `/api/v1/ipos`, `/api/v1/ipos/{id}`, calendar (ho chuka).
3. Allotment: `allotment/fetch` sirf hamare member code se lagi applications batata hai. Public
   tracker ke liye registrar wala raasta (Bigshare ka saar: `docs/registrar-allotment.md`). Apne broker ke
   clients ke liye eIPO allotment `allotment/fetch` se application number par (PAN se nahi).
4. Apply (Phase 4): PAN aur investor data ab backend tak aata hai (`transactions/add` ke liye) par
   sirf encrypted store hota hai: `docs/apply.md` section 3.

## `holidaymaster` (Go, `cmd/sync`)

`GET /v1/holidaymaster/{fromdate}/{todate}` (dd-MM-yyyy, `Access-Token`; WEB API v1.20.7
p.73) -> `data[]{date "dd-MM-yyyy", desc, segmentEligibility[]}`. Segment `IPO` = Equity, SME,
FPO; baaki (`DEBT`, `RIGHTS`, `NCB` ...) hamare working-day hisaab me nahi gine jaate.

- `eipo.Client.Holidays(ctx, from, to)`; "No Records Found" = khaali list; 401 par ek re-login.
- `cmd/sync` din me **ek baar** (IST) bulata hai: range aaj−30 se aaj+365. Fail ho to warning,
  sync chalta rehta hai, `nse_holidays` ki purani rows se kaam. Details: `database.md` §13.
- Ab tak asli NSE par kabhi nahi bulaya gaya: pehla call agle `go run ./cmd/sync` me hoga.

## transactions/fetch: "No Records Found"

`eipo.Client.FetchTransactions` NSE ke saaf `{"status":"failed","reason":"No Records Found"}`
par **`eipo.ErrNoRecords`** lautata hai (khaali list nahi). Ye "application NSE par nahi hai" ka
akela pakka saboot hai; apply ka reconcile sirf isi par `failed` karta hai (`apply.md` §3).
`"success"` aur khaali `transactions` = khaali list, error nahi. Baaki calls (catwise, holidays,
allotment) me "No Records Found" ab bhi khaali list hai.
