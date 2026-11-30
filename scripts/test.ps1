Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$BuildRoot = Join-Path $RepoRoot "build"

Write-Host "=== [1/3] Checking Engine DLL artifact ===" -ForegroundColor Cyan
$DllCandidates = @(
    (Join-Path $BuildRoot "engine\Release\gc_engine.dll"),
    (Join-Path $BuildRoot "engine\gc_engine.dll")
)
$FoundDll = $DllCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $FoundDll) {
    Write-Error "gc_engine.dll not found under build\engine. Run .\scripts\build.ps1 first."
    exit 1
}
Write-Host "Found DLL: $FoundDll"

Write-Host "=== [2/3] Running Go tests ===" -ForegroundColor Cyan
Push-Location (Join-Path $RepoRoot "backend")
try {
    go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== [3/3] Checking Frontend dist output ===" -ForegroundColor Cyan
$FrontendDist = Join-Path $RepoRoot "frontend\dist\index.html"
if (-not (Test-Path $FrontendDist)) {
    Write-Error "frontend\dist\index.html not found. Run .\scripts\build.ps1 first."
    exit 1
}
Write-Host "Found Frontend build: $FrontendDist"

Write-Host "=== B0.1 smoke checks passed ===" -ForegroundColor Green