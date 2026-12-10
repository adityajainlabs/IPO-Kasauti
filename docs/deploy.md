# Deploy: backend-go → Ubuntu server (api.ipolagao.com)

Server: Ubuntu 24.04, SSH user `ubuntu`. Is server par **pehle se Nginx** (80/443, doosri websites)
aur 8082 par ek aur app (straddle) chal rahe hain. Isliye:

- Docker nahi, Caddy nahi. Hamari API sirf `127.0.0.1:8000` par sunti hai. Bahar Nginx ka **naya**
  server block `api.ipolagao.com` ise aage bhejta hai.
- Doosri sites ki Nginx files kabhi nahi chhuni. Har Nginx badlaav ke baad pehle `sudo nginx -t`, pass ho
  tabhi `sudo systemctl reload nginx` (**restart kabhi nahi**). `install.sh` khud yahi karta hai.
- ufw ko enable ya badalna **nahi** (doosre apps ke port band ho sakte hain). Sirf jaanch (§6).

| Kya | Kahan |
|---|---|
| Binaries (release-wise) | `/opt/ipo-kasauti/releases/<version>/bin/`, chalu = symlink `/opt/ipo-kasauti/current` |
| Env files (secrets) | `/etc/ipo-kasauti/api.env`, `sync.env`, `allotment.env` (dir 700, files 600, root) |
| Login failure counter, probe samples | `/var/lib/ipo-kasauti/` (user `ipokasauti`) |
| Services | `ipo-api.service` (sync/allotment andar, `JOBS_ENABLED`, §4.1); purane `ipo-sync.timer`, `ipo-allotment.timer` band |
| Nginx | `/etc/nginx/sites-available/ipolagao-api` + `sites-enabled` symlink |
| Nginx ke purane backup | `/var/backups/ipo-kasauti/` |
| Logs | `journalctl -u ipo-api` …; Nginx: `/var/log/nginx/ipolagao-api.access.log` (query string nahi) |

Repo me: `deploy/build.ps1`, `install.sh`, `rollback.sh`, `probe.sh`, `smoke-test.sh`,
`deploy/systemd/*`, `deploy/nginx/*`, `deploy/*.env.example`.

---

## 1. Pehli baar

### 1.1 Windows par: build

Hamara server **ARM** hai (Oracle Ampere, `uname -m` = `aarch64`), isliye `-Arch arm64`. x86 server par
`-Arch amd64` (default). Galat arch ka bundle ho to `install.sh` kuch badalne se pehle ruk jaati hai
(warna systemd `Exec format error` deta).

```powershell
cd C:\IPO-Kasauti
git status                       # saaf hona chahiye (build.ps1 warna rukta hai)
powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Arch arm64
```

Ye `go vet` + `go test` chalata hai, phir linux binaries (`CGO_ENABLED=0`) banata hai. Har binary
me version aur git commit hota hai. Nateeja: `dist\ipo-kasauti-<version>-arm64.tar.gz`. Usme `bin/`,
`deploy/`, `VERSION`, `SHA256SUMS` hain. Koi asli `.env` andar nahi jaata. `dist/` git me nahi hai.

### 1.2 DNS (Cloudflare)

- `api.ipolagao.com` ka **A record** = server ka public IP. Proxy status **DNS only** (grey cloud).
  Orange cloud par certbot aur NSE ka IP/TLS dono gadbad karte hain.
- Jaanch (Windows ya server se):
  ```sh
  nslookup api.ipolagao.com      # server ka IP aana chahiye
  ```

### 1.3 Cloud firewall

Doosri sites chal rahi hain, isliye 80/443 cloud firewall me pehle se khule hone chahiye. Ek baar dekh lein:

- **Oracle Cloud:** VCN → Subnet → Security List → Ingress rules me TCP 80 aur 443 (source `0.0.0.0/0`).
- **AWS:** EC2 → Security Group → Inbound rules me HTTP 80 aur HTTPS 443.

Port 8000 bahar kabhi mat kholiye: API sirf localhost par hai.

