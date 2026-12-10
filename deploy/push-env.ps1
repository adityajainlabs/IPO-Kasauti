<#
.SYNOPSIS
  Local backend-go/.env se server ki /etc/ipo-kasauti/{api,sync,allotment}.env banana, milana, bhejna.

.DESCRIPTION
  Koi secret kabhi screen/log par nahi aata: sirf key ke NAAM aur ginti.

  Bina -Upload/-Compare: temp folder me files banata hai, kitni keys bhari hain aur kaunsi zaroori
  key khaali hai (sirf naam) dikhata hai, phir temp mita deta hai. Server ko nahi chhuta.

  -Files api[,sync,allotment]: kaunsi files. -Upload aur -Compare ke saath ZAROORI; jo naam nahi
  liya wo file server par kabhi nahi jaati. (JOBS_ENABLED=true me sirf api.env kaam aati hai.)

  -Compare: server ki file padh kar (memory me) sirf key ke naam dikhata hai: kaunsi badlegi, nayi
  hai, hategi. Server par kuch nahi likhta.

  -Upload: wahi tulna dikhata hai, "yes" maangta hai (-Yes se bina poochhe), phir
    1. ssh: /etc/ipo-kasauti hai ya nahi, ~/ipo-env-tmp (700)
    2. scp: chuni hui files
    3. ssh: purani file ka backup /var/backups/ipo-kasauti/<file>.<UTC samay>, phir
       sudo install -m 600 root:root, ~/ipo-env-tmp mitao
    4. ssh: har file ka naam, permission, bhari keys ki ginti
  Service restart nahi karta. Local temp folder hamesha mitaya jaata hai (error par bhi).

  api.env me server ki chalu settings server ki hi rehti hain: APPLY_*, CANCEL_*, QUEUE_*, JOBS_*,
  ADMIN_EMAILS, CORS_ALLOW_ORIGINS, EIPO_CALLBACK_PASSWORD, LOG_LEVEL, aur wo keys jo server par haath
  se jodi gayi hain. Local .env inhe tabhi badalta hai jab -TakeLocal KEY1,KEY2 me naam diya ho.
  Isliye local .env dev ka rah sakta hai (APPLY_DRY_RUN=true); push se production ka apply band nahi
  hota. Server par file pehli baar ban rahi ho to ye keys local .env / api.env.example se aati hain.

  Hamesha: APP_ENV=production, LOG_FORMAT=json, HOST=127.0.0.1, PORT=8000, EIPO_ENV=production,
  ALLOWED_AUTH_PROVIDERS=google, APPLICATION_NUMBER_PREFIX=AK.
  Kabhi nahi: AUTH_DEV_TOKEN, AUTH_DEV_EMAIL, APPLY_IPOMASTER_FILE.

  EIPO_CALLBACK_PASSWORD: server par ho to wahi. Na ho aur APPLY_ENABLED=true ho to local .env se,
  warna C:\Users\adity\ipo-secrets\callback-password.txt se (na ho to naya 24-akshar random).
  APPLY_ENABLED=false par khaali (set ho to API start nahi hoti).

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1 -Compare -Files api
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1 -Upload -Files api
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1 -Upload -Files api -TakeLocal ADMIN_EMAILS
#>
param(
  [switch]$Upload,
  [switch]$Compare,
  [string[]]$Files = @(),
  [string[]]$TakeLocal = @(),
  [switch]$Yes,
  [string]$Server = "ubuntu@141.148.194.176",
  [string]$SecretsDir = "C:\Users\adity\ipo-secrets"
)

$ErrorActionPreference = "Stop"
$Repo = Split-Path -Parent $PSScriptRoot
$LocalEnv = Join-Path $Repo "backend-go/.env"

# ---------------------------------------------------------------- helpers (values kabhi print nahi)
function Read-EnvFile([string]$Path) { return Read-EnvLines ([IO.File]::ReadAllLines($Path)) }

