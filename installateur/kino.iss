; Programme d'installation de Kino Player pour Windows (Inno Setup 6) : l'appli pour regarder.
; (Kino Serveur, lui, a son propre installateur : kino-serveur.iss.)
; Fabriquer : appli\ construite (flutter build windows --release), puis
;   "%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe" installateur\kino.iss
; Résultat : dist\Installer Kino Player <version>.exe
; Installation pour l'utilisateur seulement : pas besoin d'être administrateur.

#define Version "0.11.16"
#define Appli "..\appli\build\windows\x64\runner\Release"

[Setup]
AppId={{F56933F8-06E5-4D45-A81E-EAA5FE834711}
AppName=Kino Player
AppVersion={#Version}
AppPublisher=Kino (maison)
DefaultDirName={autopf}\Kino
DefaultGroupName=Kino Player
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir=..\dist
OutputBaseFilename=Installer Kino Player {#Version}
SetupIconFile=..\appli\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\kino.exe
UninstallDisplayName=Kino Player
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

[InstallDelete]
; Les raccourcis d'avant le nom « Kino Player »
Type: files; Name: "{userprograms}\Kino\Kino.lnk"
Type: files; Name: "{userprograms}\Kino\Désinstaller Kino.lnk"
Type: dirifempty; Name: "{userprograms}\Kino"
Type: files; Name: "{userdesktop}\Kino.lnk"

[Icons]
Name: "{group}\Kino Player"; Filename: "{app}\kino.exe"
Name: "{group}\Désinstaller Kino Player"; Filename: "{uninstallexe}"
Name: "{userdesktop}\Kino Player"; Filename: "{app}\kino.exe"; Tasks: bureau

[Run]
Filename: "{app}\kino.exe"; Description: "Lancer Kino Player"; Flags: nowait postinstall skipifsilent
; Mise à jour depuis Kino (installation silencieuse) : on rouvre Kino tout seul.
Filename: "{app}\kino.exe"; Flags: nowait skipifnotsilent
