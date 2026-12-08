<#
.SYNOPSIS
  Local backend-go/.env se server ki /etc/ipo-kasauti/{api,sync,allotment}.env banana aur bhejna.

.DESCRIPTION
  Koi secret kabhi screen/log par nahi aata: sirf key ke NAAM aur ginti.

  Bina -Upload: temp folder me teeno files banata hai, har file me kitni keys bhari hain aur kaunsi
  zaroori key khaali hai (sirf naam) dikhata hai, phir temp mita deta hai. Server ko nahi chhuta.

  -Upload: wahi files banakar
    1. ssh: /etc/ipo-kasauti hai ya nahi (install.sh pehle chali ho), ~/ipo-env-tmp (700) banao
    2. scp: teeno files ~/ipo-env-tmp/ me
    3. ssh: sudo install -m 600 -o root -g root -> /etc/ipo-kasauti/, phir ~/ipo-env-tmp mitao
    4. ssh: server par har file ka naam, permission, bhari keys ki ginti
  Local temp folder hamesha mitaya jaata hai (error par bhi).

  Production overrides (api.env): APP_ENV=production, LOG_FORMAT=json, HOST=127.0.0.1, PORT=8000,
  APPLY_ENABLED=false, APPLY_DRY_RUN=true, CANCEL_ENABLED=false, QUEUE_ENABLED=false,
  EIPO_ENV=production, ALLOWED_AUTH_PROVIDERS=google, APPLICATION_NUMBER_PREFIX=AK.
  Kabhi nahi: AUTH_DEV_TOKEN, AUTH_DEV_EMAIL, APPLY_IPOMASTER_FILE.
  sync.env aur allotment.env me bhi EIPO_ENV=production (wahi NSE login teeno me).

  EIPO_CALLBACK_PASSWORD: local .env me na ho to naya 24-akshar random banta hai aur sirf
  C:\Users\adity\ipo-secrets\callback-password.txt me likha jaata hai. api.env me ye KHAALI rehta hai:
  APPLY_ENABLED=false ke saath set ho to API start nahi hoti (config: "needs APPLY_ENABLED=true").
  Apply chalu karte waqt isi file se bharna hai.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1
  powershell -ExecutionPolicy Bypass -File deploy\push-env.ps1 -Upload
#>
param(
  [switch]$Upload,
  [string]$Server = "ubuntu@141.148.194.176",
  [string]$SecretsDir = "C:\Users\adity\ipo-secrets"
)

$ErrorActionPreference = "Stop"
$Repo = Split-Path -Parent $PSScriptRoot
$LocalEnv = Join-Path $Repo "backend-go/.env"

