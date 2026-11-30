Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$VersionFile = Join-Path $RepoRoot "VERSION"
if (-not (Test-Path $VersionFile)) {
    Write-Error "VERSION file not found at $VersionFile"
    exit 1
}
$AppVersion = (Get-Content $VersionFile -Raw).Trim()
if ([string]::IsNullOrWhiteSpace($AppVersion)) {
    Write-Error "VERSION file is empty"
    exit 1
}

$BuildRoot = Join-Path $RepoRoot "build"
$EngineBuildDir = Join-Path $BuildRoot "engine"
$StagingDir = Join-Path $BuildRoot "staging"
$InstallerOutDir = Join-Path $BuildRoot "installer"
$IssPath = Join-Path $RepoRoot "installer\windows\installer.iss"

Write-Host "=== GC Studio Offline Installer Build (v$AppVersion) ===" -ForegroundColor Cyan

# 1. Build C++20 Engine DLL
Write-Host "[1/6] Building C++20 Engine DLL..." -ForegroundColor Cyan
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

# 2. Build Go Backend (no cgo) & Launcher
Write-Host "[2/6] Building Go Backend & Launcher (CGO_ENABLED=0)..." -ForegroundColor Cyan
if (Test-Path $StagingDir) {
    Remove-Item -Recurse -Force $StagingDir
}
New-Item -ItemType Directory -Force -Path $StagingDir | Out-Null

$env:CGO_ENABLED = "0"
Push-Location (Join-Path $RepoRoot "backend")
try {
    go build -o (Join-Path $StagingDir "gcstudio.exe") ./cmd/gcstudio
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Push-Location (Join-Path $RepoRoot "launcher")
try {
    go build -o (Join-Path $StagingDir "gcstudio-launcher.exe") .
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

# 3. Build Frontend static bundle
Write-Host "[3/6] Building Frontend static bundle..." -ForegroundColor Cyan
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

# 4. Stage artifacts
Write-Host "[4/6] Staging release artifacts..." -ForegroundColor Cyan
Copy-Item $DllPath (Join-Path $StagingDir "gc_engine.dll")
Copy-Item $VersionFile (Join-Path $StagingDir "VERSION")
$FrontendStageDir = Join-Path $StagingDir "frontend\dist"
New-Item -ItemType Directory -Force -Path $FrontendStageDir | Out-Null
Copy-Item -Recurse -Force (Join-Path $RepoRoot "frontend\dist\*") $FrontendStageDir

# 5. Locate Inno Setup Compiler (ISCC.exe) and compile installer
Write-Host "[5/6] Compiling Inno Setup installer..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $InstallerOutDir | Out-Null

$IsccCandidates = @(
    (Get-Command iscc.exe -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -ErrorAction SilentlyContinue),
    "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
    "C:\Program Files\Inno Setup 6\ISCC.exe"
)
$Iscc = $IsccCandidates | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
if (-not $Iscc) {
    Write-Error "Inno Setup 6 (ISCC.exe) not found. Install Inno Setup 6 or add ISCC.exe to PATH."
    exit 1
}

& $Iscc "/DMyAppVersion=$AppVersion" $IssPath
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$InstallerExe = Join-Path $InstallerOutDir "GC-Studio-Setup-$AppVersion-x64.exe"
if (-not (Test-Path $InstallerExe)) {
    Write-Error "Expected installer not found at $InstallerExe"
    exit 1
}

# Enforce D4 size limit (<= 200 MB)
$SizeBytes = (Get-Item $InstallerExe).Length
$SizeMB = [Math]::Round($SizeBytes / 1MB, 2)
Write-Host "Installer built: $InstallerExe ($SizeMB MB)" -ForegroundColor Green
if ($SizeBytes -gt (200MB)) {
    Write-Error "Installer exceeds D4 200 MB limit: $SizeMB MB"
    exit 1
}

# 6. Compute SHA-256 checksum and write .sha256 file alongside installer
Write-Host "[6/6] Computing SHA-256 checksum..." -ForegroundColor Cyan
$Hash = (Get-FileHash -Algorithm SHA256 -Path $InstallerExe).Hash.ToLowerInvariant()
$FileName = Split-Path -Leaf $InstallerExe
$ShaFile = "$InstallerExe.sha256"
"$Hash  $FileName" | Set-Content -Path $ShaFile -Encoding ascii

Write-Host "SHA-256 written to: $ShaFile" -ForegroundColor Green
Write-Host "$Hash  $FileName"
Write-Host "=== Installer build completed ===" -ForegroundColor Green
