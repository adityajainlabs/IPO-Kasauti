<#
.SYNOPSIS
  Local API par IPO apply ka dry-run test (dev token se). NSE ko kuch nahi jaata.

.DESCRIPTION
  1. GET /api/v1/me                         (can_apply true hona chahiye)
  2. GUJVICTORY: 1 lot (98 @ 152) apply      (201, status submitted, dry_run true)
  3. Wahi body + wahi Idempotency-Key        (200, Idempotent-Replayed: true, wahi id)
  4. 97 shares (galat lot)                   (422, bids[0].quantity)
  5. GET /api/v1/applications                (step 2 wali application list me)
  6. GET /api/v1/applications/{id}/allotment (dry run: nakli nateeja, allotted 98 @ 152)
  7. POST /api/v1/applications/{id}/cancel  (200 cancelled; CANCEL_ENABLED=false ho to SKIP)

  Sirf nakli data: PAN ABCPE1234F, UPI test@upi, CDSL BO 1208160000000001.
  (4th akshar P: IND category sirf individual PAN leti hai; ABCDE1234F 422 deta.)

  Pehle se zaroori (backend-go/.env): APP_ENV=development, AUTH_DEV_TOKEN, AUTH_DEV_EMAIL
  (APPLY_ALLOWED_EMAILS me bhi), APPLY_ENABLED=true, APPLY_DRY_RUN=true (ya khaali),
  APPLY_IPOMASTER_FILE, APPLY_MAX_AMOUNT >= 14896. API chal rahi ho: cd backend-go; go run ./cmd/api

  Dhyan: dry run bhi ipomaster file ka bidding samay jaanchta hai (IST). Window ke bahar step 2
  422 outside_bidding_hours / bidding_closed dega.

  Token: -Token, warna $env:AUTH_DEV_TOKEN, warna backend-go/.env ki AUTH_DEV_TOKEN line (sirf
  wahi line padhi jaati hai). Token kabhi print nahi hota.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\dryrun-test.ps1
.EXAMPLE
  .\deploy\dryrun-test.ps1 -BaseUrl http://127.0.0.1:8000 -IpoId <uuid>
#>
[CmdletBinding()]
param(
    [string]$BaseUrl = "http://127.0.0.1:8000",
    [string]$Token = "",
    [string]$Symbol = "GUJVICTORY",
    [string]$IpoId = ""
)

$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Net.Http

# Nakli investor (asli kabhi nahi).
$FakePan = "ABCPE1234F"
$FakeUpi = "test@upi"
$FakeBo  = "1208160000000001"

# --- token -------------------------------------------------------------------------------------
if (-not $Token) { $Token = $env:AUTH_DEV_TOKEN }
if (-not $Token) {
    $envFile = Join-Path (Split-Path -Parent $PSScriptRoot) "backend-go\.env"
    if (Test-Path $envFile) {
        $line = Get-Content $envFile | Where-Object { $_ -match '^\s*AUTH_DEV_TOKEN\s*=' } | Select-Object -First 1
        if ($line) { $Token = ($line -replace '^\s*AUTH_DEV_TOKEN\s*=\s*', '').Trim().Trim('"').Trim("'") }
    }
}
if (-not $Token) {
    Write-Host "AUTH_DEV_TOKEN nahi mila (-Token, `$env:AUTH_DEV_TOKEN ya backend-go\.env)." -ForegroundColor Red
    exit 2
}
if (-not $BaseUrl.StartsWith("http://127.0.0.1") -and -not $BaseUrl.StartsWith("http://localhost")) {
    Write-Host "Ye script sirf local API ke liye hai (http://127.0.0.1 / localhost)." -ForegroundColor Red
    exit 2
}
$BaseUrl = $BaseUrl.TrimEnd("/")

# --- HTTP helper (PowerShell 5.1 aur 7 dono; non-2xx par exception nahi) ------------------------
$http = New-Object System.Net.Http.HttpClient
$http.Timeout = [TimeSpan]::FromSeconds(30)

