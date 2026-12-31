#ifndef ProductVersion
  #error ProductVersion must be provided by build.mjs
#endif
#ifndef ProductExe
  #error ProductExe must be provided by build.mjs
#endif
#ifndef ProductGatewayAmd64
  #error ProductGatewayAmd64 must be provided by build.mjs
#endif
#ifndef ProductGatewayArm64
  #error ProductGatewayArm64 must be provided by build.mjs
#endif

[Setup]
AppId={{314773F3-41B1-42ED-96BF-C5841D8A1840}
AppName=ServerBox
AppVersion={#ProductVersion}
AppPublisher=HackMayi
AppPublisherURL=https://github.com/HackMayi/ServerBox
DefaultDirName={localappdata}\Programs\ServerBox
DefaultGroupName=ServerBox
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutputDir}
OutputBaseFilename=ServerBox-v{#ProductVersion}-windows-x64-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
DisableProgramGroupPage=yes
SetupIconFile=..\frontend\src\shared\assets\serverbox.ico
UninstallDisplayIcon={app}\ServerBox.exe
VersionInfoVersion={#ProductVersion}.0
CloseApplications=no
RestartApplications=no
SetupLogging=yes

[Files]
Source: "{#ProductExe}"; DestDir: "{app}"; DestName: "ServerBox.exe"; Flags: ignoreversion
Source: "{#ProductGatewayAmd64}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#ProductGatewayArm64}"; DestDir: "{app}"; Flags: ignoreversion

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; Flags: unchecked

[Icons]
Name: "{userdesktop}\ServerBox"; Filename: "{app}\ServerBox.exe"; Tasks: desktopicon
Name: "{userprograms}\ServerBox"; Filename: "{app}\ServerBox.exe"
Name: "{userprograms}\卸载 ServerBox"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\ServerBox.exe"; Description: "启动 ServerBox"; Flags: nowait postinstall skipifsilent unchecked

Filename: "{app}\ServerBox.exe"; Flags: nowait skipifnotsilent; Check: IsAppUpdate

[Code]
function OpenProcess(Access: Cardinal; InheritHandle: Boolean; PID: Cardinal): THandle;
  external 'OpenProcess@kernel32.dll stdcall';
function WaitForSingleObject(ProcessHandle: THandle; Timeout: Cardinal): Cardinal;
  external 'WaitForSingleObject@kernel32.dll stdcall';
function CloseHandle(Handle: THandle): Boolean;
  external 'CloseHandle@kernel32.dll stdcall';

var
  RelocatedExe: String;

function IsAppUpdate(): Boolean;
begin
  Result := StrToIntDef(ExpandConstant('{param:SERVERBOXPID|0}'), 0) > 0;
end;

function InitializeSetup(): Boolean;
var
  Parent: THandle;
begin
  Result := True;
  if IsAppUpdate() then begin
    Parent := OpenProcess($00100000, False, StrToIntDef(ExpandConstant('{param:SERVERBOXPID|0}'), 0));
    if Parent <> 0 then begin
      Result := WaitForSingleObject(Parent, 30000) = 0;
      CloseHandle(Parent);
      if not Result then
        MsgBox('ServerBox 尚未退出，更新已取消。', mbError, MB_OK);
    end;
  end else if not WizardSilent then
    MsgBox('安装前请退出所有 ServerBox 工作区，并断开 SSH 连接。Cursor 等客户端启动的 MCP 进程可以保持运行。卸载会保留用户配置和加密凭据。', mbInformation, MB_OK);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Exe, Old: String;
begin
  Result := '';
  RelocatedExe := '';
  Exe := ExpandConstant('{app}\ServerBox.exe');
  Old := Exe + '.old';
  if FileExists(Old) then
    DeleteFile(Old);
  if not FileExists(Exe) then
    Exit;
  if FileExists(Old) then
    Old := Exe + '.' + GetDateTimeString('yyyymmddhhnnss', #0, #0) + '.old';
  if RenameFile(Exe, Old) then
    RelocatedExe := Old
  else
    Result := '无法替换正在使用的 ServerBox.exe。请退出 ServerBox 后重试。';
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and (RelocatedExe <> '') and FileExists(RelocatedExe) then
    DeleteFile(RelocatedExe);
end;

procedure DeinitializeSetup();
var
  Exe: String;
begin
  Exe := ExpandConstant('{app}\ServerBox.exe');
  if (RelocatedExe <> '') and FileExists(RelocatedExe) and not FileExists(Exe) then
    RenameFile(RelocatedExe, Exe);
end;