### 1.4 Server par copy

```powershell
scp dist\ipo-kasauti-<version>-arm64.tar.gz ubuntu@<server-ip>:~/
```

```sh
ssh ubuntu@<server-ip>
tar -xzf ipo-kasauti-<version>-arm64.tar.gz
cd ipo-kasauti-<version>-arm64
```

### 1.5 install.sh

```sh
sudo bash deploy/install.sh --dry-run     # sirf dikhata hai kya badlega
sudo bash deploy/install.sh               # wahi list, phir HAR kadam se pehle alag "yes"
```

Kuch bhi badalne se pehle ye jaanch hoti hai:
- **SHA256SUMS** match karein.
- `nginx` maujood ho.
- **Port 8000** khaali ho, ya us par hamari hi `ipo-api` sun rahi ho. Koi aur app 8000 par ho to
  script ruk jaati hai aur batati hai kaun sun raha hai. Tab kuch nahi badalta.
- `api.env` ho to usme `HOST=127.0.0.1`, `PORT=8000` hi ho.

Phir list dikhati hai: har file NEW / CHANGE / SAME / KEEP, CHANGE wali file ka diff, aur kadam.
Har kadam se pehle alag `yes` maangti hai; kuch aur likha to wahin ruk jaati hai aur batati hai kya ho
chuka. Jis kadam ki zaroorat nahi (pehle se sahi), woh poochha hi nahi jaata. Kadam:
- user `ipokasauti` (login nahi) aur dirs.
- release copy.
- Env files **sirf na hon to** khaali example se, chmod 600. Bhari env kabhi overwrite nahi hoti.
- systemd units, `daemon-reload`, `ipo-api` enable (sirf boot ke liye; abhi start nahi).
- `current` symlink.
- `ipo-api` restart: sirf jab `api.env` bhari ho (update par).
- **Timers kabhi enable nahi hote**, sirf haath se (§4).
- Nginx site: purani file ka backup, nayi file, `nginx -t`.
  - Pass: `systemctl reload nginx`.
  - Fail: purani haalat wapas, reload nahi, script ruk jaati hai.
  - Cert abhi nahi hai to sirf port 80 wala roop lagta hai.

### 1.6 Env files bharna

```sh
sudo nano /etc/ipo-kasauti/api.env
sudo nano /etc/ipo-kasauti/allotment.env
sudo nano /etc/ipo-kasauti/sync.env        # pehle §1.6 ki chetavani padhein
sudo ls -l /etc/ipo-kasauti/               # sab -rw------- root root
sudo chmod 600 /etc/ipo-kasauti/*.env      # agar kuch aur dikhe
```

- Har service ko sirf uske secrets milte hain:
  - **api:** `DATABASE_URL` (ipo_api), `DATABASE_APP_URL` (ipo_app), Supabase `AUTH_*`, `ADMIN_EMAILS`,
    `APP_ENCRYPTION_KEY`, apply switches, `QUEUE_*`, `NSE_*`, `EIPO_CALLBACK_PASSWORD`, aur
    `JOBS_ENABLED` + `SYNC_DATABASE_URL` (sync/allotment API ke andar, §4.1), aur admin ke logo upload
    ke liye paanch `STORAGE_*` (neeche).
  - **sync:** `SYNC_DATABASE_URL` + `NSE_*` (sirf `bin/sync` haath se; API chalu ho to mat, §4.1).
  - **allotment:** `DATABASE_APP_URL` + `NSE_*` (sirf `bin/allotment` haath se; wahi chetavani).
- **Logo upload (`STORAGE_*`):** Supabase Dashboard → Storage → S3 → "New access key". Yeh key sirf
  Storage tak pahunchti hai; service-role/secret key `api.env` me **kabhi nahi**.
  - `STORAGE_S3_ENDPOINT=https://<project_ref>.storage.supabase.co/storage/v1/s3`
  - `STORAGE_S3_REGION` = Storage settings me likha region (jaise `ap-south-1`)
  - `STORAGE_S3_ACCESS_KEY_ID`, `STORAGE_S3_SECRET_ACCESS_KEY` = nayi key (secret ek hi baar dikhta hai)
  - `STORAGE_PUBLIC_BASE_URL=https://<project_ref>.supabase.co/storage/v1/object/public`
  - Paanchon saath, ya paanchon khaali (tab sirf logo upload 503 deta hai). Pehle migration
    `20261216000100_ipo_logo.sql` chalayein (bucket `ipo-logos` wahi banati hai), phir naya server.
