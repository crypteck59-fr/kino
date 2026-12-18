# Journal des changements

## 0.11.18 (18/12/2026) — ⏩ « Passer le générique » sur toutes les séries (serveur seul)

- Le serveur trouve tout seul le générique de chaque épisode (`serveur/generique_auto.go`) : il prend une empreinte du son
  des 15 premières minutes (40 % de l'épisode au plus ; FFmpeg décode l'audio en 8 kHz mono, 32 bits par 1/8 s, tranches d'1 s,
  dérivée sur 0,5 s), puis compare chaque épisode à ses 3 voisins de saison : le plus long passage commun de 10 s à 3 min est
  le générique (le candidat qui revient le plus souvent l'emporte). Résultat dans `intros_auto`, source `auto`.
- Ordre de priorité inchangé : marqué pour l'épisode > chapitre « Intro » du fichier > marqué pour la saison > trouvé tout seul.
  Les applis (PC, télé, iPad) n'ont pas changé : elles affichaient déjà le bouton dès que le serveur donne le générique.
- Tâche de fond, une saison à la fois, un fichier à la fois, 2 s de pause entre deux fichiers, **en pause pendant qu'on regarde**
  (et 2 min après). Empreintes gardées (`empreintes`, ~29 Ko par épisode) ; une saison n'est refaite que si ses épisodes changent
  (`generiques_saisons.signature`).
- Essais sur les vraies séries du NAS : Vikings (à < 1 s du chapitre officiel), Silo (plus juste que le chapitre du fichier, qui
  s'arrêtait 18 s trop tôt), The Crown, Ted Lasso, American Horror Story (jusqu'à 12 min 29), Lupin : trouvé dans 4 épisodes sur 4.
  9-1-1 S3 : la pub FOX collée au début des épisodes est sautée. Rien pour Ghosts, Gotham, 9-1-1 S1 (titre de quelques secondes).
- Tests : `go test -run TestGeneriqueDeSynthese` ; sur de vrais fichiers : `KINO_GENERIQUE="dossier1|dossier2" go test -run TestGeneriqueReel -v`.

## 0.11.17 (17/12/2026) — 🖼️ Image dans l'image sur téléphone et tablette

- Lecteur Android, téléphone / tablette (pas la télé : `FEATURE_LEANBACK` → rien ne change) : le film continue dans une petite fenêtre
  quand on quitte l'appli pendant la lecture (Android 12 et plus : `setAutoEnterEnabled` ; avant : `onUserLeaveHint`), ou par le bouton
  en haut à droite de la barre. Boutons de la fenêtre : ↺ 10 s, lecture / pause, ↻ 10 s (RemoteAction + receveur non exporté).
  Fenêtre fermée (croix, glissée) ou écran verrouillé → le film s'arrête, position gardée. Pas de compte à rebours « Épisode suivant »
  dans la petite fenêtre. Proportions de la fenêtre = celles de la vidéo (bornées à 2,39:1).
- Un nouveau film lancé pendant qu'un autre est en petite fenêtre : l'ancien s'arrête ; jeton dans l'intent pour que sa réponse
  ne réponde pas au nouveau (MainActivity).
- Correction : sur écran tactile, la barre du lecteur se cachait en moins d'une seconde après un appui (seules les touches de la
  télécommande comptaient) → `dispatchTouchEvent`.
- Vérifié sur un émulateur téléphone (Android 15, `kino_tel`) : Accueil → petite fenêtre, pause / lecture, agrandir, fermer (position gardée).

## 0.11.16 (17/12/2026) — ⏮ ↺10 ⏯ ↻10 ⏭ partout (Windows, iPad)

- Lecteur Windows / iPad (media_kit) : la barre du bas a maintenant ⏮ épisode précédent, ↺ 10 s, lecture/pause, ↻ 10 s,
  ⏭ épisode suivant, comme sur la télé. Les anciens ⏮ ⏭ de media_kit (liste de lecture, sans effet) sont retirés, et le ⏭ de droite
  rejoint les autres. ⏮ ⏭ : seulement pour une série, s'il y a un épisode avant / après ; l'autre épisode reprend où il en était.
