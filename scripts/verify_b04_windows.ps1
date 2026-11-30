Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$EngineBuildDir = Join-Path $RepoRoot "build\engine"

Write-Host "=== [1/4] Building C++20 Engine DLL + Spike Test ===" -ForegroundColor Cyan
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
Write-Host "Found DLL: $DllPath"

$CppTestCandidates = @(
    (Join-Path $EngineBuildDir "Release\gc_engine_spike_test.exe"),
    (Join-Path $EngineBuildDir "gc_engine_spike_test.exe")
)
$CppTestBin = $CppTestCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $CppTestBin) {
    Write-Error "gc_engine_spike_test.exe not found under $EngineBuildDir"
    exit 1
}

Write-Host "=== [2/4] Running C++ Native 100k Array Spike Test ===" -ForegroundColor Cyan
& $CppTestBin
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "=== [3/4] Running Go Vet & LazyDLL 100k Array Spike Test ===" -ForegroundColor Cyan
Push-Location (Join-Path $RepoRoot "backend")
try {
    $env:GCSTUDIO_ENGINE_DLL = $DllPath
    go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go test -v ./internal/engineclient -run "TestProcessArrayValidation|TestLargeArraySpike100k|TestClient"
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "=== [4/4] Running Go LazyDLL 100k Array Benchmark ===" -ForegroundColor Cyan
    go test -v -run "^$" -bench=BenchmarkProcessArray100k -benchmem ./internal/engineclient
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "=== B0.4 Windows real-machine verification PASSED ===" -ForegroundColor Green