- `AUTH_DEV_TOKEN` production me **kabhi nahi**. Server start hi nahi hoga.
- Shuru me `APPLY_ENABLED=false` rakhein (go-live §5).
- Env file me quotes ki zaroorat nahi (`KEY=value`). Password me `#` ya space ho to poori value
  `"..."` me rakhein.

> **Chetavani (sync):** purana Python cron (`.github/workflows/sync-ipos.yml`) `developer/aditya` se hata
> diya gaya hai, par GitHub scheduled workflows sirf `main` branch se chalte hain. `main` me merge hone tak
> (ya GitHub → Actions me us workflow ko "Disable" karne tak) woh production tables likhta rahega.
> Ab ye `main` me merge ho chuka hai, isliye Python cron band hai. `install.sh` timers kabhi chalu nahi
> karti; Go sync API ke andar `JOBS_ENABLED=true` se chalta hai (§4.1).

Env bharne ke baad API start karein (timers band hi rahenge):

```sh
sudo systemctl start ipo-api
systemctl status ipo-api --no-pager
bash deploy/smoke-test.sh http://127.0.0.1:8000      # Nginx ke bina, seedha API
```

### 1.7 HTTPS (certbot)

```sh
sudo apt update
sudo apt install certbot python3-certbot-nginx
sudo certbot certonly --nginx -d api.ipolagao.com --deploy-hook "systemctl reload nginx"
```

- `certonly` jaan-boojh kar: certbot sirf cert leta hai aur **kisi Nginx file ko edit nahi karta**, na
  hamari, na doosri sites ki. Sirf `-d api.ipolagao.com`.
- Cert aane ke baad `install.sh` dobara chalayein. Woh cert dekh kar HTTPS wala roop lagati hai (80 → 301
  https, 443 par API, HSTS). Pehle `nginx -t`, phir reload.
  ```sh
  sudo bash deploy/install.sh
  ```
- **Auto-renew:** package ka `certbot.timer` din me do baar jaanchta hai. Renew par `--deploy-hook` Nginx
  reload karta hai (restart nahi).
  ```sh
  systemctl list-timers certbot.timer
  sudo certbot renew --dry-run       # renew ka abhyaas, cert nahi badalta
  ```

### 1.8 Smoke test

```sh
bash deploy/smoke-test.sh                       # https://api.ipolagao.com
```

Sirf GET: `/health`, `/health/ready`, `/api/v1/ipos?limit=1`, `/api/v1/calendar`, aur bina token
`/api/v1/me` = 401. Saath me HSTS header aur http → https redirect. NSE ko kuch nahi jaata. Koi FAIL ho
to exit 1.

Server par ek baar units aur Nginx ki jaanch:

```sh
sudo systemd-analyze verify /etc/systemd/system/ipo-*.service /etc/systemd/system/ipo-*.timer
sudo nginx -t
```

---

## 2. Update

Windows par, repo ki jad se, ek command:

```powershell
powershell -ExecutionPolicy Bypass -File deploy\update.ps1
# doosra server / URL: -Server ubuntu@<ip> -BaseUrl https://api.ipolagao.com   (default yahi + -Arch arm64)
```

Ye kram se karta hai, aur koi bhi kadam fail ho to wahin ruk jaata hai:

1. **Git:** tree saaf (untracked bhi nahi), branch `main`, aur `git fetch` ke baad `HEAD == origin/main`.
   Warna ruk jaata hai; server par wahi jaata hai jo `main` par hai.
