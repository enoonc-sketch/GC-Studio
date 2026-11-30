Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$EngineBuildDir = Join-Path $RepoRoot "build\engine"

Write-Host "=== [1/3] Building C++20 Engine DLL + M2 Detector Unit Test ===" -ForegroundColor Cyan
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

$M2TestCandidates = @(
    (Join-Path $EngineBuildDir "Release\gc_engine_m2_test.exe"),
    (Join-Path $EngineBuildDir "gc_engine_m2_test.exe")
)
$M2TestBin = $M2TestCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $M2TestBin) {
    Write-Error "gc_engine_m2_test.exe not found under $EngineBuildDir"
    exit 1
}

Write-Host "=== [2/3] Running C++ M2 Detector Tests (TCD/FID/Lag/Drift/Saturation) ===" -ForegroundColor Cyan
& $M2TestBin
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "=== [3/3] Running Go Vet & LazyDLL M2 Tests ===" -ForegroundColor Cyan
Push-Location (Join-Path $RepoRoot "backend")
try {
    $env:GCSTUDIO_ENGINE_DLL = $DllPath
    go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go test -v ./internal/engineclient -run "TestM2"
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== B1.3 Windows real-machine verification PASSED ===" -ForegroundColor Green
