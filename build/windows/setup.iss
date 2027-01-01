; Makes build\bin\ProA-Setup-<version>.exe. Run from the gio-test folder:
;   go build -trimpath -ldflags "-w -s -H windowsgui" -o ..\build\bin\setup\ProA.exe .
;   & "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" ..\build\windows\setup.iss
; After a change of the icon or the version in proa.json, run this first:
;   go run github.com/tc-hib/go-winres@v0.3.3 make --in ..\build\windows\proa.json --arch amd64
#define Version "0.1.3"

[Setup]
; Never change AppId: Windows uses it to see a newer Setup as an update of the same app
AppId={{7D0E5C0B-3C1B-4B7E-9E55-2B4E6B1F9A31}
AppName=ProA
AppVersion={#Version}
AppPublisher=Anamel
AppPublisherURL=https://github.com/AnamelYilma/Productive_tool
VersionInfoVersion={#Version}
DefaultDirName={autopf}\ProA
DisableProgramGroupPage=yes
; For all users of the PC, or only for the current one without an administrator
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog commandline
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
SetupIconFile=proa.ico
WizardSmallImageFile=setup-logo.bmp
UninstallDisplayIcon={app}\ProA.exe
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
OutputDir=..\bin
OutputBaseFilename=ProA-Setup-{#Version}

[Tasks]
Name: desktopicon; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

; Earlier names of the app
[InstallDelete]
Type: files; Name: "{app}\TodoCalendar.exe"
Type: files; Name: "{autoprograms}\Todo Calendar.lnk"
Type: files; Name: "{autodesktop}\Todo Calendar.lnk"
Type: files; Name: "{app}\MyProductive.exe"
Type: files; Name: "{autoprograms}\My Productive.lnk"
Type: files; Name: "{autodesktop}\My Productive.lnk"

[Files]
Source: "..\bin\setup\ProA.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\ProA"; Filename: "{app}\ProA.exe"
Name: "{autodesktop}\ProA"; Filename: "{app}\ProA.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\ProA.exe"; Description: "{cm:LaunchProgram,ProA}"; Flags: nowait postinstall skipifsilent

; The tasks are in %APPDATA%\TodoCalendarGio of each user. Uninstalling leaves them there on purpose.