function Invoke-Api {
    param([string]$Method, [string]$Path, $Body = $null, [hashtable]$Headers = @{}, [switch]$NoAuth)
    $req = New-Object System.Net.Http.HttpRequestMessage ([System.Net.Http.HttpMethod]::new($Method)), ($BaseUrl + $Path)
    if (-not $NoAuth) { $req.Headers.TryAddWithoutValidation("Authorization", "Bearer $Token") | Out-Null }
    foreach ($k in $Headers.Keys) { $req.Headers.TryAddWithoutValidation($k, [string]$Headers[$k]) | Out-Null }
    if ($null -ne $Body) {
        $json = $Body | ConvertTo-Json -Depth 6 -Compress
        $req.Content = New-Object System.Net.Http.StringContent $json, ([System.Text.Encoding]::UTF8), "application/json"
    }
    try {
        $resp = $http.SendAsync($req).GetAwaiter().GetResult()
    } catch {
        Write-Host "API tak nahi pahunche ($BaseUrl). Kya 'go run ./cmd/api' chal raha hai?" -ForegroundColor Red
        exit 2
    }
    $text = $resp.Content.ReadAsStringAsync().GetAwaiter().GetResult()
    $data = $null
    if ($text) { try { $data = $text | ConvertFrom-Json } catch { } }
    $replayed = $null
    $vals = $null
    if ($resp.Headers.TryGetValues("Idempotent-Replayed", [ref]$vals)) { $replayed = ($vals -join ",") }
    [pscustomobject]@{ Status = [int]$resp.StatusCode; Text = $text; Json = $data; Replayed = $replayed }
}

# --- result tally ------------------------------------------------------------------------------
$script:failed = 0
function Check {
    param([bool]$Ok, [string]$What)
    if ($Ok) { Write-Host "  OK   $What" -ForegroundColor Green }
    else { Write-Host "  FAIL $What" -ForegroundColor Red; $script:failed++ }
}
function Show-Error($r) {
    if ($r.Json -and $r.Json.error) {
        Write-Host ("       -> {0} {1}: {2}" -f $r.Status, $r.Json.error.code, $r.Json.error.message) -ForegroundColor Yellow
        foreach ($d in @($r.Json.error.details)) {
            if ($d -and $d.field) { Write-Host ("          {0}: {1}" -f $d.field, $d.code) -ForegroundColor Yellow }
        }
    } elseif ($r.Status -ge 400) {
        Write-Host ("       -> HTTP {0}" -f $r.Status) -ForegroundColor Yellow
    }
}
# Jawab me poora PAN/UPI/BO kabhi nahi aana chahiye.
function Check-Masked($r, [string]$What) {
    $leak = $r.Text -and ($r.Text.Contains($FakePan) -or $r.Text.Contains($FakeUpi) -or $r.Text.Contains($FakeBo))
    Check (-not $leak) "${What}: PAN/UPI/BO jawab me poore nahi"
}

# --- 1. /me ------------------------------------------------------------------------------------
Write-Host "`n1. GET /api/v1/me"
$me = Invoke-Api GET "/api/v1/me"
Check ($me.Status -eq 200) "HTTP 200 (mila $($me.Status))"
if ($me.Status -ne 200) { Show-Error $me; Write-Host "Dev login nahi chala: APP_ENV=development aur AUTH_DEV_TOKEN dekhein."; exit 1 }
Check ($me.Json.data.can_apply -eq $true) "can_apply = true (AUTH_DEV_EMAIL APPLY_ALLOWED_EMAILS me ho)"
# email_masked: naya /me (Google login) hamesha bhejta hai. Field hi na ho = purani API build
# chal rahi hai (wo phone_masked bhejti thi): API band karke dobara "go run ./cmd/api".
$meProps = @($me.Json.data.PSObject.Properties.Name)
$emailMasked = if ($meProps -contains 'email_masked') { [string]$me.Json.data.email_masked } else { $null }
if ($null -eq $emailMasked) {
    $hint = if ($meProps -contains 'phone_masked') { "purani API (phone_masked) chal rahi hai: band karke dobara 'go run ./cmd/api'" } else { "API dobara chalaayein" }
    Check $false "/me me email_masked hai ($hint)"
    $emailMasked = "(nahi aaya)"
} else {
    Check ($emailMasked -match '^.\*\*\*@[^@]+$') "email_masked chhupa hua, jaise d***@example.com (mila '$emailMasked'; '***' = AUTH_DEV_EMAIL khaali)"
}
Write-Host ("       user {0}, email {1}" -f $me.Json.data.user_id, $emailMasked)

