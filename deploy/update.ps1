<#
.SYNOPSIS
  Server update ek command me (docs/deploy.md "2. Update").

.DESCRIPTION
  1. Git tree saaf, branch main, aur HEAD == origin/main (git fetch ke baad).
  2. Server ki chalu release padhta hai; us commit ke baad aayi nayi migrations dikhata hai, phir
     poochhta hai "nayi migration SQL Editor me chala di?" (y/n). n = yahin ruk.
  3. build.ps1 -Arch arm64 (go vet + go test bhi).
  4. scp tar.gz -> server ~/, wahan kholna + SHA256SUMS jaanch.
  5. install.sh (interactive, ssh -t): har kadam par "yes" aap khud likhte ho.
  6. smoke-test.sh <BaseUrl> server se (3 koshish, 10s gap: restart ke baad API ko samay).
  7. Smoke FAIL = pichhli release par apne aap rollback (rollback.sh --yes), phir smoke dobara, aur batata hai.

  NSE ko kuch nahi: probe/sync/timers ye script nahi chhuti. Env files (/etc/ipo-kasauti) nahi chhuti.
  Migration ye script nahi chalati (wapas bhi nahi hoti): Supabase SQL Editor me aap.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\update.ps1
.EXAMPLE
  .\deploy\update.ps1 -Server ubuntu@1.2.3.4
#>
param(
  [string]$Server = "ubuntu@141.148.194.176",
  [ValidateSet("amd64", "arm64")]
  [string]$Arch = "arm64",
  [string]$BaseUrl = "https://api.ipolagao.com"
)

$ErrorActionPreference = "Stop"
$Repo = Split-Path -Parent $PSScriptRoot
$Opt = "/opt/ipo-kasauti"
$Ssh = @("-o", "BatchMode=yes", "-o", "ConnectTimeout=15")

function Write-Step([string]$Msg) { Write-Host ""; Write-Host "== $Msg" -ForegroundColor Cyan }
function Stop-Update([string]$Msg) {
  Write-Host ""
  Write-Host "ROKA: $Msg" -ForegroundColor Red
  exit 1
}
# Remote command (bina tty). Output lautata hai; exit code $LASTEXITCODE me.
function Invoke-Remote([string]$Cmd) { ssh @Ssh $Server $Cmd }
# Server ki chalu release: @{ Rel = "/opt/.../releases/<v>"; Version = "<v>"; Commit = "<sha>" } (khaali ho sakte hain).
function Get-Current {
  $out = Invoke-Remote ('echo cur=$(readlink ' + $Opt + '/current 2>/dev/null); echo commit=$(sed -n s/^commit=//p ' + $Opt + '/current/VERSION 2>/dev/null)')
  if ($LASTEXITCODE -ne 0) { Stop-Update "ssh $Server nahi chala (key / network dekho)" }
  $r = @{ Rel = ""; Version = ""; Commit = "" }
  foreach ($l in $out) {
    if ($l -match '^cur=(.*)$') { $r.Rel = $Matches[1].Trim() }
    if ($l -match '^commit=(.*)$') { $r.Commit = ($Matches[1].Trim() -replace '-dirty$', '') }
  }
  if ($r.Rel) { $r.Version = $r.Rel.Substring($r.Rel.LastIndexOf('/') + 1) }
  return $r
}
function Invoke-Smoke {
  for ($i = 1; $i -le 3; $i++) {
    if ($i -gt 1) { Write-Host "smoke test dobara ($i/3), 10s baad..."; Start-Sleep -Seconds 10 }
    # Out-Host: output dikhe, par function ki return value me na mile.
    Invoke-Remote "bash $Opt/current/deploy/smoke-test.sh $BaseUrl" | Out-Host
    if ($LASTEXITCODE -eq 0) { return $true }
  }
  return $false
}

if ($BaseUrl -notmatch '^https?://[A-Za-z0-9.:-]+/?$') { Stop-Update "BaseUrl galat: $BaseUrl" }
if ($Server -notmatch '^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+$') { Stop-Update "Server user@host jaisa ho: $Server" }

