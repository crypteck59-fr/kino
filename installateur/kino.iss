; Programme d'installation de Kino pour Windows (Inno Setup 6).
; Fabriquer : appli\ construite (flutter build windows --release), puis
;   "%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe" installateur\kino.iss
; Résultat : dist\Installer Kino <version>.exe
; Installation pour l'utilisateur seulement : pas besoin d'être administrateur.

#define Version "0.5.4"
#define Appli "..\appli\build\windows\x64\runner\Release"

[Setup]
AppId={{F56933F8-06E5-4D45-A81E-EAA5FE834711}
AppName=Kino
AppVersion={#Version}
AppPublisher=Kino (maison)
DefaultDirName={autopf}\Kino
DefaultGroupName=Kino
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir=..\dist
OutputBaseFilename=Installer Kino {#Version}
SetupIconFile=..\appli\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\kino.exe
UninstallDisplayName=Kino
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=yes

[Languages]
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"

[Tasks]
Name: "bureau"; Description: "Mettre un raccourci sur le Bureau"; GroupDescription: "Raccourcis :"

[Files]
Source: "{#Appli}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Kino"; Filename: "{app}\kino.exe"
Name: "{group}\Désinstaller Kino"; Filename: "{uninstallexe}"
Name: "{userdesktop}\Kino"; Filename: "{app}\kino.exe"; Tasks: bureau

[Run]
Filename: "{app}\kino.exe"; Description: "Lancer Kino"; Flags: nowait postinstall skipifsilent
; Mise à jour depuis Kino (installation silencieuse) : on rouvre Kino tout seul.
Filename: "{app}\kino.exe"; Flags: nowait skipifnotsilent