# --- IPO id ------------------------------------------------------------------------------------
if (-not $IpoId) {
    $cursor = ""
    for ($page = 0; $page -lt 10 -and -not $IpoId; $page++) {
        $q = "/api/v1/ipos?status=open,upcoming,closed&limit=100"
        if ($cursor) { $q += "&cursor=" + [uri]::EscapeDataString($cursor) }
        $list = Invoke-Api GET $q -NoAuth
        if ($list.Status -ne 200) { Show-Error $list; break }
        $hit = @($list.Json.data.items) | Where-Object { $_.symbol -eq $Symbol } | Select-Object -First 1
        if ($hit) { $IpoId = $hit.id }
        $cursor = $list.Json.data.next_cursor
        if (-not $cursor) { break }
    }
}
if (-not $IpoId) {
    Write-Host "$Symbol ka ipo_id /api/v1/ipos me nahi mila. -IpoId <uuid> se dein." -ForegroundColor Red
    exit 1
}
Write-Host "`n   $Symbol ipo_id = $IpoId"

$investor = [ordered]@{ pan = $FakePan; depository = "CDSL"; client_ben_id = $FakeBo; upi = $FakeUpi }
$body = [ordered]@{
    ipo_id   = $IpoId
    bids     = @([ordered]@{ quantity = 98; at_cut_off = $false; price = 152 })
    investor = $investor
}
$key = "dryrun-" + [guid]::NewGuid().ToString("N")

# --- 2. apply ----------------------------------------------------------------------------------
Write-Host "`n2. POST /api/v1/applications (98 @ 152, Idempotency-Key $key)"
$a = Invoke-Api POST "/api/v1/applications" $body @{ "Idempotency-Key" = $key }
Check ($a.Status -eq 201) "HTTP 201 (mila $($a.Status))"
if ($a.Status -ge 400) { Show-Error $a; Write-Host "Aage ke steps step 2 par tike hain: ruk rahe hain."; exit 1 }
$app = $a.Json.data
Check ($app.dry_run -eq $true) "dry_run = true (NSE ko nahi gaya)"
Check ($app.status -eq "submitted") "status = submitted (mila $($app.status))"
Check ($app.ca_code -eq "RETAIL" -and [double]$app.amount -eq 14896) "RETAIL, amount 14896 (mila $($app.ca_code), $($app.amount))"
Check ($app.pan_masked -eq "XXXXXX234F") "pan_masked XXXXXX234F (mila $($app.pan_masked))"
Check-Masked $a "apply"
Write-Host ("       {0}  id {1}  upi {2}" -f $app.application_number, $app.id, $app.upi_masked)

# --- 3. replay ---------------------------------------------------------------------------------
Write-Host "`n3. Wahi request, wahi key"
$b = Invoke-Api POST "/api/v1/applications" $body @{ "Idempotency-Key" = $key }
Check ($b.Status -eq 200) "HTTP 200 (mila $($b.Status))"
Check ($b.Replayed -eq "true") "Idempotent-Replayed: true (mila '$($b.Replayed)')"
Check ($b.Json.data.id -eq $app.id -and $b.Json.data.application_number -eq $app.application_number) "wahi application (naya order nahi)"
if ($b.Status -ge 400) { Show-Error $b }

