# NSE eIPO APIs: scraping se asli API par

Do NSE documents (repo me commit nahi hote, `.gitignore` dekho):

| Doc | Server | Login | Hamare kaam ki calls |
|---|---|---|---|
| EIPO-WEB API v1.20.7 | `eipo.nseindia.com/eipo` (UAT: `uat-ipo.nseindia.com/eipo`) | `POST /v1/login` -> token, header `Access-Token` | `ipomaster`, `holidaymaster`, `allotment/fetch` |
| EIPO Query API v1.0.3.1 | wahi base URL, `/mktdata/v1/...` | `Authorization: Basic base64(member^login:password)` | `demand/{symbol}`, `catwise/{symbol}` |

Bid lagane wali calls (`transactions/*`, `eforms/*`, `ncb/*`, `sgb/*`, `tender/*`) hamare code me
jaan-boojh kar nahi hain. Sirf v1 (Basic Security) use hota hai.

## Abhi kya juda hai

`scrapers/ipo_scrapers/`:

* `eipo_client.py`: login, token, ek baar re-login (token 1 ghante idle par expire), logout,
  har call ke beech 0.6s gap, query server ka Basic auth. Galat login kabhi dobara try nahi.
* `parse_eipo.py`: `ipomaster` -> hamare fields; `demand` / `catwise` ka saaf roop.
* `sync_ipos.py`: EIPO_* set hon to `ipomaster` bhi padhta hai. Usi `(symbol, open_date)` ke
  website record par eIPO ke fields bhaari padte hain (tareekhein, price band, lot, face value,
  ISIN, registrar). Source abhi bhi `nse` hai, raw row `payload.eipo` me.
* `eipo_probe.py`: UAT par jaanchne ka tool, database nahi chhoota.

| Haalat | Sync kya karti hai |
|---|---|
| EIPO_* set nahi | Pehle jaisi, sirf website |
| eIPO network / HTTP galti | Warning, website ke data se poori run |
| eIPO login fail / password expired | Run band, exit 2, ek bhi write nahi |
| Website fail, eIPO chala | eIPO ke records se run (past list / listing date us run me nahi) |

## Pehle UAT par jaancho

```
cd scrapers
# .env me EIPO_ENV=uat aur credentials
python -m ipo_scrapers.eipo_probe --save
python -m ipo_scrapers.eipo_probe --symbol <SYMBOL> --save
python -m ipo_scrapers.sync_ipos --dry-run
```

`eipo_samples/` ke JSON se pakka karo, phir tests ke fixtures banao (PAN ya client data ho to nahi):

1. `issueSize` shares me hai ya rupaye me. Pakka hone tak ise map nahi kiya.
2. eIPO ka `symbol` website wale symbol jaisa hi hai (warna har IPO ke do records banenge).
3. `ipomaster` me band ho chuke issues kitne din tak rehte hain.
4. Query server same credentials leta hai ya alag (`EIPO_QUERY_*`).
5. Login kis IP se chalta hai. NSE member APIs aksar IP whitelist maangti hain; GitHub Actions
   ke runner ka IP har baar badalta hai. Zaroorat ho to sync ek fixed-IP machine se chalao.

## Production me lagane ke niyam

* Credentials sirf sync job ke paas (GitHub `production` environment secrets). Go API ke paas
  NSE ka koi credential nahi: woh sirf database padhta hai.
* `EIPO_ENV` GitHub variable hai, secret nahi. Credential secrets na hon to eIPO band rehta hai.
* Login fail par run band hoti hai, par cron agli baar phir chalega. NSE 5 galat password par
  account lock karta hai, isliye fail dikhe to usi din secret theek karo ya cron rok do.
* Password 365 din me expire hota hai: tareekh calendar me likh lo.

## Aage

1. Subscription: `ipo_subscription_snapshots` table (symbol, waqt, category, sub-category,
   quantity, bid_count) aur sync me khule IPO ke liye `catwise`. Times-subscribed nikalne ke liye
   har category ka offered quantity chahiye, jo `catwise` nahi deta: woh RHP/basis se ya
   `ipomaster.categoryDetails` se aayega. UAT data dekh kar tay karna.
2. Go API (Phase 2): `/api/v1/ipos`, `/api/v1/ipos/{id}`, baad me subscription. Sirf database.
3. Allotment: `allotment/fetch` sirf hamare member code se lagi applications batata hai. Public
   tracker ke liye registrar (Bigshare / KFin / MUFG Intime) wala raasta rakho. Apne broker ke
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