Push-Location $Repo
try {
  # ------------------------------------------------------------ 1. git
  Write-Step "1/7 git: saaf tree, main, origin/main se match"
  $dirty = git status --porcelain
  if ($dirty) {
    $dirty | Select-Object -First 15 | ForEach-Object { Write-Host "  $_" }
    Stop-Update "git tree saaf nahi (commit / stash karo). Server par wahi jaaye jo main par hai."
  }
  $branch = (git rev-parse --abbrev-ref HEAD).Trim()
  if ($branch -ne "main") { Stop-Update "branch '$branch' hai; main par aao" }
  git fetch --quiet origin main
  if ($LASTEXITCODE -ne 0) { Stop-Update "git fetch origin main fail" }
  $head = (git rev-parse HEAD).Trim()
  $remote = (git rev-parse origin/main).Trim()
  if ($head -ne $remote) {
    Stop-Update "HEAD ($($head.Substring(0,7))) != origin/main ($($remote.Substring(0,7))): pehle git pull --rebase / git push"
  }
  $short = $head.Substring(0, 7)
  Write-Host "ok: main = origin/main = $short"

  # ------------------------------------------------------------ 2. migration
  Write-Step "2/7 server ki chalu release + nayi migrations"
  $prev = Get-Current
  if ($prev.Rel) { Write-Host "server par abhi: $($prev.Version) (commit $($prev.Commit))" }
  else { Write-Host "server par abhi koi release nahi (pehli baar? tab rollback nahi ho payega)" }

  $known = $false
  if ($prev.Commit -match '^[0-9a-f]{7,40}$') {
    # PS 5.1: Stop ke saath native stderr redirect error ban jaata hai; yahan sirf exit code chahiye.
    $ErrorActionPreference = "Continue"
    git cat-file -e "$($prev.Commit)^{commit}" 2>$null
    $known = ($LASTEXITCODE -eq 0)
    $ErrorActionPreference = "Stop"
  }
  if ($known) {
    $migs = git diff --name-only --diff-filter=AM "$($prev.Commit)" HEAD -- supabase/migrations
    if ($migs) {
      Write-Host "Server wale commit ke baad nayi/badli migrations (SQL Editor me kram se):" -ForegroundColor Yellow
      $migs | ForEach-Object { Write-Host "  $_" }
    } else {
      Write-Host "Server wale commit ke baad supabase/migrations me kuch naya nahi."
    }
  } else {
    Write-Host "Server ka commit local git me nahi mila: supabase/migrations khud dekh lo." -ForegroundColor Yellow
  }
  $ans = Read-Host "Nayi migration Supabase SQL Editor me chala di? (y/n)"
  if ($ans.Trim().ToLower() -ne "y") { Stop-Update "pehle migration chalao (ya y likho agar koi nayi nahi). Kuch nahi badla." }

  # ------------------------------------------------------------ 3. build
  Write-Step "3/7 build.ps1 -Arch $Arch"
  $Version = "{0}-{1}" -f (Get-Date -Format "yyyyMMdd-HHmm"), $short
  $Name = "ipo-kasauti-$Version-$Arch"
  & (Join-Path $PSScriptRoot "build.ps1") -Arch $Arch -Version $Version
  $Tar = Join-Path $Repo "dist/$Name.tar.gz"
  if (-not (Test-Path $Tar)) { Stop-Update "$Tar nahi bana" }

  # ------------------------------------------------------------ 4. scp + kholna
  Write-Step "4/7 scp -> ${Server}:~/$Name.tar.gz"
  scp -q @Ssh $Tar "${Server}:"
  if ($LASTEXITCODE -ne 0) { Stop-Update "scp fail. Server par kuch nahi badla." }

  Write-Step "5/7 server par kholna + SHA256SUMS"
  Invoke-Remote "set -e; cd ~; rm -rf $Name; tar -xzf $Name.tar.gz; cd $Name; test -f VERSION; sha256sum --quiet -c SHA256SUMS; echo kholna ok: ~/$Name" | Out-Host
  if ($LASTEXITCODE -ne 0) { Stop-Update "server par tar kholna / checksum fail. Release nahi badli." }

  # ------------------------------------------------------------ 5. install.sh (interactive)
  Write-Step "6/7 install.sh (har kadam par 'yes' aap likhenge)"
  ssh -t -o ConnectTimeout=15 $Server "cd ~/$Name && sudo bash deploy/install.sh"
  $instExit = $LASTEXITCODE
  $NewRel = "$Opt/releases/$Version"
  $now = Get-Current
  if ($now.Rel -ne $NewRel) {
    Stop-Update "install.sh ke baad current = '$($now.Rel)', naya release nahi (install exit $instExit). Smoke/rollback nahi kiya."
  }
  if ($instExit -ne 0) {
    Write-Host "Dhyan: install.sh exit $instExit (beech me ruka?), par current naye release par hai. Smoke test se jaanch." -ForegroundColor Yellow
  }

  # ------------------------------------------------------------ 6. smoke test (+ rollback)
  Write-Step "7/7 smoke test: $BaseUrl"
  Start-Sleep -Seconds 5
  if (Invoke-Smoke) {
    Invoke-Remote "rm -rf ~/$Name ~/$Name.tar.gz" | Out-Null
    Write-Host ""
    Write-Host "Ho gaya: $Version live (pichhla: $(if ($prev.Version) { $prev.Version } else { 'koi nahi' }))." -ForegroundColor Green
    Write-Host "Logs: ssh $Server journalctl -u ipo-api -n 50 --no-pager"
    exit 0
  }

  Write-Host ""
  Write-Host "SMOKE TEST FAIL: $Version" -ForegroundColor Red
  if (-not $prev.Rel -or $prev.Rel -eq $NewRel) {
    Stop-Update "pichhli release nahi, rollback nahi ho sakta. Dekho: ssh $Server journalctl -u ipo-api -n 100 --no-pager"
  }
  Write-Host "Pichhli release $($prev.Version) par apne aap rollback..." -ForegroundColor Yellow
  ssh -t -o ConnectTimeout=15 $Server "sudo bash $NewRel/deploy/rollback.sh $($prev.Version) --yes"
  $rbExit = $LASTEXITCODE
  $after = Get-Current
  if ($rbExit -ne 0 -or $after.Rel -ne $prev.Rel) {
    Stop-Update "ROLLBACK FAIL (exit $rbExit, current = '$($after.Rel)'). Haath se: sudo bash $Opt/current/deploy/rollback.sh $($prev.Version)"
  }
  Start-Sleep -Seconds 5
  $okAfter = Invoke-Smoke
  Write-Host ""
  Write-Host "Rollback ho gaya: current = $($prev.Version). Naya $Version FAIL tha (release dir server par rakhi hai, jaanch ke liye)." -ForegroundColor Yellow
  if ($okAfter) { Write-Host "Purani release par smoke test PASS." -ForegroundColor Green }
  else { Write-Host "Purani release par bhi smoke test FAIL: dikkat code ke bahar hai (env, DB, Nginx, DNS)." -ForegroundColor Red }
  Write-Host "Logs: ssh $Server journalctl -u ipo-api -n 100 --no-pager"
  Write-Host "Dhyan: DB migration wapas NAHI hui (docs/deploy.md 3. Rollback)."
  exit 1
} finally { Pop-Location }
