param(
    [string]$WebView2SdkDir = $env:WEBVIEW2_SDK_DIR
)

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
$DesktopBuildDir = Join-Path $BuildRoot "desktop"
$StagingDir = Join-Path $BuildRoot "staging"
$InstallerOutDir = Join-Path $BuildRoot "installer"
$IssPath = Join-Path $RepoRoot "installer\windows\installer.iss"

Write-Host "=== GC Studio Offline Installer Build (v$AppVersion) ===" -ForegroundColor Cyan

# 1. Build C++20 Engine DLL
Write-Host "[1/7] Building C++20 Engine DLL..." -ForegroundColor Cyan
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
Write-Host "[2/7] Building Go Backend & Launcher (CGO_ENABLED=0)..." -ForegroundColor Cyan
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

# 3. Build Native Desktop Window (Win32 + WebView2) and stage GC Studio.exe
Write-Host "[3/7] Building Native Desktop Window (GC Studio.exe)..." -ForegroundColor Cyan
if ([string]::IsNullOrWhiteSpace($WebView2SdkDir)) {
    Write-Error "WEBVIEW2_SDK_DIR is required. Pass -WebView2SdkDir <path> or set `$env:WEBVIEW2_SDK_DIR to the Microsoft.Web.WebView2 NuGet package root."
    exit 1
}
$WebView2Header = Join-Path $WebView2SdkDir "build\native\include\WebView2.h"
if (-not (Test-Path $WebView2Header)) {
    Write-Error "WebView2.h not found at $WebView2Header. Check WEBVIEW2_SDK_DIR points to Microsoft.Web.WebView2 package root."
    exit 1
}

New-Item -ItemType Directory -Force -Path $DesktopBuildDir | Out-Null
cmake -S (Join-Path $RepoRoot "desktop") -B $DesktopBuildDir "-DWEBVIEW2_SDK_DIR=$WebView2SdkDir"
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
cmake --build $DesktopBuildDir --config Release
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$DesktopExeCandidates = @(
    (Join-Path $DesktopBuildDir "Release\GC Studio.exe"),
    (Join-Path $DesktopBuildDir "GC Studio.exe")
)
$DesktopExePath = $DesktopExeCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $DesktopExePath) {
    Write-Error "GC Studio.exe not found under $DesktopBuildDir"
    exit 1
}
Copy-Item $DesktopExePath (Join-Path $StagingDir "GC Studio.exe")

$WebView2StaticLib = Join-Path $WebView2SdkDir "build\native\x64\WebView2LoaderStatic.lib"
$WebView2LoaderCandidates = @(
    (Join-Path $DesktopBuildDir "Release\WebView2Loader.dll"),
    (Join-Path $DesktopBuildDir "WebView2Loader.dll")
)
if (-not (Test-Path $WebView2StaticLib)) {
    $WebView2LoaderCandidates += (Join-Path $WebView2SdkDir "build\native\x64\WebView2Loader.dll")
}
$WebView2LoaderPath = $WebView2LoaderCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if ($WebView2LoaderPath) {
    Copy-Item $WebView2LoaderPath (Join-Path $StagingDir "WebView2Loader.dll")
}

# 4. Build Frontend static bundle
Write-Host "[4/7] Building Frontend static bundle..." -ForegroundColor Cyan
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

# 5. Stage artifacts
Write-Host "[5/7] Staging release artifacts..." -ForegroundColor Cyan
Copy-Item $DllPath (Join-Path $StagingDir "gc_engine.dll")
Copy-Item $VersionFile (Join-Path $StagingDir "VERSION")
$FrontendStageDir = Join-Path $StagingDir "frontend\dist"
New-Item -ItemType Directory -Force -Path $FrontendStageDir | Out-Null
Copy-Item -Recurse -Force (Join-Path $RepoRoot "frontend\dist\*") $FrontendStageDir

# 6. Locate Inno Setup Compiler (ISCC.exe) and compile installer
Write-Host "[6/7] Compiling Inno Setup installer..." -ForegroundColor Cyan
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

# 7. Compute SHA-256 checksum and write .sha256 file alongside installer
Write-Host "[7/7] Computing SHA-256 checksum..." -ForegroundColor Cyan
$Hash = (Get-FileHash -Algorithm SHA256 -Path $InstallerExe).Hash.ToLowerInvariant()
$FileName = Split-Path -Leaf $InstallerExe
$ShaFile = "$InstallerExe.sha256"
"$Hash  $FileName" | Set-Content -Path $ShaFile -Encoding ascii

Write-Host "SHA-256 written to: $ShaFile" -ForegroundColor Green
Write-Host "$Hash  $FileName"
Write-Host "=== Installer build completed ===" -ForegroundColor Green
