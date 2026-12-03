; Inno Setup script for LibreGate Windows Installer
; Build via: iscc /DAppVersion=0.6.0 /DBinaryPath=dist\libregate.exe /DOutputDir=dist packaging\windows\libregate.iss

#ifndef AppVersion
  #define AppVersion "0.6.0"
#endif
#ifndef BinaryPath
  #define BinaryPath "..\..\dist\libregate.exe"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif

[Setup]
AppId={{8C7E5F44-3A2C-4F62-9F8D-4A21B2E0D61E}
AppName=LibreGate
AppVersion={#AppVersion}
AppVerName=LibreGate {#AppVersion}
AppPublisher=LibreGate Contributors
AppPublisherURL=https://github.com/zrebar/LibreGate
AppSupportURL=https://github.com/zrebar/LibreGate/issues
AppUpdatesURL=https://github.com/zrebar/LibreGate/releases
DefaultDirName={autopf}\LibreGate
DefaultGroupName=LibreGate
DisableProgramGroupPage=yes
LicenseFile=..\..\LICENSE
OutputDir={#OutputDir}
OutputBaseFilename=LibreGate-v{#AppVersion}-windows-amd64-setup
SetupIconFile=..\..\assets\icon.ico
UninstallDisplayIcon={app}\libregate.exe
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#BinaryPath}"; DestDir: "{app}"; DestName: "libregate.exe"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\LibreGate"; Filename: "{app}\libregate.exe"
Name: "{autodesktop}\LibreGate"; Filename: "{app}\libregate.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\libregate.exe"; Description: "{cm:LaunchProgram,LibreGate}"; Flags: nowait postinstall skipifsilent
