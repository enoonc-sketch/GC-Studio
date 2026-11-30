Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$EngineBuildDir = Join-Path $RepoRoot "build\engine"

Write-Host "=== [1/3] Building C++20 Engine DLL + All Native Tests ===" -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $EngineBuildDir | Out-Null
cmake -S (Join-Path $RepoRoot "engine") -B $EngineBuildDir
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
cmake --build $EngineBuildDir --config Release
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$DllCandidates = @(
    (Join-Path $EngineBuildDir "Release\gc_engine.dll"),
    (Join-Path $EngineBuildDir "gc_engine.dll")
)
$DllPath = $DllCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $DllPath) {
    Write-Error "gc_engine.dll not found under $EngineBuildDir"
    exit 1
}

Write-Host "=== [2/3] Running Go Vet & Full Backend Unit Tests (including LazyDLL) ===" -ForegroundColor Cyan
Push-Location (Join-Path $RepoRoot "backend")
try {
    $env:GCSTUDIO_ENGINE_DLL = $DllPath
    go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go test -v ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== [3/3] Building Backend Binary ===" -ForegroundColor Cyan
    go build -o (Join-Path $RepoRoot "build\backend\gcstudio.exe") ./cmd/gcstudio
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== B1.4 Windows real-machine verification PASSED ===" -ForegroundColor Green