# ---------------------------------------------------------------- helpers (values kabhi print nahi)
function Read-EnvFile([string]$Path) {
  $map = [ordered]@{}
  foreach ($raw in [IO.File]::ReadAllLines($Path)) {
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

# Example file ke keys, kram me (values ke saath: switch defaults).
function Read-ExampleKeys([string]$Path) { return Read-EnvFile $Path }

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

$never = @("AUTH_DEV_TOKEN", "AUTH_DEV_EMAIL", "APPLY_IPOMASTER_FILE")
$apiOverrides = [ordered]@{
  APP_ENV = "production"; LOG_FORMAT = "json"; HOST = "127.0.0.1"; PORT = "8000"
  APPLY_ENABLED = "false"; APPLY_DRY_RUN = "true"; CANCEL_ENABLED = "false"; QUEUE_ENABLED = "false"
  EIPO_ENV = "production"; ALLOWED_AUTH_PROVIDERS = "google"; APPLICATION_NUMBER_PREFIX = "AK"
}
$nse = @("NSE_MEMBER", "NSE_LOGIN_ID", "NSE_PASSWORD")

$Tmp = Join-Path $env:TEMP ("ipo-env-" + [Guid]::NewGuid().ToString("N").Substring(0, 12))
New-Item -ItemType Directory -Path $Tmp | Out-Null
try {
  $missing = @()
  $counts = [ordered]@{}

  # --- api.env
  $apiExample = Read-ExampleKeys (Join-Path $Repo "deploy/api.env.example")
  $apiKeys = @($apiExample.Keys | Where-Object { $never -notcontains $_ })
  $api = [ordered]@{}
  foreach ($k in $apiKeys) {
    if ($local.Contains($k) -and $local[$k] -ne "") { $api[$k] = $local[$k] } else { $api[$k] = $apiExample[$k] }
  }
  foreach ($k in $apiOverrides.Keys) { $api[$k] = $apiOverrides[$k] }

  # Callback password: local ho to wahi, warna naya (sirf secrets file me). api.env me khaali (upar dekho).
  $cbNew = $false
  if (-not ($local.Contains("EIPO_CALLBACK_PASSWORD") -and $local["EIPO_CALLBACK_PASSWORD"] -ne "")) {
    $cbFile = Join-Path $SecretsDir "callback-password.txt"
    if (-not (Test-Path $cbFile)) {
      New-Item -ItemType Directory -Force -Path $SecretsDir | Out-Null
      [IO.File]::WriteAllText($cbFile, (New-RandomPassword 24), (New-Object Text.UTF8Encoding($false)))
      $cbNew = $true
    }
  }
  $api["EIPO_CALLBACK_PASSWORD"] = ""

  foreach ($k in @("DATABASE_URL", "DATABASE_APP_URL", "AUTH_JWKS_URL", "AUTH_ISSUER", "AUTH_AUDIENCE",
      "APP_ENCRYPTION_KEY") + $nse) {
    if ([string]$api[$k] -eq "") { $missing += "api.env: $k" }
  }
  $counts["api.env"] = Write-EnvFile (Join-Path $Tmp "api.env") "# push-env.ps1 se bana. Values kabhi commit/print nahi." $apiKeys $api

  # --- sync.env
  $syncKeys = @("SYNC_DATABASE_URL", "EIPO_ENV") + $nse
  $sync = [ordered]@{}
  foreach ($k in $syncKeys) { $sync[$k] = $local[$k] }
  $sync["EIPO_ENV"] = "production"
  foreach ($k in @("SYNC_DATABASE_URL") + $nse) { if ([string]$sync[$k] -eq "") { $missing += "sync.env: $k" } }
  $counts["sync.env"] = Write-EnvFile (Join-Path $Tmp "sync.env") "# push-env.ps1 se bana." $syncKeys $sync

  # --- allotment.env
  $allotExample = Read-ExampleKeys (Join-Path $Repo "deploy/allotment.env.example")
  $allotKeys = @($allotExample.Keys)
  $allot = [ordered]@{}
  foreach ($k in $allotKeys) { $allot[$k] = $local[$k] }
  $allot["EIPO_ENV"] = "production"
  foreach ($k in @("DATABASE_APP_URL") + $nse) { if ([string]$allot[$k] -eq "") { $missing += "allotment.env: $k" } }
  $counts["allotment.env"] = Write-EnvFile (Join-Path $Tmp "allotment.env") "# push-env.ps1 se bana." $allotKeys $allot

  Write-Host "Local files bani (values nahi dikhayi jaati):"
  foreach ($f in $counts.Keys) { Write-Host ("  {0,-14} {1} keys bhari" -f $f, $counts[$f]) }
  if ($cbNew) { Write-Host "  EIPO_CALLBACK_PASSWORD: naya banaya -> $SecretsDir\callback-password.txt (api.env me khaali)" }
  elseif ($local.Contains("EIPO_CALLBACK_PASSWORD") -and $local["EIPO_CALLBACK_PASSWORD"] -ne "") {
    Write-Host "  EIPO_CALLBACK_PASSWORD: local .env me hai; api.env me khaali (APPLY_ENABLED=false)"
  } else { Write-Host "  EIPO_CALLBACK_PASSWORD: $SecretsDir\callback-password.txt pehle se hai (wahi rakha); api.env me khaali" }

  if ($missing.Count -gt 0) {
    Write-Host ""
    Write-Host "ROKA: ye zaroori keys khaali hain (backend-go/.env me bharo):"
    foreach ($m in $missing) { Write-Host "  $m" }
    exit 1
  }

  if (-not $Upload) {
    Write-Host ""
    Write-Host "Server ko kuch nahi bheja. Bhejne ke liye: -Upload"
    exit 0
  }

  # ---------------------------------------------------------------- server
  Write-Host ""
  Write-Host "1/4 ssh: /etc/ipo-kasauti jaanch + ~/ipo-env-tmp (700)"
  Invoke-Native "ssh (jaanch)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server 'sudo -n test -d /etc/ipo-kasauti || { echo /etc/ipo-kasauti nahi, pehle install.sh chalao; exit 3; }; rm -rf ~/ipo-env-tmp && install -d -m 700 ~/ipo-env-tmp' }

  Write-Host "2/4 scp: teeno files -> ~/ipo-env-tmp/"
  $files = @("api.env", "sync.env", "allotment.env") | ForEach-Object { Join-Path $Tmp $_ }
  Invoke-Native "scp" { scp -q -o BatchMode=yes -o ConnectTimeout=15 @files "${Server}:ipo-env-tmp/" }

  Write-Host "3/4 ssh: sudo install -m 600 root:root -> /etc/ipo-kasauti/, ~/ipo-env-tmp mitao"
  Invoke-Native "ssh (install)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server 'set -e; for f in api sync allotment; do sudo -n install -m 600 -o root -g root ~/ipo-env-tmp/$f.env /etc/ipo-kasauti/$f.env; done; rm -rf ~/ipo-env-tmp' }

  Write-Host "4/4 server par haal (values nahi):"
  Invoke-Native "ssh (haal)" { ssh -o BatchMode=yes -o ConnectTimeout=15 $Server 'for f in api sync allotment; do p=/etc/ipo-kasauti/$f.env; n=$(sudo -n grep -cE ''^[A-Z0-9_]+=.+'' $p || true); s=$(sudo -n stat -c ''%n %A %U:%G'' $p); echo $s keys bhari: $n; done; test ! -e ~/ipo-env-tmp && echo ipo-env-tmp mita diya' }
} finally {
  if (Test-Path $Tmp) { Remove-Item -Recurse -Force $Tmp }
  if (-not (Test-Path $Tmp)) { Write-Host "Local temp folder mita diya." }
}