- `episodePrecedent()` (lecteur.dart) commune aux deux lecteurs, calculée avant `_pret` (media_kit garde la barre de son premier dessin).
- Installateur Windows 0.11.16 publié (il était resté en 0.11.8 : il a aussi les flèches, la croix et le numéro de version des 0.11.9-0.11.15).
- Vérifié sous Windows (essai KINO_ESSAI + serveur d'essai : S04E02 → ⏭ S04E03 → ⏮ S04E02 repris).

## 0.11.15 (17/12/2026) — ⏮ ⏭ Épisode précédent / suivant dans le lecteur de la télé

- Lecteur Android (télé, tablette), séries : boutons ⏮ et ⏭ de la barre, de part et d'autre des boutons 10 s
  (et touches précédent / suivant de la télécommande). La position de l'épisode quitté est gardée ; l'autre épisode
  reprend où il en était (sinon au début). Bouton absent s'il n'y a pas d'épisode avant / après sur le NAS.
- `LecteurActivity` : `Episodes` (ForwardingPlayer) ajoute COMMAND_SEEK_TO_PREVIOUS / NEXT et renvoie `aller` à l'appli ;
  `lecteur.dart` (_EcranLecteurTele) : précédent trouvé dans `/api/series/<id>` (épisodes présents), suivant = `suivant` du serveur.
  Rien côté serveur. Vérifié sur l'émulateur TV (S04E02 → ⏭ S04E03 → ⏮ S04E02 repris à 2 min).

## 0.11.14 (17/12/2026) — 📺 ↑ remonte sur la rangée juste au-dessus (accueil)

- Accueil, télé : en remontant depuis les films, ↑ sautait « Reprendre » et montait tout en haut quand rien n'était aligné
  au-dessus (2-3 cartes dans « Reprendre », affiches plus à droite). `_rangeeDessous` devient `_rangeeVoisine(bas:)` (main.dart) :
  ↑ va aussi sur la rangée juste au-dessus, l'élément le plus proche ; sinon (rien au-dessus) la règle de la loupe 🔍 comme avant.
- « Remonter tout en haut » seulement si l'élément y reste entièrement visible (`getOffsetToReveal(ro, 1.0) <= 0`), plus « moins de 90 % d'un écran ».
- Vérifié sur l'émulateur TV (films → Reprendre → croix ; séries → films → Reprendre).

## 0.11.13 (17/12/2026) — ✕ Retirer un film ou un épisode de « Reprendre »

- Accueil, rangée « Reprendre » : petite croix ronde au-dessus du coin droit de chaque carte (hors de la carte, pour l'atteindre
  à la télécommande : ↑ depuis la carte, ↓ pour y revenir, → passe à la croix suivante ; ambre au focus / survol).
  Confirmation « Retirer de « Reprendre » ? » (Annuler a le focus), puis `POST /api/progression` position 0 sur le fichier de la carte :
  la position est oubliée, rien n'est marqué vu. Épisode suivant d'une série : cet épisode reçoit une position 0, la série disparaît
  de la rangée jusqu'à la prochaine lecture. Rien côté serveur. Rangée passée de 280 à 316 de haut.
- Vérifié sur l'émulateur TV avec le serveur d'essai (film en cours + épisode suivant).

## 0.11.12 (17/12/2026) — 🏷️ Le numéro de version en petit dans la barre de gauche

- Sous l'avatar du profil, en bas de la barre (`coquille.dart`) : « v0.11.12 », 10-11 px, blanc à 60 %, lu « Kino version … »
  par les lecteurs d'écran. PC, tablette et télé.

## 0.11.11 (17/12/2026) — 🔁 Plus de mise à jour redemandée en boucle

- 0.11.9 et 0.11.10 avaient gardé `versionAppli = '0.11.8'` (lib/version.dart) : l'appli se croyait ancienne et proposait
  la mise à jour à chaque démarrage. Les deux numéros (pubspec + version.dart) sont maintenant en 0.11.11. Rien d'autre ne change.

## 0.11.10 (17/12/2026) — 📺 ↓ va sur la rangée juste en dessous (fiche série sur la télé)

- Fiche série, télé : de la saison 3 (ou plus à droite), ↓ envoyait tout en bas de la page (acteurs) sur un écran vide et flou.
  Cause : la recherche de Flutter (`focusInDirection`) préfère un élément aligné sous l'actuel, même très loin ; sous les saisons,
  l'image de l'épisode est à gauche et ses icônes à droite, rien sous les saisons 3 à 5.
- `_Deplacer` (main.dart) : ↓ dans une page = `_rangeeDessous` : la rangée la plus haute sous l'élément (même page, 48 px de tolérance),
  l'élément le plus proche horizontalement, puis `Scrollable.ensureVisible`. Sinon (rien dessous), comme avant.
- Vérifié sur la Pop (Ghosts, saisons 3-5). Constaté au passage : Ghosts saison 4 est en **AV1**, que la Pop décode en logiciel
  (`c2.android.av1.decoder`, ~280 % de processeur, images perdues) → saccades ; le serveur ne convertit pas encore la vidéo.

## 0.11.9 (17/12/2026) — 🔊 Le son revient sur la Freebox Pop quand elle refuse aussi l'AC3

- Freebox Pop : « Lecture impossible : ERROR_CODE_AUDIO_TRACK_INIT_FAILED » sur un film DTS-HD converti en AC3 par le serveur
  (`remux?son=ac3`) : la box annonce l'AC3 tel quel sur sa sortie mais refuse de l'ouvrir (AudioFlinger status -38).
  Le plan B (retenir le format refusé, relancer au même endroit) ne partait pas : `lecteur.audioFormat` était encore vide
  au moment de l'erreur. Il prend maintenant le format dans l'erreur (`ExoPlaybackException.rendererFormat`).
- Dernier recours (`Sons.toutDecoder`) : si la sortie refuse encore un son sans format reconnu, « pcm » est retenu
  et tout le son est décodé par la box (capacités PCM seulement), au lieu d'afficher l'erreur.
- Vérifié sur la Pop : 1er essai refusé → relance seule → `OMX.amlogic.audio.decoder.ac3`, son OK. Appli seule (le serveur ne change pas) ;
  APK posé dans `data/maj/` du NAS (`maj.json` android 0.11.9) et sur la bêta (`data/kino/`).

## 0.11.8 (16/12/2026) — 🖼️ Tes propres images pour les sagas et les univers

- « Personnaliser » d'une saga ou d'un univers → « Changer l'affiche » / « Changer l'image de fond » : bouton **Mon image…**
  (PC, téléphone, tablette ; pas sur la télé, sans fichiers à choisir). L'image est envoyée telle quelle si elle est légère
  (≤ 4 Mo), sinon réduite (affiche 1000 px de large, fond 1920 px).
- Serveur : `POST /api/{sagas|univers}/{id}/image/perso?type=affiche|fond` (`images_perso.go`), image rangée dans
  `<données>/images/perso/perso-<genre>-<id>-<a|f>-<horodatage>.<ext>` (JPEG, PNG, WebP, 16 Mo au plus), servie par
  `/api/image/<taille>/<nom>` (la même pour toutes les tailles, jamais demandée à TMDB) et rangée dans `images_choisies`
  comme un choix TMDB. Les 6 dernières de chaque groupe restent proposées en tête (« Mon image ») pour y revenir.
  « Remettre l'image d'origine » marche toujours. Test : `images_perso_test.go`.
- Serveur 0.11.1 → 0.11.8 (même numéro que l'appli). Porte d'essai : `saga=<id>;imagesaga=affiche|fond`.

## 0.11.7 (13/12/2026) — ⏭ « Épisode suivant » dès le générique de fin (télé)

- Lecteur de la télé (`LecteurActivity.kt`) : bouton « Épisode suivant dans 10 s » dès le début du générique de fin,
  focus dessus. OK = tout de suite ; Retour = regarder le générique (le bouton revient si on recule avant) ; à 0 → épisode suivant
  directement (`suivantTout` dans le résultat, sans le second décompte de l'écran noir). Pas de décompte en pause.
- Début du générique (`debutGeneriqueFin`, lecteur.dart) : chapitre « Credits / Ending / Outro / Générique de fin / ED » du fichier,
  sinon les dernières secondes (4 % de la durée, entre 25 s et 90 s). Seulement s'il y a un épisode suivant. Rien côté serveur.
- Pas encore dans le lecteur du PC / téléphone (toujours le décompte à la toute fin).

## 0.11.6 (13/12/2026) — ⏯️ La barre de lecture se cache toute seule sur la télé

- Freebox Pop : la barre de lecture (lecteur Android natif, `LecteurActivity.kt`) restait affichée pendant la lecture jusqu'à un appui.
  Pas reproduit sur l'émulateur (le délai de Media3 y marche). Sécurité ajoutée : `cacherBarreSiOubliee()` chaque seconde,
  film qui tourne + aucune touche depuis 5 s (`derniereTouche`, dans `dispatchKeyEvent`) + pas de menu ouvert (`hasWindowFocus()`) → `hideController()`.
- Publiée par la mise à jour de l'appli (fenêtre « Mettre à jour » sur la télé), pas installée de force : épisode en cours.

## 0.11.5 (13/12/2026) — 📺 Barre de gauche qui tient sur la télé

- Écran bas (télé, hauteur < 640 points) : icônes 23 au lieu de 27, boutons de 40 de haut, logo 34, avatar 40, marges réduites
  (`coquille.dart`). Toute la barre tient sans défiler, même avec le bouton « Mise à jour ». Vérifié sur la Freebox Pop.

## 0.11.4 (13/12/2026) — 📺 Télécommande : on remonte jusqu'en haut

- Flèches de la télécommande (`_Deplacer` dans `main.dart`, remplace le déplacement de Flutter) :
  en remontant près du haut d'une page, elle défile tout en haut (avant, « Lecture » restait collé au bord, l'affiche et la loupe
  cachées, impossible de monter) ; du haut d'une page de l'écran principal, ↑ va sur la loupe 🔍 (`focusRecherche`, `tele.dart`)
  au lieu de sauter dans la barre de gauche ; ↓ tout en bas d'une page ne saute plus sur l'avatar de la barre.
  Le choix de Flutter n'est connu qu'au dessin suivant : décisions prises dans un `addPostFrameCallback`.
- Testé sur la vraie Freebox Pop (ADB réseau, 192.168.1.155), passée de la 0.5.4 à la 0.11.4 depuis le PC.

## 0.11.3 (13/12/2026) — 🔍 Recherche en haut à droite, mise à jour à la télécommande

- **Recherche** : retirée de la barre de gauche, bouton rond en haut à droite (`coquille.dart`, `_recherche`). Caché pendant
  la recherche ; le curseur va dans le champ (`FocusNode` + `requestFocus`, `recherche.dart`) ; Retour ramène à la page d'avant (`PopScope`).
- **Télé** : le bandeau « Mettre à jour » en bas ne se joignait pas à la télécommande. Sur la télé, c'est maintenant une fenêtre
  avec « Mettre à jour » déjà sélectionné : OK, puis « Installer » (confirmation qu'Android impose toujours, impossible de s'en passer
  sans être une appli système).
- Pour une télé encore en 0.11.1 (bandeau injoignable) : Paramètres ⚙️ (écran des profils) → À propos et mises à jour → « Mettre à jour maintenant ».

## 0.11.2 (13/12/2026) — ⬆️ Bouton « Mise à jour » et télé mieux ajustée

- **Bouton « Mise à jour »** dans la barre de gauche, avec une pastille orange : il n'apparaît que quand une nouvelle version
  est prête (`majDispo` dans `maj.dart`, écouté par `coquille.dart`). Un toucher : installation (Android, Windows). Si le serveur
  n'a pas le fichier (iPad, serveur pas à jour), il regarde `/kino/version` du site et explique où prendre la nouvelle version.
  Sur la télé, plus de bandeau (il ne partait pas tout seul à la télécommande) : la pastille suffit. Ailleurs, bandeau de 12 s.
- **Télé** : les télés réglées en « affichage agrandi » faisaient déborder l'écran des profils (impossible de choisir).
  L'appli est maintenant dessinée pour 540 points de haut puis réduite à la taille de l'écran (`_aLEchelle`, `main.dart` ;
  `surTele` dans `tele.dart`). La barre de gauche défile si elle ne tient pas (boutons un peu plus petits sur écran bas) :
  « Actualiser » et « changer de profil » sont de nouveau joignables à la télécommande.
- Sur le NAS : `data/maj/maj.json` remis à jour (il annonçait encore la 0.7.0) avec `Kino Player 0.11.2.apk` et
  `Installer Kino Player 0.11.2.exe`. **À chaque nouvelle version : y déposer les deux fichiers et changer `maj.json`.**

## 0.11.1 (12/12/2026) — 🔋 Lecture plus économe sur tablette
- **Liseuse** : nouvelle ligne dans la barre (toucher le milieu de la page) : curseur ☀️ de luminosité propre à Kino, « Auto » (celle de l'appareil)
  et « Nuit » (pages assombries et plus chaudes, `ColorFilter` modulate). Sur Android, c'est le vrai rétroéclairage qui baisse
  (`luminosite` → `window.attributes.screenBrightness`), rendu à l'appareil en quittant la liseuse ; sur ordinateur, un voile noir.
  Gardés pour toutes les lectures (`liseuse:lumiere`, `liseuse:nuit`). Essais PC : `barre=1`, `nuit=1`, `lumiere=0.4`.
- **Tablettes et téléphones** : ne se signalent plus au serveur toutes les 25 s (« Lancer sur la télé » : seulement les vraies télés, `estTele`).
- Vérifié sur l'émulateur : rétroéclairage à 31 %, rendu en sortant, retrouvé en revenant.

## 0.11.0 (11/12/2026) — 📺 Lancer sur la télé
- Depuis Kino sur l'ordinateur : bouton **📺 Sur la télé** (fiche d'un film, d'une série, chaque épisode) et **Continuer sur la télé** dans le lecteur
  (la télé reprend où on en est, l'ordinateur s'arrête). Fenêtre « Sur quelle télé ? » : les télés où Kino est ouvert, « Prête » ou « Regarde : … »
  (le film en cours est alors remplacé, sa position gardée). La télé lit avec le profil de celui qui envoie (reprise, règles enfants).
- Serveur (`serveur/ecrans.go`, en mémoire) : `GET /api/ecrans/attendre?id=&nom=&lit=` (attente de 25 s ; `vite=1` se signaler, `etat=1` dire ce qui passe),
  `GET /api/ecrans`, `POST /api/ecrans/{id}/lancer {fichier, profil, depuis_debut, de}`. Fermé à la porte internet. Test : `TestLancerSurLaTele`.
- Télé (`appli/lib/tele.dart`, `EcouteTele`) : se signale tant que Kino est devant ou qu'un film passe ; nom = « Nom de l'appareil » d'Android
  (`nomAppareil`), sinon le modèle ; `arreter` ferme le lecteur natif. `navigatorKey` global (`cleNavigation`).
- Essayé sur l'émulateur Android TV : lancement, remplacement pendant la lecture, état « Regarde » ; sous-titres ajoutés vus aussi sur la télé.
  Essai PC : `KINO_ESSAI=…;film=<id>;tele=1`.

## 0.10.0 (11/12/2026) — ⚙️ Paramètres dans l'appli + 💬 sous-titres ajoutés à la main
- **Sous-titres en plus** (`serveur/sous_titres.go`, `appli/lib/sous_titres.dart`) : un fichier .srt, .vtt ou .ass ajouté depuis l'appli
  du PC (bouton 💬 de la fiche d'un film, d'un épisode, ou « ＋ Ajouter un fichier de sous-titres… » dans le menu des sous-titres du lecteur),
  ou posé à côté de la vidéo au même nom (`Film.fr.srt`, `Film.forced.en.srt`…, trouvé tout seul). Rangés dans `<données>/sous-titres/`
  (table `sous_titres`), remis en UTF-8 (Windows-1252, UTF-16 et BOM gérés), 5 Mo au plus. Routes : `GET|POST /api/fichiers/{id}/sous-titres`,
  `GET|DELETE /api/sous-titres/{id}` (`a<n>` ajoutés, `d<fichier>-<n>` à côté de la vidéo) ; `/api/fichiers/{id}` les donne (`sous_titres_externes`).
  Enfants : ni ajout ni retrait. Hors de la maison : mêmes règles de profil que la vidéo.
- Lecteur PC : ajoutés à mpv (`sub-add`) une fois la vidéo chargée ; le choix automatique les prend (français complets pour un film en VO).
  Télé : passés à ExoPlayer (`SubtitleConfiguration`) ; en lecture convertie, le serveur décale leurs temps (`?decalage=` secondes).
  La télé ne choisit pas de fichier : on ajoute depuis l'ordinateur. Essai : `KINO_ESSAI=…;film=<id>;soustitres=1`.
- **Kino Player** : bouton ⚙️ sur « Qui regarde ? » (caché hors de la maison) → `ecrans/parametres.dart`, tout ce que fait la page /reglages :
  À propos et mises à jour (versions de l'appli, du serveur et **du site La Veillée** : `GET <site>/kino/version`, beta puis site normal ;
  « Mettre à jour maintenant » si le serveur a la version pour cet appareil), Ce serveur (nom, tri automatique, port, « Refaire le tri »),
  Films et séries (dossiers + navigateur de dossiers du serveur, genre Films / Séries / Animés), BD, Affiches (clé TMDB, Jellyseerr),
  Profils et enfants (âges, photos, titres forcés), Hors de la maison (porte, comptes, appareils, refus), Mot de passe.
- Protégés par le mot de passe des réglages (créé depuis l'appli s'il n'existe pas) ; la session (cookie `kino_reglages`, renvoyé par `Api`)
  reste en mémoire et s'oublie en quittant les Paramètres. Après un enregistrement, l'appli attend que le serveur redémarre.
- La page web des réglages reste en secours (première installation, identifiant d'un partage réseau).
- Essais : `KINO_ESSAI=…;parametres=<menu|apropos|serveur|dossiers|livres|affiches|enfants|internet|mdp>;mdpreglages=…;site=<adresse>`.

## 0.9.0 (11/12/2026) — Kino hors de la maison (4G, 5G), étape 1 : adresse internet et comptes
- **Porte internet** (`serveur/internet.go`) : 2e écoute, seulement sur `127.0.0.1:<port_internet>`, derrière une porte d'entrée HTTPS
  (chez le propriétaire : Caddy, `kino.la-veillee.fr` → 127.0.0.1:8099). Tout y demande un compte ; jamais les réglages, le tri,
  ni la gestion des profils. La clé des applis de la maison n'y sert pas. `/api/sante` y est réduite (nom, version).
- **Comptes** (tables `comptes`, `jetons`) créés dans les réglages (section « Hors de la maison ») : nom + mot de passe (8 car. min., pbkdf2),
  limitables à certains profils (un compte enfant n'ouvre que son profil, et ses fichiers seulement). Jeton de 180 jours (empreinte sha256 en base),
  liste des appareils connectés + « Déconnecter », journal des connexions refusées. Nouveau mot de passe = appareils déconnectés.
- **Anti-force brute** : 5 échecs en 15 min → compte et adresse bloqués 15 min ; 30 essais/min au plus pour tous ; réponse ralentie ;
  même temps de réponse pour un nom inconnu.
- **Appli** : adresse de la maison + adresse internet ; au démarrage, la maison (1,5 s) sinon internet ; bascule toute seule si le réseau
  tombe. Bouton 🌍 (écran des profils) / « Je ne suis pas à la maison » (écran de connexion) : se connecter une fois (à la maison ou dehors).
  Jeton en en-tête `X-Jeton`, et dans l'adresse pour les images et le lecteur. Dehors : « Ajouter » / « Modifier les profils » cachés.
  Essai PC : `KINO_ESSAI=serveur=<maison injoignable>;internet=http://127.0.0.1:<port>;jeton=<jeton>`.
- NAS en Docker (réseau à part) : `KINO_ECOUTE_INTERNET=0.0.0.0` + port publié `127.0.0.1:8099:8099` (`nas/docker-compose.yml`).
- Qualité : pas encore adaptée à la 5G (étape 3 : réduction à la volée par Quick Sync).

## 0.8.3 (serveur) + 0.8.2 (Kino Player), 11/12/2026 — lancement d'un film plus rapide et plus joli
- Mesure sur le NAS : chaque lecture sur le disque « DD Média » prend 0,05 à 1 s (disque dur) ; le lecteur en fait plusieurs au départ.
- **Télé** (`LecteurActivity.kt`) : l'image démarre dès 1 s de film en réserve (2,5 s avant ; 2 s après une coupure ; réserve max inchangée).
- **Écran de chargement** (télé et PC) : l'image de fond du film, son titre et « Chargement… » au lieu d'un écran noir ;
  il s'efface quand le film tourne vraiment (télé : `onIsPlayingChanged`, la 1re image est souvent noire ; PC : première image de mpv).
  Le serveur envoie `fond` (w1280) dans `/api/fichiers/{id}` (film ou série). Essai PC : `KINO_ESSAI=…;lire=<fichier>;chargement=1`.
- Vérifié : PC (captures) et émulateur Android TV `kino_tv64` (l'écran s'affiche puis s'efface sur le film).

## 0.8.2 (serveur) + 0.8.1 (Kino Player), 11/12/2026 — âges, titres choisis à la main, profils modifiables
- **Âge par profil** (colonne `profils.age_max`) : jusqu'à 6 / 10 / 12 / 16 ans (`niveaux` dans `serveur/enfant.go`).
  6 ans = tous publics + Animation/Familial seulement ; 10 ans = l'ancienne règle (+ FR:10) ; 12 ans = + FR:12, PG-13, TV-14 (sans horreur) ;
  16 ans = + FR:16, R, et les titres sans classification. L'ancien « profil enfant » vaut 10 ans (Romy).
  L'âge se choisit à la création du profil, puis seulement dans les réglages du serveur (un enfant ne peut pas se libérer).
- **Titres forcés** (table `choix_enfants`) : bouton « Enfants » sur les fiches (profils adultes) : suivre l'âge / cacher à tous les enfants /
  montrer à tous les enfants / **seulement pour les enfants** (caché dans les profils adultes, à retirer depuis les réglages).
  API `POST /api/films|series/{id}/enfants`, fiche avec `enfants: {choix, ages}` pour les adultes.
- **Réglages du serveur** : section « Profils et enfants » (âge, photo de chaque profil, liste des titres forcés).
- **Profils modifiables** dans l'appli : bouton « Modifier les profils » (prénom, image, code, suppression).
  Image : initiale, émoji, **photo** (PC/téléphone, réduite à 512 px, `serveur/photos_profils.go`, dossier `photos/`) ou **affiche de film**.
- **Code PIN validé tout seul** dès 4 chiffres (puis à chaque chiffre de plus pour les codes plus longs ; « Code incorrect » à 8 chiffres ou sur Valider).
- Appli : nouvelle dépendance `file_picker`.

## 0.8.1 (serveur, 11/12/2026) — le profil enfant marche enfin
- Avant : la case « Profil enfant » était enregistrée mais ne servait à rien (l'enfant voyait tout).
- Maintenant (`serveur/enfant.go`) : un profil enfant ne voit que les films et séries classés tous publics par TMDB
  (FR : TP / U ; US : G, PG, TV-Y, TV-Y7, TV-G, TV-PG), ou sans classification mais en Animation / Familial ;
  jamais d'Horreur, Thriller, Crime ni Guerre (la France classe « TP » Austin Powers ou Les Évadés).
  Filtré partout : listes, fiches (404), sagas, univers, recherche, accueil. Pas de Lecture (les BD n'ont pas d'âge).
- NAS du propriétaire : Romy voit 105 films et 4 séries (+ animés), Benj tout (223 films). L'appli n'a pas changé.

## 0.8.0 (11/12/2026) — Kino Serveur + Kino Player : Kino pour d'autres maisons
- **Livres sans Calibre** : tout dossier « Livres » à côté des films est lu, même sans `metadata.db`.
- **Page des réglages** `/reglages` (`serveur/reglages.go` + `reglages.html`) et **assistant de premier démarrage**
  (Bienvenue → Tes dossiers → Les affiches → C'est prêt) : mot de passe des réglages (PBKDF2, jeton signé, ralenti après
  un échec), dossiers choisis dans un explorateur (disques du PC, NAS du réseau trouvés par leur nom NetBIOS, partages
  listés, identifiants Windows par cmdkey), clé TMDB, langue, port, scan, code des applis, Jellyseerr. Enregistrer
  redémarre le serveur tout seul. Les variables d'environnement gardent la priorité et ne sont jamais écrites dans config.json.
- **Découverte** (`decouverte.go`) : le serveur répond à « KINO? » sur le port UDP 8097 (nom, port, version).
- **Kino Serveur pour Windows** (`plateau_windows.go`, build `-tags serveurpc -ldflags "-H windowsgui"`) : icône près de l'horloge
  (clic = réglages ; Ouvrir Kino Player, Redémarrer, Quitter ; info-bulle = nombre de films et séries), données dans
  `%LOCALAPPDATA%\Kino Serveur\donnees`, journal `kino.log`. Installateur `installateur/kino-serveur.iss` (admin une fois :
  Program Files, pare-feu, démarrage avec Windows) avec FFmpeg 9.1 et mutool 1.28.5 dans `outils\` (+ licences).
- **Kino Player** (l'appli, renommée ; même AppId) : l'écran de connexion cherche les serveurs de la maison tout seul
  (`appli/lib/decouverte.dart`) ; l'adresse ne se tape plus qu'en secours (port 8097 ajouté si oublié).
- **Paquet NAS** (`nas-pret/` → `dist/Kino Serveur NAS 0.8.0.zip`) : docker-compose (réseau de l'hôte, binaire x86_64 ou
  aarch64 choisi tout seul), `installer.sh`, LISEZ-MOI pour Synology, QNAP, ZimaOS/CasaOS, Portainer.
- NAS du propriétaire : mis à jour (ancien : `app/lecteur-serveur.avant-0.8.0`), 223 films / 60 séries retrouvés.
  `docker-compose.yml` ouvre aussi 8097/udp (ancien : `docker-compose.avant-0.8.0.yml`) : à relancer par le propriétaire.
- Pas encore : clé TMDB « Kino » intégrée (attend la clé du propriétaire).

## 0.7.2 (serveur, 11/12/2026) — couvertures des CBR, séries regroupées
- Couverture d'un CBR : seule la première image est lue (moins d'une seconde) au lieu d'extraire tout le tome (plusieurs minutes
  pour un tome de 300 Mo : l'appli abandonnait et la couverture restait vide). Le serveur prépare aussi toutes les couvertures
  à l'avance, une à une, après chaque relecture de la bibliothèque.
- « Dreamland Remaster » rejoint « Dreamland » : les mots d'édition (Remaster, Deluxe, Perfect Edition, édition originale…)
  ne font plus une série à part.
- Mis sur le NAS ; vérifié : 77 tomes, toutes les couvertures en moins de 2 s.

## 0.7.1 (serveur, 11/12/2026) — les BD posées à la main
- Lecture : Kino trouve aussi les BD, mangas et comics copiés directement dans le dossier Livres, sans passer par Calibre
  (CBZ, CBR, PDF ; un tome en CBR et en PDF n'est compté qu'une fois). Série et tome sont lus dans le nom du fichier
  (« Dreamland T11 », « Dreamland.T21 », « zzInjustice 2 - 01 », « … - Intégrale - 02 - … ») ; une série prend un seul genre.
- Un livre de Calibre déplacé à la main (Calibre ne le retrouve plus) reste lisible : sa fiche metadata.opf donne titre, auteurs,
  couverture, et le même identifiant (la progression est gardée). `serveur/livres_libres.go`.
- Mis sur le NAS (ancien binaire : app/lecteur-serveur.avant-0.7.1). L'appli n'a pas changé.

## 0.7.0 (11/12/2026) : Lecture (BD, mangas, comics, webtoons)
- Nouveau bouton « Lecture » (livre ouvert) dans la barre, affiché si le serveur trouve des BD dans Calibre.
  Bibliothèque : « Reprendre la lecture », séries filtrées par Mangas / BD / Comics / Webtoons ; fiche de série
  (couverture, auteurs, résumé de Calibre, Continuer / Recommencer / Marquer comme lu, tomes avec l'avancée).
- Liseuse (`liseuse.dart`) : page par page, une ou deux pages (couverture seule, doubles pages dessinées en une image
  laissées seules), droite → gauche pour les mangas, ajustement Hauteur / Largeur, ou défilement en une bande pour les
  webtoons (pages très hautes ou étiquette « Webtoon »). Barre : miniatures, curseur, réglages gardés par série sur
  l'appareil. Clic / toucher sur les bords = tourner, au milieu = barre ; flèches, Page préc./suiv., Début / Fin,
  Entrée ou OK = barre, Échap / Retour. Écran de fin avec « Tome suivant ».
- Serveur : `livres.go` (lecture de `metadata.db` de Calibre sur une copie dans `DATA_DIR/lecture/calibre.db`,
  série et tome lus dans le titre quand Calibre ne les a pas, genre d'après étiquettes / titre / dossiers internes du
  CBZ / éditeur), `pages.go` (CBZ lus directement, CBR extraits une fois dans `lecture/extraits` (3 Go au plus),
  PDF par `mutool` s'il est installé, images réduites gardées dans `lecture/reduites`), `lecture_api.go`
  (`/api/lecture`, `/series/{cle}`, `/livres/{id}` + `page/{n}`, `miniature/{n}`, `couverture`, `progression`, `lu`),
  table `lecture` (progression par profil, rattachée à l'uuid Calibre). Dossier : réglage `livres`, variable `LIVRES`,
  sinon un dossier « Livres » avec `metadata.db` à côté des films. Les pages demandent la clé (`?cle=`).
- `nas/docker-compose.yml` : `restart: always` (le NAS a redémarré le 11/12 à 9 h 43 et Kino, en `unless-stopped`, n'est
  pas reparti : ZimaOS arrête les conteneurs à l'extinction) ; `mupdf-tools` ajouté (lecture des PDF) ; pris en compte seulement quand le conteneur
  est recréé (`docker compose -p kino up -d`, sudo). Les CBZ / CBR n'en ont pas besoin.
- Pas encore : livres en texte (EPUB, étape 2), zoom au pincement, recherche des BD.

## 11/12/2026 — 0.6.1
- « Passer le générique » (séries) : bouton pendant le générique, sur PC, iPad et télé (bouton natif qui prend le
  focus de la télécommande). Générique tiré des chapitres « Intro / Opening » (5 s à 5 min, ~265 épisodes), sinon
  marqué à la main avec le drapeau du lecteur PC/iPad (début puis fin ; appui long = oublier), retenu pour la saison
  (ou pour l'épisode s'il tombe ailleurs). Table `intros`, `POST/DELETE /api/fichiers/{id}/intro`, champ `intro`.
- Reste à faire plus tard (au choix du propriétaire) : aperçus pendant l'avance rapide, détection automatique du générique.

## 11/12/2026 — 0.6.0
- Ranger un film ou une série dans une saga ou un univers à la main (Personnaliser → « Ranger dans une saga ou un
  univers ») : table `ajouts_groupes`, `GET/POST /api/films|series/{id}/groupes`. Les sagas comptent ces films, les
  univers gagnent une partie « Ajoutés à la main ».
- Sous-titres nommés « Français · Forcés / Complets / Complets SDH » (+ « VFQ », « Canadien »… si le titre le dit) :
  `nomSousTitre` (serveur, refait à chaque lecture) et `NomsPistes.kt` (menu de la télé, pistes renommées par un
  ForwardingPlayer qui reporte le choix sur la vraie piste).

## 11/12/2026 — 0.5.9
- Images des sagas et des univers au choix : bouton ⚙ en haut à droite de leur page → affiche ou image de fond
  (sagas : images de la collection TMDB + des films ; univers : images de ses films et séries). Table `images_choisies`,
  routes `GET/POST /api/sagas|univers/{id}/images|image`. Fond des univers en taille `original`.
- Heure de fin : « fin à 23 h 14 » sur la fiche d'un film (en tenant compte de la reprise), à côté du temps dans le
  lecteur PC/iPad (recalculée chaque seconde) et sous le titre sur la télé.

## 11/12/2026 — iPad 0.5.8
- Icône de Kino pour iOS (AppIcon générée depuis `assets/icone.png`, fond opaque).
- Lecteur iPad : commandes hors des marges de l'écran (barre d'accueil, encoche), barre de lecture plus haute au
  toucher (44 px) et curseur plus gros ; barres d'état cachées pendant le film (`immersiveSticky`).
- Essayé par le propriétaire sur son iPad (installation Sideloadly OK, lecture OK ; la barre était inutilisable avant).

## 11/12/2026 — 0.5.8 : vérification des mises à jour toutes les heures
- `maj.dart` : en plus de l'ouverture, Kino regarde toutes les heures s'il y a une nouvelle version (une appli
  restée ouverte depuis la veille ne la voyait pas) ; une même version n'est proposée qu'une fois par session.

## 11/12/2026 — 0.5.7 : caractéristiques repliables ; première appli iPad
- Fiche film : « Caractéristiques » (image, son, sous-titres) repliées en une ligne de résumé (définition, HDR,
  nombre de pistes son / sous-titres), dépliées d'un clic ou OK ; animation coupée si « réduire les animations ».
- iPad : dépôt GitHub privé `crypteck59-fr/kino`, workflow `ipad.yml` sur `macos-15` (macos-latest = pas de Mac
  disponible), premier `dist/Kino iPad 0.5.6.ipa` fabriqué (non signé, à installer avec Sideloadly).

## 11/12/2026 — 0.5.6 : saisons manquantes à demander, distribution
- Serveur : la fiche série garde les saisons absentes du NAS (`absente`, sauf Spéciaux et saisons pas encore sorties).
  `GET /api/demandes/serie/{tmdb}` (état Jellyseerr par saison), `POST /api/demandes` accepte `saisons:[…]`.
  `acteurs.go` : `GET /api/films/{id}/acteurs` (TMDB credits) et `/api/series/{id}/acteurs` (aggregate_credits,
  nombre d'épisodes), 30 premiers, gardés 1 jour en mémoire.
- Appli : saisons absentes grisées (« Pas sur le NAS » ou état de la demande), « Demander cette saison » /
  « Demander les épisodes manquants » sous le nom de la saison, « Demander les N saisons manquantes » dans le bandeau.
  `distribution.dart` : rangée « Distribution » (photo ronde, nom, rôle ; parcourable à la télécommande) en bas des fiches.
  Crochet d'essai `defiler` sur les fiches.

## 11/12/2026 — 0.5.5 : son converti en Dolby Digital 5.1 pour la télé en optique
- Serveur : `/api/fichiers/{id}/remux?son=ac3` → image recopiée, son en AC3 640k (pistes déjà en AC3 gardées).
  Vérifié : DTS → AC3 5.1, départ à `debut=600` en ~1 s, horodatage qui repart de 0.
- Télé : `Sons.kt` retient par appareil les formats que la box n'a pas pu envoyer tels quels (« dts », « truehd »,
  « eac3 », « ac3 ») ; ils sont décodés par la box (capacités audio filtrées). L'appli demande `sonsRefuses` : si une
  piste du film est d'un format refusé (et que l'AC3 passe), elle lit `remux?son=ac3`.
- `LecteurConverti.kt` (ForwardingPlayer) : flux converti « navigable » : durée du film annoncée, avancer / reculer
  = flux redemandé avec `&debut=` et décalage de l'heure. Sert aussi aux ISO sur la télé.
- Constaté : le serveur du NAS s'est relancé tout seul en 0.5.5 (mise à jour automatique OK).

## 10/12/2026 — 0.5.4 (télé) : mode léger + son décodé si l'envoi tel quel échoue
- Freebox Pop (fbx8am, ARM 32 bits, 2 Go) : `modeLeger` (= Android) → pas de BackdropFilter ni de flou en direct ;
  fonds flous = image décodée à 24-32 px agrandie (`ImageReseau(decodage:)`), panneaux sombres à la place du verre.
- Lecteur télé : si l'AudioTrack refuse le son envoyé tel quel (Freebox Pop + DTS : « AUDIO_TRACK_INIT_FAILED »),
  on retient `son_decode` (préférences « lecteur » de l'appareil) et on relance au même endroit avec un AudioSink
  PCM seulement (`DefaultAudioSink.Builder()` SANS context, sinon Media3 relit les capacités HDMI). Vérifié sur la Pop :
  DTS décodé par FFmpeg (dca), son OK.
- Constat Pop : sortie HDMI 1080p59.94 seulement (film 4K Dolby Vision réduit en 1080p).

## 10/12/2026 — Préparation iPad (test)
- `appli/ios/` créé (`flutter create --platforms=ios`), nom affiché « Kino », http autorisé (NAS de la maison).
- Lecteur sur iPad : commandes tactiles de media_kit (`MaterialVideoControls`) avec les mêmes boutons ; pas de plein écran à basculer.
- `.github/workflows/ipad.yml` : fabrique `Kino.ipa` non signé sur un Mac de GitHub (lancement à la main), à installer
  avec Sideloadly + identifiant Apple gratuit (expire au bout de 7 jours). Pas encore essayé.

## 10/12/2026 — 0.5.3 : image de fond entière
- `FondEntier` (widgets.dart) : l'image de fond 16/9 est montrée en entier, collée à droite, son bord gauche fondu
  dans une version floue d'elle-même (sous le titre et les boutons). Fiches film/série, accueil, sagas, univers.
  `petiteImage` reconnaît aussi la taille `original`.

## 10/12/2026 — 0.5.2 : de belles images de fond
- Serveur : `fonds.go`. Fond = image TMDB **sans texte** la mieux notée (`/images?include_image_language=null`,
  largeur ≥ 1280), au démarrage pour toute la bibliothèque (colonne `fond_auto`, 4 appels/s) puis toutes les 30 min
  pour les nouveaux ; une ré-identification remet `fond_auto=0`. Le fond choisi à la main (Personnaliser) reste.
  Fonds servis en taille `original` (au lieu de w1280).
- Appli : bandeaux des fiches proportionnés à la fenêtre (`hauteurBandeau`), cadrés vers le haut (visages entiers),
  images décodées à leur taille d'affichage (`cacheWidth`, mémoire de la télé).

## 10/12/2026 — 0.5.1 : bouton Actualiser
- Barre latérale : bouton ↻ « Actualiser » → `POST /api/scan?attendre=1` (scan tout de suite, réponse avec le bilan,
  ~3 s), message « N nouveaux fichiers ajoutés », page redessinée. Délai de 5 min pour cet appel dans `api.dart`.
- À faire par le propriétaire (bloqué pour Claude) : Connexion « Webhook » Kino dans Radarr et Sonarr
  (POST http://192.168.1.23:8097/api/scan, à l'import) pour que les films apparaissent dès leur arrivée.

## 10/12/2026 — 0.5.0 : mises à jour automatiques
- Serveur : `maj.go`. Il surveille son binaire : nouvelle version déposée → il s'arrête quand aucun film n'est lu
  depuis 3 min, Docker (`restart: unless-stopped`) le relance. `GET /api/maj` (lit `DATA_DIR/maj/maj.json`),
  `GET /api/maj/fichier/{nom}`.
- Appli : `maj.dart` + `version.dart` (à monter avec pubspec et kino.iss). Au démarrage, « Kino x.y.z est disponible »
  → Windows : téléchargement + installation silencieuse + Kino rouvert (kino.iss : `skipifnotsilent`) ;
  télé : téléchargement de l'APK + écran « Installer ? » d'Android (permission REQUEST_INSTALL_PACKAGES, FileProvider).
  `adresseMajPublique` prévue pour plus tard (Kino chez d'autres).
- Publier : `sh nas/publier-maj.sh <version>` (copie installateur + APK dans `data/maj/`, écrit `maj.json`).
- NAS : `scan_auto` passé de 60 à 10 minutes (films téléchargés par Radarr/Sonarr visibles plus vite).

## 10/12/2026 — 0.4.1 : demander aussi depuis les sagas
- Page d'une saga (ex. Shrek) : clic sur le film grisé → « Demander ce film ? », état affiché sur l'affiche,
  bouton « Demander le(s) film(s) manquant(s) » sous le nom de la saga. Crochet d'essai `saga=<id>`.

## 10/12/2026 — 0.4.0 : demander ce qui manque (Jellyseerr)
- Serveur : `seerr.go`, réglages `seerr_url` / `seerr_cle` (ou `SEERR_URL` / `SEERR_CLE`), clé jamais envoyée aux applis.
  `POST /api/demandes {genre, tmdb}` (série : toutes les saisons), `POST /api/demandes/etats {titres}` (cache 2 min),
  `/api/sante` → `demandes`. `/api/tmdb/recherche` : `present_id` si déjà sur le NAS, `affiches=grandes`.
- Appli : `demandes.dart`. Univers : clic sur une affiche grise → « Demander ce film ? », état sur l'affiche
  (Demandé, En téléchargement, En partie là, Arrive dans Kino), « Demander les N manquants » par partie.
  Recherche : rangées « Films / Séries pas sur le NAS » (TMDB) à demander.
- NAS : Jellyseerr sur 192.168.1.23:5055 (relié à Plex, Radarr, Sonarr) ; `config.json` sauvegardé en `config.json.avant-seerr`.

## 10/12/2026 — 0.3.1 : boutons Langue et Sous-titres sur PC
- En plein écran, les boutons langue / sous-titres / titre / épisode suivant disparaissaient : le plein écran de media_kit
  ouvre une autre page. Plein écran maintenant fait sur la même page (canal natif `Utils.EnterNativeFullscreen`),
  bouton, touche F, double-clic, Échap pour sortir.
- Les commandes de media_kit gardent la barre de leur premier dessin : elles ne s'affichent qu'une fois le titre connu,
  et les menus des pistes (`_Ecoute`) suivent eux-mêmes le lecteur.
- Essais : réglages séparés (préfixe `essai.`), barre visible longtemps, crochet `pleinecran=1`.

## 10/12/2026 — Appli télé Android TV (Freebox Pop), 0.3.0
- Même appli Flutter que sur PC, réglée pour la télécommande : cadre de focus bien visible partout
  (`FocusHighlightStrategy.alwaysTraditional`, bords des boutons dans le thème, menu latéral), ↑ ↓ sortent des champs,
  OK = Entrée, « Lecture » pris d'office à l'accueil.
- Lecture par un lecteur natif Media3 (`LecteurActivity.kt`, lancé par le canal `kino/lecteur`) : décodage matériel,
  son français + sous-titres forcés, VO → sous-titres français, ±10 s, reprise (position envoyée toutes les 15 s),
  épisode suivant. Son DTS / TrueHD décodé par FFmpeg (`org.jellyfin.media3:media3-ffmpeg-decoder`) si la box ne sait pas.
  Journal : `adb logcat -s EventLogger`.
- Lanceur Android TV (bannière, icônes Pellicule), http en clair vers le NAS autorisé.
- APK signé avec `Documents\Cles Android\kino.keystore` (mot de passe à côté) : `dist\Kino TV 0.3.0.apk`.
- Testé sur un émulateur Android TV (Zootopie 2 lu depuis le NAS, reprise, pistes).

## 10/12/2026 — Version 0.3.0 : univers, saisons, personnaliser
- Univers en plus : Terre du Milieu, Monde des sorciers, Hunger Games, DC Universe (identifiants TMDB vérifiés, ordre de l'histoire).
- Page série : une affiche par saison (cartes à choisir) + nom et résumé de la saison.
- Menu « Personnaliser » sur les fiches film et série : actualiser depuis TMDB, changer l'affiche ou l'image de fond
  (parmi celles de TMDB, gardées quand on actualise : colonnes `affiche_choisie` / `fond_choisi`), remettre celle d'origine,
  « ce n'est pas le bon film » (recherche TMDB puis correction ; la réponse donne le nouvel identifiant).
  Serveur : `/api/{films|series}/{id}/actualiser|images|image`, `/api/tmdb/recherche`.
- Sagas : plus de coche « vu » trompeuse (elle voulait dire « complète »).

## 10/12/2026 — Version 0.2.0 : Univers Marvel
- Serveur : « univers » faits à la main (`serveur/univers/*.json`, livrés dans le programme ; `DATA_DIR/univers/*.json` les remplace ou en ajoute),
  `/api/univers` et `/api/univers/{id}?ordre=sortie|chrono`. Premier univers : **Marvel** (Saga de l'Infini, 23 films ; Saga du Multivers,
  films + séries Disney+, titres à venir compris), identifiants TMDB vérifiés.
- Appli : page Univers (ordre de sortie / ordre de l'histoire, titres absents grisés, « Pas encore sorti »), carte Univers en tête des Sagas,
  et dans Films les titres d'un univers tiennent dans une seule carte (avant les sagas TMDB).
- Installateur `Installer Kino 0.2.0.exe`.

## 10/12/2026 — Programme d'installation
- `dist\Installer Kino 0.1.0.exe` (Inno Setup) : installe Kino pour l'utilisateur, raccourcis menu Démarrer et Bureau, désinstallation par Windows.

## 10/12/2026 — Catégorie Mangas
- Serveur : une racine peut avoir une `categorie` (ex. `mangas`) ; `/api/series?categorie=mangas`, et `/api/series` sans catégorie ne montre plus que les séries ordinaires. `/api/sante` donne `categories`.
- Appli : entrée « Mangas » dans le menu, icône 漫 (seulement si le serveur a cette catégorie).
- NAS : dossier `/media/DD Média/Mangas` ajouté ; clé TMDB corrigée (5 caractères en trop) ; l'installateur vérifie désormais la clé.

## 10/12/2026 — Nouveau look « verre dépoli » et nouvelle icône
- Icône : pellicule avec bouton lecture, sur fond sombre (l'ancien K orange est abandonné).
- Interface en verre dépoli : barre latérale flottante, panneaux en verre flouté, fond qui prend les couleurs du film survolé.
- Accueil, fiche film, fiche série, sagas, grilles, profils et connexion refaits dans ce style.
- Films : bouton « Regrouper les sagas » (activé par défaut, choix retenu) : les films d'une même saga (2 ou plus sur le NAS) tiennent dans une seule carte « Saga · N films » qui ouvre la page de la saga.

## 10/12/2026 — V1, étape 2 : l'appli PC « Kino »
- L'appli s'appelle Kino (icône K ambrée). Appli Windows (Flutter + mpv), prévue aussi pour Ubuntu et Android.
- Écrans : connexion au serveur, « Qui regarde ? » (profils, code PIN, émoji), accueil (bandeau, Reprendre,
  films ajoutés, séries mises à jour), Films (tri), Séries, Sagas (films manquants grisés), Recherche,
  fiche film (versions, pistes, saga, vu), fiche série (saisons, épisodes manquants / à venir, vu).
- Lecteur : lecture directe sur le partage du NAS (4K Dolby Vision vérifié), ISO Blu-ray lus comme un disque
  (ou par le serveur), reprise au bon endroit, sauvegarde toutes les 15 s, audio français et sous-titres
  choisis tout seuls, menus langue / sous-titres, « Épisode suivant dans 10 s ».

## 10/12/2026 — V1, étape 1 : le serveur
- Serveur Go léger : scan des dossiers Films et Séries, lecture des noms (testée sur les 2 019 vrais fichiers du NAS),
  fiches TMDB (affiches, résumés, sagas avec films manquants, épisodes manquants), plusieurs versions d'un film sur une fiche.
- Analyse technique de chaque fichier : 4K, HDR10, Dolby Vision, Atmos, DTS-HD MA, langues, sous-titres, chapitres.
- Profils avec code PIN, reprise de lecture, « vu », « Reprendre » et « Épisode suivant » sur l'accueil.
- Lecture par le serveur (avec saut n'importe où) et remux sans conversion des ISO Blu-ray pour la télé.
- Fichiers d'installation pour le NAS (conteneur `kino`, port 8097).
