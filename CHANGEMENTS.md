# Journal des changements

## 10/12/2026 — V1, étape 1 : le serveur
- Serveur Go léger : scan des dossiers Films et Séries, lecture des noms (testée sur les 2 019 vrais fichiers du NAS),
  fiches TMDB (affiches, résumés, sagas avec films manquants, épisodes manquants), plusieurs versions d'un film sur une fiche.
- Analyse technique de chaque fichier : 4K, HDR10, Dolby Vision, Atmos, DTS-HD MA, langues, sous-titres, chapitres.
- Profils avec code PIN, reprise de lecture, « vu », « Reprendre » et « Épisode suivant » sur l'accueil.
- Lecture par le serveur (avec saut n'importe où) et remux sans conversion des ISO Blu-ray pour la télé.
- Fichiers d'installation pour le NAS (conteneur `mon-lecteur`, port 8097).