# --- 4. galat lot ------------------------------------------------------------------------------
Write-Host "`n4. 97 shares (lot 98)"
$bad = [ordered]@{
    ipo_id   = $IpoId
    bids     = @([ordered]@{ quantity = 97; at_cut_off = $false; price = 152 })
    investor = $investor
}
$c = Invoke-Api POST "/api/v1/applications" $bad @{ "Idempotency-Key" = ("dryrun-" + [guid]::NewGuid().ToString("N")) }
Check ($c.Status -eq 422) "HTTP 422 (mila $($c.Status))"
$qty = @($c.Json.error.details) | Where-Object { $_.field -eq "bids[0].quantity" }
Check ($null -ne $qty) "details me bids[0].quantity ($(@($qty | ForEach-Object { $_.code }) -join ','))"
Check-Masked $c "422"
Show-Error $c

# --- 5. list -----------------------------------------------------------------------------------
Write-Host "`n5. GET /api/v1/applications"
$l = Invoke-Api GET "/api/v1/applications"
Check ($l.Status -eq 200) "HTTP 200 (mila $($l.Status))"
$rows = @($l.Json.data)
$same = @($rows | Where-Object { $_.id -eq $app.id })
Check ($same.Count -eq 1) "step 2 wali application ek hi baar list me ($($same.Count))"
Check-Masked $l "list"
foreach ($r in $rows | Select-Object -First 5) {
    Write-Host ("       {0}  {1,-10} {2,-9} dry_run={3}  {4}" -f $r.application_number, $r.symbol, $r.status, $r.dry_run, $r.created_at)
}

# --- 6. allotment ------------------------------------------------------------------------------
Write-Host "`n6. GET /api/v1/applications/{id}/allotment (dry run: nakli nateeja)"
$al = Invoke-Api GET ("/api/v1/applications/" + $app.id + "/allotment")
Check ($al.Status -eq 200) "HTTP 200 (mila $($al.Status))"
if ($al.Status -ge 400) { Show-Error $al }
$av = $al.Json.data
Check ($av.dry_run -eq $true) "dry_run = true (NSE ko nahi poocha)"
Check ($av.status -eq "allotted" -and [int64]$av.allotted_quantity -eq 98) "allotted 98 (mila $($av.status), $($av.allotted_quantity))"
Check ([double]$av.price -eq 152 -and [double]$av.amount -eq 14896) "price 152, amount 14896 (mila $($av.price), $($av.amount))"
Check-Masked $al "allotment"

# --- 7. cancel ---------------------------------------------------------------------------------
Write-Host "`n7. POST /api/v1/applications/{id}/cancel"
$x = Invoke-Api POST ("/api/v1/applications/" + $app.id + "/cancel")
if ($x.Status -eq 403 -and $x.Json.error.code -eq "cancel_disabled") {
    Write-Host "  SKIP cancel band hai (CANCEL_ENABLED=false). Test ke liye backend-go\.env me CANCEL_ENABLED=true karke API dobara chalaayein." -ForegroundColor Yellow
} else {
    Check ($x.Status -eq 200) "HTTP 200 (mila $($x.Status))"
    if ($x.Status -ge 400) { Show-Error $x }
    Check ($x.Json.data.status -eq "cancelled") "status = cancelled (mila $($x.Json.data.status))"
    Check ($x.Json.data.dry_run -eq $true) "dry_run = true (NSE ko nahi gaya)"
    Check-Masked $x "cancel"
    $x2 = Invoke-Api POST ("/api/v1/applications/" + $app.id + "/cancel")
    Check ($x2.Status -eq 200 -and $x2.Json.data.status -eq "cancelled") "dobara cancel: 200, wahi cancelled (mila $($x2.Status))"
}

$http.Dispose()
Write-Host ""
if ($script:failed -eq 0) { Write-Host "Sab theek: dry run test pass." -ForegroundColor Green; exit 0 }
Write-Host "$script:failed jaanch fail." -ForegroundColor Red
exit 1
