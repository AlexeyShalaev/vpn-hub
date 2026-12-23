; Installer of the app for Windows, built by tool/build_windows.sh with Inno Setup.
; The version and the folder of the build come from the command line: /DVersion=… /DBuild=…
[Setup]
AppId={{6F0C1E0B-6C43-4C0E-9C55-56504E487562}
AppName=VPN Hub
AppVersion={#Version}
AppPublisher=VPN Hub
AppPublisherURL=https://github.com/AlexeyShalaev/vpn-hub
VersionInfoVersion={#Version}
DefaultDirName={autopf}\VPN Hub
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
PrivilegesRequired=admin
MinVersion=10.0.17763
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
SetupIconFile=runner\resources\app_icon.ico
UninstallDisplayIcon={app}\vpnhub.exe
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
CloseApplications=force
RestartApplications=no
OutputDir=..\build\windows-setup
OutputBaseFilename=vpn-hub-setup

[Languages]
Name: "ru"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"

[InstallDelete]
Type: filesandordirs; Name: "{app}\data"

[Files]
Source: "{#Build}\*"; DestDir: "{app}"; Flags: recursesubdirs ignoreversion

[Icons]
Name: "{autoprograms}\VPN Hub"; Filename: "{app}\vpnhub.exe"
Name: "{autodesktop}\VPN Hub"; Filename: "{app}\vpnhub.exe"; Tasks: desktopicon

[Registry]
Root: HKLM; Subkey: "Software\Classes\vpnhub"; ValueType: string; ValueData: "URL:VPN Hub"; Flags: uninsdeletekey
Root: HKLM; Subkey: "Software\Classes\vpnhub"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""
Root: HKLM; Subkey: "Software\Classes\vpnhub\DefaultIcon"; ValueType: string; ValueData: "{app}\vpnhub.exe,0"
Root: HKLM; Subkey: "Software\Classes\vpnhub\shell\open\command"; ValueType: string; ValueData: """{app}\vpnhub.exe"" ""%1"""
; the icon next to the clock; can be switched off in the Task Manager
Root: HKLM; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "VPN Hub"; ValueData: """{app}\vpnhub.exe"" --tray"; Flags: uninsdeletevalue

[Run]
Filename: "{app}\vpnhub.exe"; Description: "{cm:LaunchProgram,VPN Hub}"; Flags: postinstall nowait skipifsilent runasoriginaluser

[UninstallRun]
; the icon next to the clock and its helper hold the files of the app
Filename: "{sys}\taskkill.exe"; Parameters: "/F /T /IM vpnhub.exe"; Flags: runhidden waituntilterminated; RunOnceId: "window"
Filename: "{app}\vpnhub-service.exe"; Parameters: "uninstall"; Flags: runhidden waituntilterminated; RunOnceId: "service"
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM vpnhub-service.exe"; Flags: runhidden waituntilterminated; RunOnceId: "helper"

[UninstallDelete]
; keys and the addresses of hubs
Type: filesandordirs; Name: "{commonappdata}\VPN Hub"

[CustomMessages]
ru.ServiceFailed=Не удалось запустить службу VPN Hub. Перезагрузите компьютер и установите приложение ещё раз.
en.ServiceFailed=The VPN Hub service did not start. Restart the computer and install the app again.

[Code]
function Service(Command: String): Boolean;
var
  Code: Integer;
begin
  Result := Exec(ExpandConstant('{app}\vpnhub-service.exe'), Command, '', SW_HIDE, ewWaitUntilTerminated, Code) and (Code = 0);
end;

procedure EndProgram(Name: String);
var
  Code: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM ' + Name, '', SW_HIDE, ewWaitUntilTerminated, Code);
end;

{ the old service holds its own file; an update that the service itself has started cannot close the windows of
  people the usual way }
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  EndProgram('vpnhub.exe');
  if FileExists(ExpandConstant('{app}\vpnhub-service.exe')) and not Service('uninstall') then
    Result := CustomMessage('ServiceFailed');
  EndProgram('vpnhub-service.exe');
end;

procedure CurStepChanged(Step: TSetupStep);
begin
  if (Step = ssPostInstall) and not Service('install') then
    SuppressibleMsgBox(CustomMessage('ServiceFailed'), mbError, MB_OK, IDOK);
end;