2. **Migration:** server ki chalu release ka commit padhta hai aur uske baad aayi nayi/badli
   `supabase/migrations/*` dikhata hai. Phir poochhta hai *"Nayi migration Supabase SQL Editor me chala
   di? (y/n)"*. `n` = ruk (kuch nahi badla). Migration ye script **nahi** chalati.
3. **Build:** `build.ps1 -Arch arm64` (go vet + go test bhi).
4. **scp** tar.gz → server `~/`.
5. **Kholna** `~/ipo-kasauti-<version>-arm64/` me + `SHA256SUMS` jaanch.
6. **`install.sh`** `ssh -t` se: wahi list aur har kadam par alag `yes`, jo aap khud likhte ho.
7. **Smoke test** server se: `smoke-test.sh https://api.ipolagao.com` (3 koshish, 10s gap).
   - PASS: server ki `~/ipo-kasauti-<version>*` saaf, "Ho gaya".
   - FAIL: **pichhli release par apne aap rollback** (`rollback.sh <pichhla> --yes`, jo `ipo-api` restart
     karta hai), phir smoke test dobara, aur batata hai ki purani release par PASS hua ya nahi. Exit 1. Naya
     release dir jaanch ke liye server par rehta hai. **DB migration wapas nahi hoti** (§3).

Ye script NSE ko kuch nahi bhejti: probe, sync aur timers nahi chhuti, aur `/etc/ipo-kasauti/*.env` bhi nahi.
ssh key se login chahiye (`BatchMode`); `install.sh` aur rollback me `sudo` password maang sakta hai.

Haath se (script ke bina), wahi kadam:

```powershell
powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Arch arm64
scp dist\ipo-kasauti-<version>-arm64.tar.gz ubuntu@<server-ip>:~/
```

```sh
tar -xzf ipo-kasauti-<version>-arm64.tar.gz && cd ipo-kasauti-<version>-arm64
sudo bash deploy/install.sh        # list dekhein, "yes"
bash deploy/smoke-test.sh
```

- **Migration wala release ho to pehle migration (Supabase SQL Editor), phir install.sh.**
- `ipo-api` restart par SIGTERM milta hai. HTTP requests 15s me band hoti hain, phir queue sender aur
  reconciler rukte hain. Koi NSE add chal rahi ho to woh poori hoti hai (`TimeoutStopSec=90`).
- Timers agle run me khud naya `current` le lete hain.
- Purani releases mitayi nahi jaatin. Jagah bachani ho to purani release dir haath se hatayein, par
  `current` wali kabhi nahi.

## 3. Rollback

```sh
sudo bash /opt/ipo-kasauti/current/deploy/rollback.sh             # releases ki list (* = chalu)
sudo bash /opt/ipo-kasauti/current/deploy/rollback.sh <version>   # dikhata hai, "yes" par badalta hai
# --yes: bina sawaal (update.ps1 smoke FAIL par yahi chalata hai)
bash /opt/ipo-kasauti/current/deploy/smoke-test.sh
```

Ye sirf `current` symlink badalta hai aur `ipo-api` restart karta hai. **Database migration wapas nahi
hoti.** Naya code migration par tika ho to purana code naye schema par chalna chahiye. Warna us migration ki
`supabase/scripts/rollback_*.sql` (guard ke saath) alag se, soch kar chalayein.

Nginx ki galti: purani file `/var/backups/ipo-kasauti/ipolagao-api.<time>` me hai:

```sh
sudo cp /var/backups/ipo-kasauti/ipolagao-api.<time> /etc/nginx/sites-available/ipolagao-api
sudo nginx -t && sudo systemctl reload nginx
```

## 4. Logs aur timers

```sh
journalctl -u ipo-api -f                         # API (JSON log)
journalctl -u ipo-api --since "1 hour ago" | grep -i "queue sender"
journalctl -u ipo-sync --since today
journalctl -u ipo-allotment --since today
systemctl list-timers 'ipo-*'                    # agla/pichhla run
systemctl status ipo-sync.service --no-pager     # aakhri run ka nateeja
sudo systemctl start ipo-sync.service            # haath se ek run (NSE login! JOBS_ENABLED=true par MAT, §4.1)
sudo tail -f /var/log/nginx/ipolagao-api.access.log
sudo tail -f /var/log/nginx/ipolagao-api.error.log
```

