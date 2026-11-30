; GC Studio Windows 64-bit Offline Installer (Inno Setup 6)
; Frozen decisions enforced:
;   - D2: Local-only (127.0.0.1), uses Windows 11 built-in WebView2 Runtime (NOT bundled).
;   - D4: 64-bit install to Program Files\GC Studio (NOT Program Files (x86)), Start Menu, Uninstaller, <= 200 MB.
;   - Zero internet dependency during install/runtime; no Python/Node/Git/Docker required.
;   - SQLite schema migrations + 30 seed columns are embedded in gcstudio.exe and initialized on first launch.

#ifndef MyAppVersion
  #define MyAppVersion "0.1.0"
#endif

#define MyAppName "GC Studio"
#define MyAppPublisher "GC Studio Project"
#define MyAppExeName "gcstudio-launcher.exe"
#define MyStagingDir "..\..\build\staging"
#define MyOutputDir "..\..\build\installer"

[Setup]
AppId={{8E9E4C5A-6E2F-4F49-8C91-3D9D6B5F2B01}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyAppPublisher}
; 64-bit only -> {autopf} resolves to C:\Program Files\GC Studio
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DefaultDirName={autopf}\{#MyAppName}
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
OutputDir={#MyOutputDir}
OutputBaseFilename=GC-Studio-Setup-{#MyAppVersion}-x64
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=admin
UninstallDisplayName={#MyAppName} {#MyAppVersion}
UninstallDisplayIcon={app}\{#MyAppExeName}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
; Backend, native C++20 engine DLL, and Launcher
Source: "{#MyStagingDir}\gcstudio.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MyStagingDir}\gc_engine.dll"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MyStagingDir}\gcstudio-launcher.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MyStagingDir}\VERSION"; DestDir: "{app}"; Flags: ignoreversion
; Offline frontend static bundle (Vue 3 + local ECharts, zero CDN)
Source: "{#MyStagingDir}\frontend\dist\*"; DestDir: "{app}\frontend\dist"; Flags: ignoreversion recursesubdirs createallsubdirs

[Dirs]
; Writable local data directory for SQLite DB, backups, logs, and launcher state
Name: "{app}\data"; Permissions: users-modify

[Icons]
Name: "{group}\{#MyAppName} (Start Backend)"; Filename: "{app}\{#MyAppExeName}"; Parameters: "start -bin ""{app}\gcstudio.exe"" -addr 127.0.0.1:18080 -config ""{app}\data\config.json"" -state ""{app}\data\launcher.state.json"""; WorkingDir: "{app}"
Name: "{group}\{#MyAppName} (Open Editor)"; Filename: "http://127.0.0.1:18080/"
Name: "{group}\{#MyAppName} (Stop Backend)"; Filename: "{app}\{#MyAppExeName}"; Parameters: "stop -state ""{app}\data\launcher.state.json"""; WorkingDir: "{app}"
Name: "{group}\{cm:UninstallProgram,{#MyAppName}}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Parameters: "start -bin ""{app}\gcstudio.exe"" -addr 127.0.0.1:18080 -config ""{app}\data\config.json"" -state ""{app}\data\launcher.state.json"""; WorkingDir: "{app}"; Tasks: desktopicon

[UninstallRun]
; Ensure backend is stopped cleanly before uninstalling so no orphan process or file lock remains
Filename: "{app}\{#MyAppExeName}"; Parameters: "stop -state ""{app}\data\launcher.state.json"""; Flags: runhidden skipifdoesntexist; RunOnceId: "StopGCStudioBackend"

[UninstallDelete]
Type: files; Name: "{app}\data\launcher.state.json"
Type: dirifempty; Name: "{app}\data"
Type: dirifempty; Name: "{app}"
