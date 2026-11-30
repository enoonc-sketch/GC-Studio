Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$BuildRoot = Join-Path $RepoRoot "build"
$EngineBuildDir = Join-Path $BuildRoot "engine"
$BackendBinDir = Join-Path $BuildRoot "backend"

Write-Host "=== [1/3] Building C++20 Engine (DLL) ===" -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $EngineBuildDir | Out-Null
cmake -S (Join-Path $RepoRoot "engine") -B $EngineBuildDir
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
cmake --build $EngineBuildDir --config Release
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "=== [2/3] Building Go Backend ===" -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $BackendBinDir | Out-Null
Push-Location (Join-Path $RepoRoot "backend")
try {
    go build -o (Join-Path $BackendBinDir "gcstudio.exe") ./cmd/gcstudio
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    go build ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== [3/3] Building Vue 3 + TS Frontend ===" -ForegroundColor Cyan
Push-Location (Join-Path $RepoRoot "frontend")
try {
    if (-not (Test-Path "node_modules")) {
        npm install
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    npm run build
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== Build finished successfully ===" -ForegroundColor Green