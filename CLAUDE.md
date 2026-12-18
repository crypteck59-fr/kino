# Kino — notes pour Claude Code

Nom de l'appli : **Kino** (choisi le 10/12/2026 ; dossier du projet resté « Mon lecteur », paquet Dart `mon_lecteur`).
Appli de films et séries 100 % maison (plan : `Bureau\Mon lecteur films et séries — plan du projet.pdf`, 06/12/2026).
Le propriétaire n'est pas développeur : expliquer simplement, en français. Commentaires et textes en français.

## Organisation
- `serveur/` : serveur Go (sans cgo, SQLite pur Go `modernc.org/sqlite`). Scan des dossiers (`scan.go`), lecture des noms
  (`noms.go`, tests sur les vrais noms du NAS), fiches TMDB (`tmdb.go`, `identification.go`), analyse ffprobe en tâche de fond
  (`analyse.go` : HDR/Dolby Vision, Atmos, DTS-HD, pistes, chapitres), API JSON (`api.go`), lecture HTTP + remux des ISO (`flux.go`).
  Tests : `go test ./...` (faux TMDB par `TMDB_BASE`).
- **Générique trouvé tout seul** (0.11.18) : `serveur/generique_auto.go` (empreintes du son, comparaison des épisodes d'une saison),
  priorité la plus basse dans `introDe` (intro.go). Changer l'algorithme → monter `empVersion` (tout est recalculé).
- `appli/` : appli Flutter **Kino** (Windows d'abord ; `lib/ecrans/` = écrans, `lib/api.dart` = serveur, `lib/ecrans/lecteur.dart` =
  mpv par media_kit, `libass: true`). Fabrication : `flutter build windows --release` → `appli/build/windows/x64/runner/Release/kino.exe`
  (Flutter dans `%LOCALAPPDATA%\Programslutter`, Visual Studio Build Tools 2022, Mode développeur Windows activé).
  Essais automatiques : variable `KINO_ESSAI="serveur=…;profil=1;film=ID|serie=ID|lire=ID|page=N"` (`lib/essai.dart`),
  captures de la fenêtre par PrintWindow (PowerShell).
- `nas/` : installation sur le NAS (`docker-compose.yml`, `config.exemple.json`, `installer-nas.sh`). `nas/app/lecteur-serveur`
  = binaire Linux fabriqué par `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../nas/app/lecteur-serveur .`
- **Kino Serveur** (0.8.0) : réglages `serveur/reglages.go` + `reglages.html` (route `/reglages`, API `/api/reglages*` hors clé),
  découverte UDP 8097 `decouverte.go`, Windows : `plateau_windows.go` (tag `serveurpc`), `systeme_windows.go` (partages NetShareEnum,
  cmdkey), `netbios.go`. Exe Windows : `go build -tags serveurpc -trimpath -ldflags "-H windowsgui -s -w" -o "../dist/serveur-windows/Kino Serveur.exe" .`,
  `dist/serveur-windows/outils/` (ffmpeg, ffprobe, mutool + licences, hors git), puis `ISCC installateur\kino-serveur.iss`.
  Paquet NAS : `nas-pret/` + binaires `dist/kino-serveur-nas/app/lecteur-serveur-x86_64|aarch64`, zippé dans `dist/`.
  Redémarrage : `a.relancer` + `a.arreter()` (Docker : sortie, `restart: always` relance ; sinon le programme se relance).
- `donnees-test/` (hors git) : essais sur le PC avec les vrais films par le partage `//192.168.1.23/DD Média/...`.

## Où tourne quoi
- Médiathèque : disque `/media/DD Média` du NAS (13 To), dossiers `Films` et `Séries` ; partage SMB `\192.168.1.23\DD Média`.
  `/DATA/Downloads` = téléchargements (radarr/sonarr), pas scanné.
- NAS : dossier `/DATA/AppData/kino/` (`app/`, `data/` avec `config.json` + `lecteur.db` + `images/`), conteneur `kino`
  (alpine + ffmpeg installé au démarrage), port 8097, mémoire limitée à 256 Mo, films montés en lecture seule.
  Lancé par `docker compose -p kino` (sudo = mot de passe du propriétaire). Mise à jour : remplacer `app/lecteur-serveur`
  puis `sudo docker restart kino`.
- **Mylar3** (installé 11/12/2026, pas dans ZimaOS) : `/DATA/AppData/mylar3/` (`config/` = réglages de juillet, `docker-compose.yml`),
  conteneur `mylar3` (linuxserver, root), port 8098 → 8090, `/comics` = `/media/DD Média/Livres` (là où Kino lit), `/downloads` = `/DATA/Downloads`.
  (Re)lancé par `sh /DATA/AppData/installer-mylar3.sh` (en root sur le NAS). Les sources de téléchargement : réglage du propriétaire, pas le nôtre.
- **Ne jamais écraser `data/`** (profils, progression). `config.json` contient la clé TMDB : jamais dans git.

## Règles du serveur
- Une racine illisible (disque débranché) ne retire rien de la base.
- Les films ne sont jamais modifiés ni convertis ; le remux copie les pistes telles quelles.
- `db.SetMaxOpenConns(1)` : toujours fermer un `rows` avant une autre requête.

## Programme d'installation (Windows)
`installateur/kino.iss` = **Kino Player** (Inno Setup 6, installé par winget dans `%LOCALAPPDATA%\Programs\Inno Setup 6`) : après `flutter build windows --release`,
`ISCC.exe installateur\kino.iss` → `dist\Installer Kino Player <version>.exe` (hors git). Installation par utilisateur, sans droits admin,
dans `%LOCALAPPDATA%\Programs\Kino`, raccourcis menu Démarrer + Bureau, désinstallable. Monter `Version` à chaque nouvelle sortie
(et `version` de `serveur/main.go` si le serveur change). Ne jamais changer l'`AppId`.

## Feuille de route
V1 : serveur (fait, à installer sur le NAS) → appli PC Flutter + media_kit (mpv, ISO lus directement). V2 télé (Kotlin/Media3
conseillé pour HDR/DV/passthrough, ISO par `/api/fichiers/{id}/remux`), V3, V4 : voir le plan.

Idées demandées par le propriétaire (à faire plus tard, une par une) :
- **Accès famille par internet** sans Tailscale (refusé) : adresse HTTPS (ex. kino.la-veillee.fr), vrais comptes + anti-force brute. NAS en 10 Gb/s sur Freebox.
  → **Étape 1 faite (0.9.0, 11/12/2026)** : `serveur/internet.go` (porte 127.0.0.1:8099 derrière Caddy du NAS, bloc `kino.la-veillee.fr`
  ajouté au Caddyfile de `/DATA/AppData/livekit/`, sauvegarde `Caddyfile.avant-kino-20261211`), comptes + jetons, appli maison/internet.
  Reste : DNS + rechargement de Caddy (propriétaire), étape 2 (fait avec 1), 3 qualité réduite (Quick Sync), 4 bascule (faite), 5 hors ligne.
- **Lecture** (BD / mangas / comics / webtoons) : **étape 1 faite (0.7.0, 11/12/2026)** : `serveur/livres.go`, `pages.go`, `lecture_api.go`,
  `appli/lib/ecrans/lecture.dart` + `liseuse.dart` (maquettes : `Bureau\Kino - maquettes\Lecture.html`). Bibliothèque Calibre
  `/media/DD Média/Livres` lue sur une copie (jamais modifiée). PDF seulement si `mutool` (mupdf-tools) est dans le conteneur.
  **Étape 2 à faire** : livres en texte (EPUB : police, mode nuit, reprise). Plus tard : zoom au pincement, recherche des BD.
  Essais : `KINO_ESSAI="…;lecture=<cle série>"` ou `liseuse=<id Calibre>`.
- **Appli Ubuntu** pour le PC portable du propriétaire (Flutter Linux, paquet .deb ; lecture par le serveur, pas de SMB direct).
  Pas de Linux sur le PC Windows (WSL non installé) : construire par WSL (admin + redémarrage) ou dans Docker sur le NAS.
- **Appli Android TV faite (0.3.0)** : `flutter build apk --release --target-platform android-arm,android-arm64,android-x64` (JAVA_HOME = jdk-17 portable), signée par `Documents\Cles Android\kino.keystore` via `appli/android/key.properties` (hors git ; **ne jamais perdre la clé**). Monter `version:` de pubspec **et** `versionAppli` de `appli/lib/version.dart` à chaque APK (sinon l’appli se croit ancienne et redemande la mise à jour sans fin, vu le 17/12/2026). Émulateur `kino_tv64` (Android TV 16 x86_64 ; Flutter ne fait pas de x86 32 bits), serveur de test vu en `http://10.0.2.2:8098`.
- Plan d'origine de l'**Appli Android TV** pour la **Freebox Pop 4K** (Freebox Player POP, **Android TV 10** = API 29, build QTT8 v10.5.69 ; télé LG) : native Kotlin + Media3 (DV/HDR/Atmos à vérifier sur la Pop), ISO par `/remux`,
  tout à la télécommande. SDK Android déjà sur le PC. Après les essais de l'appli PC.
- **Wifi faible sur le portable Ubuntu** → qualité réduite à la volée par le NAS (i3-8100, Intel UHD 630 Quick Sync : `/dev/dri/renderD128`
  à passer au conteneur + pilote `intel-media-driver`, revoir `mem_limit`), conversion HDR/DV → SDR, qualité auto + bouton Qualité,
  et **téléchargement pour regarder hors ligne**. Servira aussi à l'accès famille.
- **iPhone / iPad** (plus tard, après l'accès par internet) : Flutter iOS fabriqué par **Codemagic** (Mac dans le cloud, quota gratuit),
  dépôt GitHub privé nécessaire, compte développeur Apple 99 €/an obligatoire, distribution par TestFlight (versions de 90 jours)
  ou App Store non répertorié. WSM (macOS sur PC) écarté : licence Apple, encore instable.
- **Apple TV + App Store → Kino 1.0** (décidé le 11/12/2026) : compte développeur créé par le propriétaire en janvier 2027 (Apple TV 4K à la maison).
  Appli tvOS native : mpv (MPVKit, version LGPL obligatoire pour l'App Store) pour lire les MKV/DTS, lecteur d'Apple pour le Dolby Vision
  (repackage par le serveur). TestFlight d'abord, puis App Store non répertorié (serveur de démo pour la vérification d'Apple, nom libre,
  bouton « Demander » caché, page de confidentialité), public plus tard.
- **Kino pour d'autres** (à la fin, quand tout est rodé) : assistant de premier démarrage (dossiers, clé TMDB), installateurs serveur
  (Windows, Linux, Docker, Synology/QNAP), découverte du serveur sur le réseau (plus d'adresse en dur), page des réglages, comptes.
  À vérifier avant toute diffusion publique : conditions TMDB (clé par utilisateur, mention « données TMDB », licence si payant),
  nom « Kino » (déjà utilisé ailleurs).
  Clé TMDB **intégrée** (clé « application » Kino, pas la clé perso du propriétaire), remplaçable par mise à jour, case « clé personnelle »
  dans les réglages en secours ; mention « données fournies par TMDB » + logo ; jamais de passage par le NAS du propriétaire pour cacher la clé.
