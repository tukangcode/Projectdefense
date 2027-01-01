<#
.SYNOPSIS
  Cross-compile Kukar Civil Defense for Linux and build a deployable zip.

.EXAMPLE
  .\deploy\build-linux.ps1
  .\deploy\build-linux.ps1 -Arch arm64 -Version 0.4.0
#>
param(
    [ValidateSet('amd64', 'arm64')]
    [string]$Arch = 'amd64',
    [string]$Version = 'dev'
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
Set-Location $repo

$stage = Join-Path $repo "dist\kcd-linux-$Arch"
$zip = Join-Path $repo "dist\kcd-linux-$Arch-$Version.zip"

if (-not (Test-Path 'web/static/vendor/versions.json')) {
    python scripts/vendor_assets.py
    if ($LASTEXITCODE -ne 0) { throw "local UI asset preparation failed" }
}

Write-Host "==> build (GOOS=linux GOARCH=$Arch, CGO off)"
$env:GOOS = 'linux'
$env:GOARCH = $Arch
$env:CGO_ENABLED = '0'
try {
    go build -trimpath -ldflags "-s -w" -o (Join-Path $repo 'kukar-defense-linux') ./cmd/server
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
}
finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

Write-Host "==> stage $stage"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Path $stage | Out-Null

Copy-Item 'kukar-defense-linux' (Join-Path $stage 'kukar-defense-linux')
Copy-Item 'migrations' (Join-Path $stage 'migrations') -Recurse
New-Item -ItemType Directory -Path (Join-Path $stage 'web') | Out-Null
Copy-Item 'web\static' (Join-Path $stage 'web\static') -Recurse

New-Item -ItemType Directory -Path (Join-Path $stage 'deploy') | Out-Null
foreach ($f in 'install.sh', 'Caddyfile', 'kukar-defense.service', '.env.example', 'README.md') {
    Copy-Item (Join-Path 'deploy' $f) (Join-Path $stage "deploy\$f")
}
Copy-Item 'README.md' (Join-Path $stage 'README.md')
Set-Content -Path (Join-Path $stage 'VERSION') -Value $Version -NoNewline

Write-Host "==> zip $zip"
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zip
Remove-Item 'kukar-defense-linux' -Force

$size = [math]::Round((Get-Item $zip).Length / 1MB, 2)
Write-Host "==> done: $zip ($size MB)"
Write-Host "    scp $zip root@vps:/tmp/ && ssh root@vps 'cd /tmp && unzip -o $([IO.Path]::GetFileName($zip)) -d kcd && cd kcd && sudo bash deploy/install.sh'"