function Read-EnvLines([string[]]$Lines) {
  $map = [ordered]@{}
  foreach ($raw in $Lines) {
    $line = $raw.Trim()
    if ($line -eq "" -or $line.StartsWith("#")) { continue }
    if ($line.StartsWith("export ")) { $line = $line.Substring(7).TrimStart() }
    $i = $line.IndexOf("=")
    if ($i -lt 1) { continue }
    $k = $line.Substring(0, $i).Trim()
    $v = $line.Substring($i + 1).Trim()
    if ($v.Length -ge 2 -and (($v[0] -eq '"' -and $v[-1] -eq '"') -or ($v[0] -eq "'" -and $v[-1] -eq "'"))) {
      $q = $v[0]
      $v = $v.Substring(1, $v.Length - 2)
      if ($q -eq '"') { $v = $v.Replace('\"', '"').Replace('\\', '\') }
    } elseif ($v -match '^(.*?)\s+#') {
      $v = $Matches[1]   # bina quote ke inline comment
    }
    $map[$k] = $v
  }
  return $map
}

# systemd EnvironmentFile: saada value jaisi ki taisi, warna double quotes (\ aur " escape).
function Format-EnvValue([string]$v) {
  if ($v -match '^[A-Za-z0-9_./:@%+,=?&*~^-]*$') { return $v }
  return '"' + $v.Replace('\', '\\').Replace('"', '\"') + '"'
}

function New-RandomPassword([int]$Length) {
  $chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789".ToCharArray()
  $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
  $bytes = New-Object byte[] ($Length * 4)
  $rng.GetBytes($bytes)
  $sb = New-Object Text.StringBuilder
  for ($i = 0; $i -lt $Length; $i++) {
    $n = [BitConverter]::ToUInt32($bytes, $i * 4)
    [void]$sb.Append($chars[$n % $chars.Length])
  }
  return $sb.ToString()
}

# keys (kram) + values -> file (LF, BOM nahi). Wapas: bhari keys ki ginti.
function Write-EnvFile([string]$Path, [string]$Header, $Keys, $Values) {
  $lines = New-Object Collections.Generic.List[string]
  $lines.Add($Header)
  $filled = 0
  foreach ($k in $Keys) {
    $v = ""
    if ($Values.Contains($k) -and $null -ne $Values[$k]) { $v = [string]$Values[$k] }
    if ($v -ne "") { $filled++ }
    $lines.Add("$k=" + (Format-EnvValue $v))
  }
  [IO.File]::WriteAllText($Path, (($lines -join "`n") + "`n"), (New-Object Text.UTF8Encoding($false)))
  return $filled
}

function Invoke-Native([string]$What, [scriptblock]$Block) {
  & $Block
  if ($LASTEXITCODE -ne 0) { throw "$What fail hua (exit $LASTEXITCODE)" }
}

# ---------------------------------------------------------------- files banana
if (-not (Test-Path $LocalEnv)) { throw "backend-go/.env nahi mila" }
$local = Read-EnvFile $LocalEnv

$known = @("api", "sync", "allotment")
$want = @($Files | ForEach-Object { $_ -split "," } | ForEach-Object { $_.Trim().ToLower() -replace '\.env$', '' } |
  Where-Object { $_ -ne "" } | Select-Object -Unique)
foreach ($f in $want) { if ($known -notcontains $f) { throw "-Files: '$f' nahi pehchana (api, sync, allotment)" } }
if (($Upload -or $Compare) -and $want.Count -eq 0) {
  throw "-Files zaroori hai (jaise -Files api). Bina naam ke koi file server par nahi jaati."
}
if ($want.Count -eq 0) { $want = $known }   # sirf local jaanch
$take = @($TakeLocal | ForEach-Object { $_ -split "," } | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne "" })

$never = @("AUTH_DEV_TOKEN", "AUTH_DEV_EMAIL", "APPLY_IPOMASTER_FILE")
# Hamesha yahi (deploy ka dhaancha, chalu/band wali settings nahi).
$apiOverrides = [ordered]@{
  APP_ENV = "production"; LOG_FORMAT = "json"; HOST = "127.0.0.1"; PORT = "8000"
  EIPO_ENV = "production"; ALLOWED_AUTH_PROVIDERS = "google"; APPLICATION_NUMBER_PREFIX = "AK"
}
# Server ki chalu settings: server par ho to wahi rehti hai (local sirf -TakeLocal se jeetta hai).
function Test-ServerOwned([string]$k) {
  return ($k -match '^(APPLY|CANCEL|QUEUE|JOBS)_' -or
    @("ADMIN_EMAILS", "CORS_ALLOW_ORIGINS", "EIPO_CALLBACK_PASSWORD", "LOG_LEVEL") -contains $k)
}
$nse = @("NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD")

# Server ki file memory me (kabhi print/disk nahi). Na ho to $null.
function Read-ServerEnv([string]$Name) {
  $out = & ssh -o BatchMode=yes -o ConnectTimeout=15 $Server "sudo -n test -f /etc/ipo-kasauti/$Name.env && sudo -n cat /etc/ipo-kasauti/$Name.env || echo __NAHI__"
  if ($LASTEXITCODE -ne 0) { throw "ssh ($Name.env padhna) fail hua (exit $LASTEXITCODE)" }
  $lines = @($out)
  if ($lines.Count -eq 1 -and $lines[0].Trim() -eq "__NAHI__") { return $null }
  return Read-EnvLines ([string[]]$lines)
}

# Sirf naam: kaunsi key badlegi / nayi / hategi.
function Show-Diff([string]$Name, $New, $Old) {
  if ($null -eq $Old) { Write-Host "  $Name.env: server par abhi nahi hai (nayi banegi)"; return 0 }
  $chg = @(); $add = @(); $del = @(); $same = 0
  foreach ($k in $New.Keys) {
    if (-not $Old.Contains($k)) { if ([string]$New[$k] -ne "") { $add += $k } }
    elseif ([string]$Old[$k] -ceq [string]$New[$k]) { $same++ } else { $chg += $k }
  }
  foreach ($k in $Old.Keys) { if (-not $New.Contains($k)) { $del += $k } }
  Write-Host ("  {0}.env: {1} keys same, {2} badlengi, {3} nayi, {4} hatengi" -f $Name, $same, $chg.Count, $add.Count, $del.Count)
  foreach ($k in $chg) { Write-Host "    badlegi: $k" }
  foreach ($k in $add) { Write-Host "    nayi:    $k" }
  foreach ($k in $del) { Write-Host "    hategi:  $k" }
  return ($chg.Count + $add.Count + $del.Count)
}

$Tmp = Join-Path $env:TEMP ("ipo-env-" + [Guid]::NewGuid().ToString("N").Substring(0, 12))
New-Item -ItemType Directory -Path $Tmp | Out-Null
try {
  $missing = @()
  $counts = [ordered]@{}
  $built = [ordered]@{}
  $onServer = @{}
  $remote = ($Upload -or $Compare)
  if ($remote) { foreach ($f in $want) { $onServer[$f] = Read-ServerEnv $f } }

  # --- api.env
  if ($want -contains "api") {
    $apiExample = Read-EnvFile (Join-Path $Repo "deploy/api.env.example")
    $apiKeys = @($apiExample.Keys | Where-Object { $never -notcontains $_ })
    $api = [ordered]@{}
    foreach ($k in $apiKeys) {
      if ($local.Contains($k) -and $local[$k] -ne "") { $api[$k] = $local[$k] } else { $api[$k] = $apiExample[$k] }
    }
    foreach ($k in $apiOverrides.Keys) { $api[$k] = $apiOverrides[$k] }

    $old = $onServer["api"]
    $kept = @()
    if ($null -ne $old) {
      foreach ($k in $old.Keys) {
        if ($never -contains $k) { continue }
        if ($apiOverrides.Contains($k) -or $take -contains $k) { continue }
        # Server ki setting, ya aisi key jo example me nahi (haath se jodi): wahi rakho.
        if ((Test-ServerOwned $k) -or ($apiKeys -notcontains $k)) {
          if ($apiKeys -notcontains $k) { $apiKeys += $k }
          if ([string]$api[$k] -cne [string]$old[$k]) { $kept += $k }
          $api[$k] = $old[$k]
        }
      }
    }

    # Callback password: server ka ho to upar rakha ja chuka. Warna sirf APPLY_ENABLED=true par
    # bharo (false ke saath set ho to API start nahi hoti): local .env, phir secrets file.
    $cbFile = Join-Path $SecretsDir "callback-password.txt"
    if ($null -eq $old -or -not $old.Contains("EIPO_CALLBACK_PASSWORD") -or $take -contains "EIPO_CALLBACK_PASSWORD") {
      $cb = ""
      if ([string]$api["APPLY_ENABLED"] -eq "true") {
        if ($local.Contains("EIPO_CALLBACK_PASSWORD") -and $local["EIPO_CALLBACK_PASSWORD"] -ne "") {
          $cb = $local["EIPO_CALLBACK_PASSWORD"]
        } else {
          if (-not (Test-Path $cbFile)) {
            New-Item -ItemType Directory -Force -Path $SecretsDir | Out-Null
            [IO.File]::WriteAllText($cbFile, (New-RandomPassword 24), (New-Object Text.UTF8Encoding($false)))
            Write-Host "EIPO_CALLBACK_PASSWORD: naya banaya -> $cbFile"
          }
          $cb = [IO.File]::ReadAllText($cbFile).Trim()
        }
      }
      $api["EIPO_CALLBACK_PASSWORD"] = $cb
    }

    foreach ($k in @("DATABASE_URL", "DATABASE_APP_URL", "AUTH_JWKS_URL", "AUTH_ISSUER", "AUTH_AUDIENCE",
        "APP_ENCRYPTION_KEY") + $nse) {
      if ([string]$api[$k] -eq "") { $missing += "api.env: $k" }
    }
    $counts["api.env"] = Write-EnvFile (Join-Path $Tmp "api.env") "# push-env.ps1 se bana. Values kabhi commit/print nahi." $apiKeys $api
    $built["api"] = $api
    if ($kept.Count -gt 0) {
      Write-Host "api.env: in keys par server ki value rakhi (local alag hai; local lena ho to -TakeLocal):"
      foreach ($k in $kept) { Write-Host "  $k" }
    }
  }

  # --- sync.env
  if ($want -contains "sync") {
    $syncKeys = @("SYNC_DATABASE_URL", "EIPO_ENV") + $nse
    $sync = [ordered]@{}
    foreach ($k in $syncKeys) { $sync[$k] = $local[$k] }
    $sync["EIPO_ENV"] = "production"
    foreach ($k in @("SYNC_DATABASE_URL") + $nse) { if ([string]$sync[$k] -eq "") { $missing += "sync.env: $k" } }
    $counts["sync.env"] = Write-EnvFile (Join-Path $Tmp "sync.env") "# push-env.ps1 se bana." $syncKeys $sync
    $built["sync"] = $sync
  }

  # --- allotment.env
  if ($want -contains "allotment") {
    $allotExample = Read-EnvFile (Join-Path $Repo "deploy/allotment.env.example")
    $allotKeys = @($allotExample.Keys)
    $allot = [ordered]@{}
    foreach ($k in $allotKeys) { $allot[$k] = $local[$k] }
    $allot["EIPO_ENV"] = "production"
    foreach ($k in @("DATABASE_APP_URL") + $nse) { if ([string]$allot[$k] -eq "") { $missing += "allotment.env: $k" } }
    $counts["allotment.env"] = Write-EnvFile (Join-Path $Tmp "allotment.env") "# push-env.ps1 se bana." $allotKeys $allot
    $built["allotment"] = $allot
  }

  Write-Host "Local files bani (values nahi dikhayi jaati):"
  foreach ($f in $counts.Keys) { Write-Host ("  {0,-14} {1} keys bhari" -f $f, $counts[$f]) }

  if ($missing.Count -gt 0) {
    Write-Host ""
    Write-Host "ROKA: ye zaroori keys khaali hain (backend-go/.env me bharo):"
    foreach ($m in $missing) { Write-Host "  $m" }
    exit 1
  }

  if (-not $remote) {
    Write-Host ""
    Write-Host "Server ko chhua nahi. Farak dekhne ke liye: -Compare -Files api ; bhejne ke liye: -Upload -Files api"
    exit 0
  }

  Write-Host ""
  Write-Host "Server se farak (sirf key ke naam; server ki file <- jo bheji jaayegi):"
  $changes = 0
  foreach ($f in $want) { $changes += (Show-Diff $f $built[$f] $onServer[$f]) }

  if ($Compare -and -not $Upload) {
    Write-Host ""
    Write-Host "Sirf tulna. Server ko kuch nahi bheja."
    exit 0
  }
  if ($changes -eq 0) {
    Write-Host ""
    Write-Host "Koi farak nahi. Server ko kuch nahi bheja."
    exit 0
  }
  if (-not $Yes) {
    $ans = Read-Host "Upar ke badlaav server par likhne hain? 'yes' likho"
    if ($ans -cne "yes") { Write-Host "Ruk gaya. Server ko kuch nahi bheja."; exit 1 }
  }

  # ---------------------------------------------------------------- server
  $list = ($want -join " ")
  Write-Host ""
  Write-Host "1/4 ssh: /etc/ipo-kasauti jaanch + ~/ipo-env-tmp (700)"
  Invoke-Native "ssh (jaanch)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server 'sudo -n test -d /etc/ipo-kasauti || { echo /etc/ipo-kasauti nahi, pehle install.sh chalao; exit 3; }; rm -rf ~/ipo-env-tmp && install -d -m 700 ~/ipo-env-tmp' }

  Write-Host "2/4 scp: $list -> ~/ipo-env-tmp/"
  $paths = @($want | ForEach-Object { Join-Path $Tmp "$_.env" })
  Invoke-Native "scp" { scp -q -o BatchMode=yes -o ConnectTimeout=15 @paths "${Server}:ipo-env-tmp/" }

  Write-Host "3/4 ssh: purani file ka backup (/var/backups/ipo-kasauti), phir sudo install -m 600 root:root"
  $cmd = 'set -e; ts=$(date -u +%Y%m%d-%H%M%S); sudo -n install -d -m 700 /var/backups/ipo-kasauti; for f in ' + $list +
    '; do p=/etc/ipo-kasauti/$f.env; if sudo -n test -f $p; then sudo -n cp -p $p /var/backups/ipo-kasauti/$f.env.$ts; fi; sudo -n install -m 600 -o root -g root ~/ipo-env-tmp/$f.env $p; done; rm -rf ~/ipo-env-tmp'
  Invoke-Native "ssh (install)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server $cmd }

  Write-Host "4/4 server par haal (values nahi):"
  $cmd = 'for f in ' + $list + '; do p=/etc/ipo-kasauti/$f.env; n=$(sudo -n grep -cE ''^[A-Z0-9_]+=.+'' $p || true); s=$(sudo -n stat -c ''%n %A %U:%G'' $p); echo $s keys bhari: $n; done; test ! -e ~/ipo-env-tmp && echo ipo-env-tmp mita diya'
  Invoke-Native "ssh (haal)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server $cmd }
  Write-Host "Service restart NAHI hui. Nayi api.env lagu karne ke liye: sudo systemctl restart ipo-api (jab NSE ka koi kaam beech me na ho)."
} finally {
  if (Test-Path $Tmp) { Remove-Item -Recurse -Force $Tmp }
  if (-not (Test-Path $Tmp)) { Write-Host "Local temp folder mita diya." }
}
