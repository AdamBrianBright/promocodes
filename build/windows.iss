; The installer and the in-place updater use the same per-user executable.
[Setup]
#ifdef SignRelease
SignTool=PromocodesSigner
SignedUninstaller=yes
#endif
AppId=com.adambrianbright.promocodes
AppName=Promocodes
AppVersion={#ReleaseVersion}
VersionInfoVersion={#NumericVersion}.0
VersionInfoProductVersion={#NumericVersion}.0
VersionInfoTextVersion={#ReleaseVersion}
AppPublisher=AdamBrianBright
AppPublisherURL=https://github.com/AdamBrianBright/promocodes
AppUpdatesURL=https://github.com/AdamBrianBright/promocodes/releases
DefaultDirName={localappdata}\Programs\Promocodes
PrivilegesRequired=lowest
ArchitecturesAllowed={#Platform}
ArchitecturesInstallIn64BitMode={#Platform}
DisableProgramGroupPage=yes
UninstallDisplayIcon={app}\{#ExeName}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
RestartApplications=no

[Files]
Source: "{#PayloadDir}\{#ExeName}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\Promocodes"; Filename: "{app}\{#ExeName}"

[Run]
Filename: "{app}\{#ExeName}"; Description: "Launch Promocodes"; Flags: nowait postinstall skipifsilent

[Code]
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  RunKey, Command, Exe: String;
begin
  if CurUninstallStep = usUninstall then begin
    RunKey := 'Software\Microsoft\Windows\CurrentVersion\Run';
    Exe := ExpandConstant('{app}\{#ExeName}');
    if RegQueryStringValue(HKCU, RunKey, 'promocodes', Command) then
      if (CompareText(Command, Exe + ' --login') = 0) or
         (CompareText(Command, '"' + Exe + '" --login') = 0) then
        RegDeleteValue(HKCU, RunKey, 'promocodes');
  end;
end;
