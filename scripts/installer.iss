#ifndef ProductVersion
  #error ProductVersion must be provided by build.mjs
#endif
#ifndef ProductExe
  #error ProductExe must be provided by build.mjs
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
UninstallDisplayIcon={app}\ServerBox.exe
CloseApplications=no
RestartApplications=no
SetupLogging=yes

[Files]
Source: "{#ProductExe}"; DestDir: "{app}"; DestName: "ServerBox.exe"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\ServerBox"; Filename: "{app}\ServerBox.exe"
Name: "{userprograms}\卸载 ServerBox"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\ServerBox.exe"; Description: "启动 ServerBox"; Flags: nowait postinstall skipifsilent unchecked

[Code]
function InitializeSetup(): Boolean;
begin
  MsgBox('安装前请退出所有 ServerBox 工作区，并断开 SSH 连接。安装器不会自动关闭程序。卸载会保留用户配置和加密凭据。', mbInformation, MB_OK);
  Result := True;
end;