### 4.1 Sync aur allotment: API ke andar (`JOBS_ENABLED`, sifarish)

NSE ek login ID par ek hi session rakhta hai. Alag `sync`/`allotment` program har run me naya login
karte the aur API ka session tod dete the (2026-12-09: pre-apply par 503, queue "ipomaster refresh
failed"). Isliye ab ye dono API process ke andar, API ke **usi eIPO client/session** se chalte hain:
poore system me ek hi NSE login.

`api.env` me (live apply zaroori: `APPLY_ENABLED=true`, `APPLY_DRY_RUN=false`):

```sh
JOBS_ENABLED=true
SYNC_DATABASE_URL=...   # sync.env wali hi value (likhne wala role)
```

Badlav ka kram (har kadam par project owner ki haan; restart par ek NSE login hota hai):

```sh
sudo systemctl disable --now ipo-sync.timer ipo-allotment.timer   # pehle purane timers band
systemctl list-timers 'ipo-*'                                      # dono gayab hon
sudo nano /etc/ipo-kasauti/api.env                                 # JOBS_ENABLED + SYNC_DATABASE_URL
sudo systemctl restart ipo-api
journalctl -u ipo-api --since "5 min ago" | grep -E "JOBS_ENABLED|job scheduled"
```

Har run ka nateeja: `journalctl -u ipo-api | grep -E '"job (done|failed)"|sync:|allotment'`.
Galti par `nse_error` (eIPO ka message, bina secret) ya `error` (DB ka varnan) dikhta hai.

Schedule env se (`api.env`, IST, roz, phir restart): `JOBS_SYNC_AT=09:00,18:00`, `JOBS_ALLOTMENT_AT=09:00,20:00`. Admin "Run now" ka cooldown: `JOBS_MANUAL_COOLDOWN=5m` (1m se 24h).
Dono ek hi waqt par hon to bhi ek ke baad ek, usi session se (login ek hi). Reconciler (har 2 min) aur
queue sender apne alag loop me hain; ye env unhe nahi chhuta. Galat value = API start nahi hoti.
Env file bhejna: `deploy/push-env.ps1 -Compare -Files api` pehle sirf key ke naam dikhata hai (kya badlega), `-Upload -Files api` wahi dikha kar "yes" maangta hai, backup leta hai aur bhejta hai (restart nahi karta). Jo file `-Files` me nahi, wo nahi jaati. `APPLY_*`, `CANCEL_*`, `QUEUE_*`, `JOBS_*`, `ADMIN_EMAILS`, `CORS_ALLOW_ORIGINS`, `LOG_LEVEL` aur callback password par server ki value rehti hai; local `.env` se badalna ho to `-TakeLocal JOBS_ALLOTMENT_AT` jaise naam do.

Env khaali ho to default (IST, `Asia/Kolkata`), purane timers jaisa:
- **sync:** Mon–Fri 09:00–17:30 har 30 min aur 18:00; roz 08:00 aur 20:00. `--skip-subscription` jaisa.
- **allotment:** roz 19:30 aur 21:30. 15 min wala guard DB (`eipo_job_state`) me hai.

Dono ek hi goroutine me, ek ke baad ek chalte hain. Ek lamba chale to doosra uske turant baad ek baar.
Timers ke `Persistent=true` jaisa **catch-up nahi**: API band tha to chhoote run agle slot par hi.

> **Chetavani:** `JOBS_ENABLED=true` ke saath `ipo-sync`/`ipo-allotment` timers, ya `bin/sync`,
> `bin/allotment`, `bin/eipo-probe` haath se **mat chalao**. Har ek alag NSE login karta hai aur API
> ka session tod deta hai. Haath se chalana zaroori ho to pehle `sudo systemctl stop ipo-api`, kaam ke
> baad `start` (dono par NSE login).

### 4.2 Purane timers (sirf jab `JOBS_ENABLED=false`)

`install.sh` inhe kabhi chalu nahi karti. Chalu hote hi NSE login shuru hoga, aur API live ho to har
run uska session todega, isliye `JOBS_ENABLED` hi istemaal karein. Phir bhi chahiye ho (project owner
ki haan ke saath):

```sh
sudo systemctl enable --now ipo-sync.timer ipo-allotment.timer
sudo systemctl disable --now ipo-sync.timer ipo-allotment.timer   # band
```

Dono `Persistent=true` hain: server band tha to chalu hote hi chhoota run ho jaata hai. Pichhla run chal
raha ho to naya shuru nahi hota (oneshot service; sync ka DB lock bhi).

Login failure counter `/var/lib/ipo-kasauti/.eipo_login_failures` teeno ka ek hai. 24 ghante me 2
failed login par sab ruk jaate hain. Password theek karke hi khaali karein:

```sh
sudo -u ipokasauti sh -c 'cd /var/lib/ipo-kasauti && /opt/ipo-kasauti/current/bin/sync --reset-failures'
```

## 5. Go-live checklist

1. **Migrations:** sab Supabase **Mumbai (ap-south-1)** project me, isi kram me:
   `20261202000000`, `20261204000000`, `20261204000100`, `20261208000000`, `20261208000100`,
   `20261209000000`, `20261209000100`, `20261209000200`, `20261210000000`, `20261210000100`,
   `20261211000000`, `20261212000000`, `20261213000000`.
   Milaan:
   ```sql
   select version from public.schema_migrations order by 1;
   ```
   Phir `supabase/scripts/verify_access.sql`. V18 me `stuck_submitting` = 0.
2. **NSE ko dena:**
   - server ka public IP whitelist ke liye: `curl -4 ifconfig.me`.
   - Callback URLs:
     - `https://api.ipolagao.com/eipo/callback/v1/appdpstatus`
     - `https://api.ipolagao.com/eipo/callback/v1/apppaystatus`
     - `https://api.ipolagao.com/eipo/callback/v1/notification`
   - `EIPO_CALLBACK_PASSWORD` safe raaste se bhejein. Wahi `api.env` me.
3. **eipo-probe server se ek baar**, sirf project owner ki haan ke baad (asli NSE login; 5 galat login =
   account lock):
   ```sh
   sudo bash /opt/ipo-kasauti/current/deploy/probe.sh
   ```
   Credentials `sync.env` se systemd ke zariye aate hain, command line par nahi. Probe login se pehle khud
   `yes` maangta hai. Samples `/var/lib/ipo-kasauti/eipo_samples/` me rehte hain; unhe server se bahar ya
   git me mat le jaiye.
4. **Supabase:** Authentication → Providers → Google chalu. Redirect URLs Flutter team ke hisaab se.
   `AUTH_JWKS_URL` / `AUTH_ISSUER` / `AUTH_AUDIENCE` `api.env` me.
5. **Flutter:** base URL `https://api.ipolagao.com/api/v1` (docs/api.md).
6. **Apply chalu karna, dheere-dheere:**
   - Pehle `APPLY_ENABLED=true`, `APPLY_DRY_RUN=true` (+ `APPLY_IPOMASTER_FILE`), aur
     `APPLY_ALLOWED_EMAILS` me sirf team ke emails.
   - Phir `APPLY_DRY_RUN=false` aur chhota `APPLY_MAX_AMOUNT`.
   - Har badlaav ke baad `sudo systemctl restart ipo-api`.
7. **Pehla asli order:** team ka ek member, 1 lot, bidding ke samay. Dekhein:
   - `journalctl -u ipo-api` me `nse.add`.
   - App me `submitted`.
   - UPI mandate aata hai.
   - Cancel abhi band hai (`CANCEL_ENABLED=false`).
8. **Sabke liye kholna (`APPLY_ALLOW_ALL=true`):** har logged-in Google user (`email_verified`) apply
   kar sakta hai, `APPLY_ALLOWED_EMAILS` ignore. Kram se, har step ke baad ruk kar jaanch:
   - [ ] Team ka asli order (step 7) theek gaya: `submitted`, UPI mandate aaya.
   - [ ] `eipo-probe` server se **ek baar** pass (step 3). 403 / login fail = yahin ruko.
   - [ ] Naya build deploy (`deploy\update.ps1`, §2); `readlink /opt/ipo-kasauti/current` me naya version.
   - [ ] `api.env` ka backup: `sudo install -d -m 700 /var/backups/ipo-kasauti` phir
         `sudo cp -p /etc/ipo-kasauti/api.env /var/backups/ipo-kasauti/api.env.$(date +%Y%m%d-%H%M%S)`.
   - [ ] `api.env` me sirf ye keys (baaki lines/secrets mat chhuo, values print mat karo):
         `APPLY_ENABLED=true`, `APPLY_DRY_RUN=false`, `APPLY_ALLOW_ALL=true`, `APPLY_MAX_AMOUNT=500000`,
         `QUEUE_ENABLED=true`, `CANCEL_ENABLED=false`. `APPLY_IPOMASTER_FILE` line hata do (dry run band).
   - [ ] `NSE_MEMBER`, `NSE_LOGIN_ID`, `NSE_PASSWORD`, `EIPO_ENV=production` set hain (sirf naam jaancho:
         `sudo grep -cE '^(NSE_MEMBER|NSE_LOGIN_ID|NSE_PASSWORD|EIPO_ENV)=.+' /etc/ipo-kasauti/api.env` = 4).
         Adhura ho to API start hi nahi hogi.
   - [ ] `sudo systemctl restart ipo-api`, `systemctl status ipo-api`, aur
         `journalctl -u ipo-api -b | grep 'apply sabke liye khula hai'` me WARNING line.
   - [ ] `deploy/smoke-test.sh https://api.ipolagao.com`; `/api/v1/me` bina token = 401.
   - [ ] Sync/allotment API ke andar (§4.1): `ipo-sync`/`ipo-allotment` timers **band**
         (`systemctl list-timers 'ipo-*'` me nahi), `api.env` me `JOBS_ENABLED=true` + `SYNC_DATABASE_URL`,
         restart ke baad `journalctl -u ipo-api -b | grep "job scheduled"` me do lines.
   - [ ] App me naye (team ke bahar ke) Google account se login: `/me` me `can_apply: true`, Apply screen khule.

   **Wapas band karna:** `APPLY_ALLOW_ALL=false` (allowlist wapas laagu) ya `APPLY_ENABLED=false` (sab band),
   phir `sudo systemctl restart ipo-api`. Ya backup wali file wapas copy karo.
9. **`APP_ENCRYPTION_KEY` ka backup:** server ke bahar offline (password manager / sealed note), 2 logon ke
   paas. Kho gaya = purani applications ka investor data kabhi nahi khulega. Key kabhi mat badaliye
   (purani rows usi se khulti hain).

## 6. Firewall: sirf jaanch, badlaav nahi

```sh
sudo ufw status verbose          # inactive ho to waise hi rehne dein
sudo ss -ltnp                    # kaun kis port par: 8000 sirf 127.0.0.1 par hona chahiye
```

`ss` me `127.0.0.1:8000` dikhna chahiye, `0.0.0.0:8000` ya `*:8000` nahi. ufw active ho to 80/443
pehle se allow honge (doosri sites). Hamein koi naya rule nahi chahiye.

## 7. `go test -race` (Linux par)

Windows par race detector nahi chalta (cgo). WSL (Ubuntu) me:

```sh
sudo apt install golang-go gcc git      # go.mod wala Go version chahiye; purana ho to go.dev se
git clone <repo> && cd IPO-Kasauti/backend-go
CGO_ENABLED=1 go test -race ./...
```

Isme koi NSE call ya `.env` nahi chahiye. DB integration tests `TEST_DATABASE_URL` ke bina skip hote hain.
Production server par Go/gcc install na karein. Wahan sirf binaries chalti hain.
