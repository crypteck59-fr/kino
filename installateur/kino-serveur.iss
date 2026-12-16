; Programme d'installation de Kino Serveur pour Windows (Inno Setup 6).
; Fabriquer (depuis serveur\) :
;   go build -tags serveurpc -trimpath -ldflags "-H windowsgui -s -w" -o "..\dist\serveur-windows\Kino Serveur.exe" .
;   (dist\serveur-windows\outils\ : ffmpeg.exe, ffprobe.exe, mutool.exe + licences, hors git)
;   puis "%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe" installateur\kino-serveur.iss
; Résultat : dist\Installer Kino Serveur <version>.exe
; Droits administrateur une fois : pour ouvrir le pare-feu Windows (sinon la télé ne voit pas le PC).
; Le serveur, lui, tourne avec le compte de l'utilisateur : données dans %LOCALAPPDATA%\Kino Serveur.

#define Version "0.11.8"
#define Serveur "..\dist\serveur-windows"

[Setup]
AppId={{6B0E2C4A-4E8F-4C1B-9D3A-7A5E1F2B9C80}
AppName=Kino Serveur
AppVersion={#Version}
AppPublisher=Kino (maison)
DefaultDirName={autopf}\Kino Serveur
DefaultGroupName=Kino Serveur
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\dist
OutputBaseFilename=Installer Kino Serveur {#Version}
SetupIconFile=..\appli\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\Kino Serveur.exe
UninstallDisplayName=Kino Serveur
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=force
RestartApplications=no
UsedUserAreasWarning=no

[Languages]
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"

[Messages]
fr.WelcomeLabel2=Kino Serveur range tes films, tes séries et tes BD (sur ce PC ou sur un NAS) et les envoie aux applis Kino Player de la maison.%n%nAprès l'installation, une page s'ouvre dans ton navigateur pour choisir tes dossiers.

[Tasks]
Name: "demarrage"; Description: "Démarrer Kino Serveur avec Windows (conseillé)"; GroupDescription: "Démarrage :"
Name: "public"; Description: "Autoriser aussi Kino quand Windows classe le réseau de la maison en « public » (conseillé si la télé ne trouve pas le PC)"; GroupDescription: "Réseau :"

[Files]
Source: "{#Serveur}\Kino Serveur.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Serveur}\outils\*"; DestDir: "{app}\outils"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Kino Serveur"; Filename: "{app}\Kino Serveur.exe"
Name: "{group}\Désinstaller Kino Serveur"; Filename: "{uninstallexe}"
Name: "{commonstartup}\Kino Serveur"; Filename: "{app}\Kino Serveur.exe"; Tasks: demarrage

[Run]
; Le pare-feu : on retire l'ancienne règle puis on ouvre Kino (vidéos + découverte par les applis).
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall delete rule name=""Kino Serveur"""; Flags: runhidden
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall add rule name=""Kino Serveur"" dir=in action=allow program=""{app}\Kino Serveur.exe"" enable=yes profile=private,domain"; Flags: runhidden; Tasks: not public
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall add rule name=""Kino Serveur"" dir=in action=allow program=""{app}\Kino Serveur.exe"" enable=yes profile=any"; Flags: runhidden; Tasks: public
; Lancer Kino Serveur avec le compte de l'utilisateur (pas en administrateur) : la page des réglages s'ouvre au premier démarrage.
Filename: "{app}\Kino Serveur.exe"; Description: "Lancer Kino Serveur et choisir mes dossiers"; Flags: nowait postinstall runasoriginaluser skipifsilent
Filename: "{app}\Kino Serveur.exe"; Flags: nowait runasoriginaluser skipifnotsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM ""Kino Serveur.exe"""; Flags: runhidden; RunOnceId: "ArretKino"
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall delete rule name=""Kino Serveur"""; Flags: runhidden; RunOnceId: "PareFeuKino"

; Les données (réglages, affiches, progression) restent dans %LOCALAPPDATA%\Kino Serveur : une réinstallation les retrouve.
