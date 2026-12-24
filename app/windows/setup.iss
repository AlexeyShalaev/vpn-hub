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
ChangesEnvironment=yes
OutputDir=..\build\windows-setup
OutputBaseFilename=vpn-hub-setup

[Languages]
Name: "ru"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"

[Files]
Source: "{#Build}\*"; DestDir: "{app}"; Flags: recursesubdirs ignoreversion
Source: "..\macos\Runner\Assets.xcassets\AppIcon.appiconset\app_icon_128.png"; DestDir: "{app}\data"; DestName: "message.png"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\VPN Hub"; Filename: "{app}\vpnhub.exe"
Name: "{autodesktop}\VPN Hub"; Filename: "{app}\vpnhub.exe"; Tasks: desktopicon

[Registry]
Root: HKLM; Subkey: "Software\Classes\vpnhub"; ValueType: string; ValueData: "URL:VPN Hub"; Flags: uninsdeletekey
Root: HKLM; Subkey: "Software\Classes\vpnhub"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""
Root: HKLM; Subkey: "Software\Classes\vpnhub\DefaultIcon"; ValueType: string; ValueData: "{app}\vpnhub.exe,0"
Root: HKLM; Subkey: "Software\Classes\vpnhub\shell\open\command"; ValueType: string; ValueData: """{app}\vpnhub.exe"" ""%1"""
; what stands above the messages, see runner/toast.cpp
Root: HKLM; Subkey: "Software\Classes\AppUserModelId\VPNHub.Messages"; ValueType: string; ValueName: "DisplayName"; ValueData: "VPN Hub"; Flags: uninsdeletekey
Root: HKLM; Subkey: "Software\Classes\AppUserModelId\VPNHub.Messages"; ValueType: string; ValueName: "IconUri"; ValueData: "{app}\data\message.png"
; the icon next to the clock; can be switched off in the Task Manager
Root: HKLM; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "VPN Hub"; ValueData: """{app}\vpnhub.exe"" --tray"; Flags: uninsdeletevalue
; the command for the terminal
Root: HKLM; Subkey: "SYSTEM\CurrentControlSet\Control\Session Manager\Environment"; ValueType: expandsz; ValueName: "Path"; ValueData: "{olddata};{app}\cli"; Flags: preservestringtype; Check: NotInPath

[Run]
Filename: "{app}\vpnhub.exe"; Description: "{cm:LaunchProgram,VPN Hub}"; Flags: postinstall nowait skipifsilent runasoriginaluser

[UninstallRun]
; the icon next to the clock and its helper hold the files of the app
Filename: "{sys}\taskkill.exe"; Parameters: "/F /T /IM vpnhub.exe"; Flags: runhidden waituntilterminated; RunOnceId: "window"
Filename: "{app}\vpnhub-service.exe"; Parameters: "uninstall"; Flags: runhidden waituntilterminated; RunOnceId: "service"
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM vpnhub-service.exe"; Flags: runhidden waituntilterminated; RunOnceId: "helper"
; when the program above did not work: without the service Windows drops the rules of "No internet without the VPN" at its next start
Filename: "{sys}\sc.exe"; Parameters: "delete VPNHub"; Flags: runhidden waituntilterminated; RunOnceId: "rules"

[UninstallDelete]
; keys and the addresses of hubs
Type: filesandordirs; Name: "{commonappdata}\VPN Hub"
Type: filesandordirs; Name: "{app}\before*"

[CustomMessages]
ru.ServiceFailed=Не удалось запустить службу VPN Hub. Перезагрузите компьютер и установите приложение ещё раз.
en.ServiceFailed=The VPN Hub service did not start. Restart the computer and install the app again.
ru.FilesBusy=Другая программа не отпускает файлы VPN Hub. Подождите минуту или перезагрузите компьютер и установите приложение ещё раз. Прежняя версия осталась и работает.
en.FilesBusy=Another program does not release the files of VPN Hub. Wait a minute or restart the computer and install the app again. The previous version is still there and works.

[Code]
var
  Before: String; { where the previous version waits until the new one is complete }

const
  Environment = 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';

{ where the folder of the command begins in ";" + Path + ";", or 0 }
function PlaceIn(Path: String): Integer;
begin
  Result := Pos(Lowercase(ExpandConstant(';{app}\cli;')), Lowercase(';' + Path + ';'));
end;

function NotInPath: Boolean;
var
  Path: String;
begin
  Result := RegQueryStringValue(HKEY_LOCAL_MACHINE, Environment, 'Path', Path) and (PlaceIn(Path) = 0);
end;

procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Path: String;
  Place: Integer;
begin
  if (Step <> usUninstall) or not RegQueryStringValue(HKEY_LOCAL_MACHINE, Environment, 'Path', Path) then
    exit;
  Place := PlaceIn(Path);
  if Place = 0 then
    exit;
  Path := ';' + Path;
  Delete(Path, Place, Length(ExpandConstant(';{app}\cli')));
  if Pos(';', Path) = 1 then
    Delete(Path, 1, 1);
  RegWriteExpandStringValue(HKEY_LOCAL_MACHINE, Environment, 'Path', Path);
end;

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

function FilesOf(Dir: String): TStringList;
var
  Found: TFindRec;
begin
  Result := TStringList.Create;
  if FindFirst(Dir + '\*', Found) then
    try
      repeat
        if (Found.Name <> '.') and (Found.Name <> '..') and (Pos('unins', Found.Name) <> 1) and (Pos('before', Found.Name) <> 1) then
          Result.Add(Found.Name);
      until not FindNext(Found);
    finally
      FindClose(Found);
    end;
end;

{ Another program, usually an antivirus, may be reading a file. Such a file can still be moved, but not always
  replaced, and a setup that stops halfway would leave the person without any version. }
function MoveAside: Boolean;
var
  App: String;
  Names: TStringList;
  I, Tries: Integer;
begin
  Result := True;
  App := ExpandConstant('{app}');
  if not DirExists(App) then
    exit;
  Before := App + '\before';
  DelTree(Before + '*', False, True, True);
  while DirExists(Before) do
    Before := Before + '-';
  Result := CreateDir(Before);
  Names := FilesOf(App);
  Tries := 0;
  for I := 0 to Names.Count - 1 do
    while Result and not RenameFile(App + '\' + Names[I], Before + '\' + Names[I]) do begin
      Tries := Tries + 1;
      Result := Tries < 75;
      Log('busy: ' + Names[I]);
      Sleep(200);
    end;
  Names.Free;
end;

procedure PutBack;
var
  App: String;
  Names: TStringList;
  I: Integer;
begin
  App := ExpandConstant('{app}');
  Names := FilesOf(Before);
  for I := 0 to Names.Count - 1 do begin
    DelTree(App + '\' + Names[I], False, True, True);
    if not RenameFile(Before + '\' + Names[I], App + '\' + Names[I]) then
      Log('not put back: ' + Names[I]);
  end;
  Names.Free;
  RemoveDir(Before);
  Before := '';
  if not Service('install') then
    Service('open'); { without the service nobody would open the internet }
end;

{ "leave" keeps the internet closed when the person wants none without the VPN; older versions do not know it.
  An update that the service itself has started cannot close the windows of people the usual way }
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  EndProgram('vpnhub.exe');
  if FileExists(ExpandConstant('{app}\vpnhub-service.exe')) and not Service('leave') and not Service('uninstall') then begin
    Service('install'); { it tries once more, and brings the previous version back }
    Result := CustomMessage('ServiceFailed');
  end;
  EndProgram('vpnhub-service.exe');
  if (Result = '') and not MoveAside then begin
    PutBack;
    Result := CustomMessage('FilesBusy');
  end;
end;

procedure CurStepChanged(Step: TSetupStep);
begin
  if Step <> ssPostInstall then
    exit;
  if Before <> '' then
    DelTree(Before, True, True, True);
  Before := '';
  if not Service('install') then begin
    Service('open');
    SuppressibleMsgBox(CustomMessage('ServiceFailed'), mbError, MB_OK, IDOK);
  end;
end;

{ the setup was stopped, or the disk is full }
procedure DeinitializeSetup;
begin
  if Before <> '' then
    PutBack;
end;
