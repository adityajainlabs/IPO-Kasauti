<#
.SYNOPSIS
  Windows se linux binaries (api, sync, allotment, eipo-probe) + deploy files ka ek tar.gz.
  -Arch amd64 (default) ya arm64 (jaise Oracle Ampere: server par `uname -m` = aarch64).

.DESCRIPTION
  1. Git tree saaf ho (warna ruk jaata hai; -AllowDirty se chhoot).
  2. go vet ./... aur go test ./... (-SkipTests se chhoot). Koi NSE call nahi.
  3. CGO_ENABLED=0 GOOS=linux GOARCH=<Arch>, -trimpath, version + git commit ldflags se.
  4. dist/ipo-kasauti-<version>-<Arch>.tar.gz: bin/, deploy/ (install.sh, systemd, nginx, *.env.example ...),
     VERSION, SHA256SUMS. Asli .env kabhi andar nahi.

  Version: -Version, warna yyyyMMdd-HHmm-<short sha>.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\build.ps1
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Arch arm64
.EXAMPLE
  .\deploy\build.ps1 -Version 20261210-1000-abc1234 -SkipTests
#>
param(
  [ValidateSet("amd64", "arm64")]
  [string]$Arch = "amd64",
  [string]$Version = "",
  [switch]$SkipTests,
  [switch]$AllowDirty
)

$ErrorActionPreference = "Stop"
$Repo = Split-Path -Parent $PSScriptRoot
$Backend = Join-Path $Repo "backend-go"
$Module = "github.com/adityajainlabs/ipo-kasauti/backend-go"
$Commands = @("api", "sync", "allotment", "eipo-probe")
# Server par jaane wali deploy files (repo ke deploy/ se). Asli env files kabhi nahi.
$DeployFiles = @(
  "install.sh", "rollback.sh", "probe.sh", "smoke-test.sh",
  "api.env.example", "sync.env.example", "allotment.env.example",
  "systemd/ipo-api.service", "systemd/ipo-sync.service", "systemd/ipo-sync.timer",
  "systemd/ipo-allotment.service", "systemd/ipo-allotment.timer",
  "nginx/ipolagao-api.conf", "nginx/ipolagao-api.http.conf"
)

function Invoke-Checked([string]$What, [scriptblock]$Block) {
  & $Block
  if ($LASTEXITCODE -ne 0) { throw "$What fail hua (exit $LASTEXITCODE)" }
}

Push-Location $Repo
try {
  $dirty = git status --porcelain
  if ($dirty -and -not $AllowDirty) {
    throw "Git tree saaf nahi (commit karo ya -AllowDirty). Binary me wahi code jaaye jo commit me hai."
  }
  $commit = (git rev-parse HEAD).Trim()
  $short = (git rev-parse --short HEAD).Trim()
  if ($dirty) { $commit = "$commit-dirty" }
  if (-not $Version) { $Version = "{0}-{1}" -f (Get-Date -Format "yyyyMMdd-HHmm"), $short }
  if ($Version -notmatch '^[A-Za-z0-9._-]{1,64}$') { throw "Version me sirf A-Z a-z 0-9 . _ - (max 64)" }

  foreach ($f in $DeployFiles) {
    if (-not (Test-Path (Join-Path $Repo "deploy/$f"))) { throw "deploy/$f nahi mila" }
  }

  Push-Location $Backend
  try {
    if (-not $SkipTests) {
      Write-Host "go vet + go test ..."
      Invoke-Checked "go vet" { go vet ./... }
      Invoke-Checked "go test" { go test ./... }
    }

    $Out = Join-Path $Repo "dist/ipo-kasauti-$Version-$Arch"
    if (Test-Path $Out) { Remove-Item -Recurse -Force $Out }
    New-Item -ItemType Directory -Force (Join-Path $Out "bin") | Out-Null

    $saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
    $env:GOOS = "linux"; $env:GOARCH = $Arch; $env:CGO_ENABLED = "0"
    try {
      $ld = "-s -w -X $Module/internal/buildinfo.Version=$Version -X $Module/internal/buildinfo.Commit=$commit"
      foreach ($c in $Commands) {
        Write-Host "build $c (linux/$Arch)"
        Invoke-Checked "go build $c" { go build -trimpath -ldflags $ld -o (Join-Path $Out "bin/$c") "./cmd/$c" }
      }
    } finally {
      foreach ($k in $saved.Keys) {
        if ($null -eq $saved[$k]) { Remove-Item "env:$k" -ErrorAction SilentlyContinue }
        else { Set-Item "env:$k" $saved[$k] }
      }
    }
  } finally { Pop-Location }

  foreach ($f in $DeployFiles) {
    $dst = Join-Path $Out "deploy/$f"
    New-Item -ItemType Directory -Force (Split-Path -Parent $dst) | Out-Null
    # LF hi rahe (Linux par CRLF wali .sh/unit files toot-ti hain).
    $text = [IO.File]::ReadAllText((Join-Path $Repo "deploy/$f")) -replace "`r`n", "`n"
    [IO.File]::WriteAllText($dst, $text, (New-Object Text.UTF8Encoding($false)))
  }

  $utf8 = New-Object Text.UTF8Encoding($false)
  [IO.File]::WriteAllText((Join-Path $Out "VERSION"), "version=$Version`ncommit=$commit`narch=$Arch`n", $utf8)
  $sums = foreach ($c in $Commands) {
    $h = (Get-FileHash -Algorithm SHA256 (Join-Path $Out "bin/$c")).Hash.ToLower()
    "$h  bin/$c"
  }
  [IO.File]::WriteAllText((Join-Path $Out "SHA256SUMS"), (($sums -join "`n") + "`n"), $utf8)

  $Tar = Join-Path $Repo "dist/ipo-kasauti-$Version-$Arch.tar.gz"
  if (Test-Path $Tar) { Remove-Item -Force $Tar }
  Invoke-Checked "tar" { tar.exe -C (Join-Path $Repo "dist") -czf $Tar "ipo-kasauti-$Version-$Arch" }

  Write-Host ""
  Write-Host "Ban gaya: $Tar"
  Write-Host "version $Version  commit $commit  arch linux/$Arch"
  Write-Host "Server par: scp `"$Tar`" ubuntu@<server>:~/   (docs/deploy.md)"
} finally { Pop-Location }
