package main

// L'API JSON utilisée par les applis (PC, télé, Android).

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- outils ----------

func repondre(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func erreur(w http.ResponseWriter, code int, msg string) {
	repondre(w, code, map[string]string{"erreur": msg})
}

func idDe(r *http.Request, nom string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(nom), 10, 64)
	return n, err == nil && n > 0
}

func profilDe(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get("profil"), 10, 64)
	return n
}

func lireCorps(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func urlImage(taille, nom string) string {
	if nom == "" {
		return ""
	}
	return "/api/image/" + taille + "/" + nom
}

// garde : la clé partagée (en-tête X-Cle, ou ?cle= pour les liens de lecture).
func (a *App) garde(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// La page des réglages a son propre mot de passe ; seule l'API des applis demande la clé.
		libre := !strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/api/reglages") ||
			strings.HasPrefix(r.URL.Path, "/api/image/") || r.URL.Path == "/api/sante" ||
			(strings.HasPrefix(r.URL.Path, "/api/photos/") && a.connecteReglages(r)) // photos des profils vues dans les réglages
		// La porte internet a déjà vérifié le compte (jeton) : la clé de la maison n'y sert pas.
		if a.cfg.Cle != "" && !libre && !dePorteInternet(r) {
			donnee := r.Header.Get("X-Cle")
			if donnee == "" {
				donnee = r.URL.Query().Get("cle")
			}
			if subtle.ConstantTimeCompare([]byte(donnee), []byte(a.cfg.Cle)) != 1 {
				erreur(w, 401, "clé manquante ou fausse")
				return
			}
		}
		suivant.ServeHTTP(w, r)
	})
}

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/sante", a.apiSante)
	m.HandleFunc("GET /api/accueil", a.apiAccueil)
	m.HandleFunc("GET /api/films", a.apiFilms)
	m.HandleFunc("GET /api/films/{id}", a.apiFilm)
	m.HandleFunc("POST /api/films/{id}/corriger", a.apiCorriger("film"))
	m.HandleFunc("GET /api/series", a.apiSeries)
	m.HandleFunc("GET /api/series/{id}", a.apiSerie)
	m.HandleFunc("POST /api/series/{id}/corriger", a.apiCorriger("serie"))
	m.HandleFunc("GET /api/sagas", a.apiSagas)
	m.HandleFunc("POST /api/films/{id}/actualiser", a.apiActualiser("film"))
	m.HandleFunc("POST /api/series/{id}/actualiser", a.apiActualiser("serie"))
	m.HandleFunc("GET /api/films/{id}/images", a.apiImagesTMDB("film"))
	m.HandleFunc("GET /api/series/{id}/images", a.apiImagesTMDB("serie"))
	m.HandleFunc("POST /api/films/{id}/image", a.apiChoisirImage("film"))
	m.HandleFunc("POST /api/series/{id}/image", a.apiChoisirImage("serie"))
	m.HandleFunc("GET /api/tmdb/recherche", a.apiChercherTMDB)
	m.HandleFunc("GET /api/maj", a.apiMaj)
	m.HandleFunc("GET /api/maj/fichier/{nom}", a.apiMajFichier)
	m.HandleFunc("POST /api/demandes", a.apiDemander)
	m.HandleFunc("GET /api/demandes/serie/{tmdb}", a.apiDemandesSaisons)
	m.HandleFunc("GET /api/films/{id}/acteurs", a.apiActeurs("film"))
	m.HandleFunc("GET /api/series/{id}/acteurs", a.apiActeurs("serie"))
	m.HandleFunc("POST /api/demandes/etats", a.apiDemandesEtats)
	m.HandleFunc("GET /api/univers", a.apiUniversListe)
	m.HandleFunc("GET /api/univers/{id}", a.apiUnivers)
	m.HandleFunc("GET /api/sagas/{id}", a.apiSaga)
	m.HandleFunc("GET /api/sagas/{id}/images", a.apiImagesGroupe("saga"))
	m.HandleFunc("GET /api/films/{id}/groupes", a.apiGroupesDe("film"))
	m.HandleFunc("POST /api/fichiers/{id}/intro", a.apiIntro)
	m.HandleFunc("DELETE /api/fichiers/{id}/intro", a.apiIntro)
	m.HandleFunc("POST /api/films/{id}/groupes", a.apiChangerGroupe("film"))
	m.HandleFunc("GET /api/series/{id}/groupes", a.apiGroupesDe("serie"))
	m.HandleFunc("POST /api/series/{id}/groupes", a.apiChangerGroupe("serie"))
	m.HandleFunc("POST /api/sagas/{id}/image", a.apiChoisirImageGroupe("saga"))
	m.HandleFunc("POST /api/sagas/{id}/image/perso", a.apiImagePersoGroupe("saga"))
	m.HandleFunc("GET /api/univers/{id}/images", a.apiImagesGroupe("univers"))
	m.HandleFunc("POST /api/univers/{id}/image", a.apiChoisirImageGroupe("univers"))
	m.HandleFunc("POST /api/univers/{id}/image/perso", a.apiImagePersoGroupe("univers"))
	m.HandleFunc("GET /api/recherche", a.apiRecherche)
	m.HandleFunc("GET /api/fichiers/{id}", a.apiFichier)
	m.HandleFunc("GET /api/fichiers/{id}/flux", a.apiFlux)
	m.HandleFunc("GET /api/fichiers/{id}/remux", a.apiRemux)
	m.HandleFunc("POST /api/progression", a.apiProgression)
	m.HandleFunc("POST /api/vu", a.apiVu)
	m.HandleFunc("POST /api/films/{id}/enfants", a.apiChoixEnfants("film"))
	m.HandleFunc("POST /api/series/{id}/enfants", a.apiChoixEnfants("serie"))
	m.HandleFunc("POST /api/connexion", a.apiConnexion)
	m.HandleFunc("GET /api/ecrans", a.apiEcrans)
	m.HandleFunc("GET /api/ecrans/attendre", a.apiEcranAttendre)
	m.HandleFunc("POST /api/ecrans/{id}/lancer", a.apiEcranLancer)
	m.HandleFunc("GET /api/fichiers/{id}/sous-titres", a.apiListeSousTitres)
	m.HandleFunc("POST /api/fichiers/{id}/sous-titres", a.apiAjouterSousTitres)
	m.HandleFunc("GET /api/sous-titres/{id}", a.apiSousTitre)
	m.HandleFunc("DELETE /api/sous-titres/{id}", a.apiRetirerSousTitre)
	m.HandleFunc("POST /api/deconnexion", a.apiDeconnexion)
	m.HandleFunc("GET /api/profils", a.apiProfils)
	m.HandleFunc("POST /api/profils", a.apiCreerProfil)
	m.HandleFunc("PUT /api/profils/{id}", a.apiModifierProfil)
	m.HandleFunc("DELETE /api/profils/{id}", a.apiSupprimerProfil)
	m.HandleFunc("POST /api/profils/{id}/verifier", a.apiVerifierPin)
	m.HandleFunc("POST /api/profils/{id}/photo", a.apiPhotoProfil)
	m.HandleFunc("GET /api/photos/{nom}", a.apiPhoto)
	m.HandleFunc("GET /api/scan", a.apiEtatScan)
	m.HandleFunc("POST /api/scan", a.apiLancerScan)
	m.HandleFunc("GET /api/image/{taille}/{nom}", a.apiImage)
	a.routesLecture(m)
	a.routesReglages(m)
	return a.garde(m)
}

// ---------- santé, scan ----------

func (a *App) compter(q string, args ...any) int {
	var n int
	a.db.QueryRow(q, args...).Scan(&n)
	return n
}

func (a *App) apiSante(w http.ResponseWriter, r *http.Request) {
	repondre(w, 200, map[string]any{
		"nom": "Kino", "version": version, "tmdb": a.tmdb.actif(), "cle_demandee": a.cfg.Cle != "",
		"films":            a.compter(`SELECT COUNT(*) FROM films`),
		"series":           a.compter(`SELECT COUNT(*) FROM series`),
		"fichiers":         a.compter(`SELECT COUNT(*) FROM fichiers`),
		"analyses_a_faire": a.compter(`SELECT COUNT(*) FROM fichiers WHERE analyse IS NULL AND analyse_erreur IS NULL`),
		"analyses_ratees":  a.compter(`SELECT COUNT(*) FROM fichiers WHERE analyse_erreur IS NOT NULL`),
		"categories":       a.categories(),
		"demandes":         a.seerr.actif(),
		"lecture":          len(a.biblio.tous()) > 0 && !a.estEnfant(profilDe(r)), // bouton « Lecture » (pas pour un profil enfant)
		"internet":         a.adresseInternet(),                                   // adresse pour quand on sort de la maison (vide = pas d'accès)
	})
}

// categories : catégories à part déclarées dans la configuration (ex. ["mangas"]), pour le menu de l'appli.
func (a *App) categories() []string {
	l := []string{}
	for _, r := range a.cfg.Racines {
		if r.Categorie != "" && !slices.Contains(l, r.Categorie) {
			l = append(l, r.Categorie)
		}
	}
	return l
}

func (a *App) apiEtatScan(w http.ResponseWriter, r *http.Request) {
	enCours := !a.scanVerrou.TryLock()
	if !enCours {
		a.scanVerrou.Unlock()
	}
	a.etat.Lock()
	b := a.dernierBilan
	a.etat.Unlock()
	repondre(w, 200, map[string]any{"en_cours": enCours, "dernier": b})
}

func (a *App) apiLancerScan(w http.ResponseWriter, r *http.Request) {
	// ?attendre=1 (bouton « Actualiser » des applis) : on répond une fois le scan fini, avec son bilan.
	go a.biblio.actualiser(true) // les BD et mangas ajoutés dans Calibre
	if r.URL.Query().Get("attendre") == "1" {
		b, err := a.scanner()
		for errors.Is(err, errScanEnCours) { // un scan tourne déjà : on attend qu'il finisse puis on relance
			time.Sleep(time.Second)
			b, err = a.scanner()
		}
		if err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, b)
		return
	}
	go func() {
		if _, err := a.scanner(); err != nil && !errors.Is(err, errScanEnCours) {
			journalTMDB("scan : %v", err)
		}
	}()
	repondre(w, 202, map[string]string{"message": "scan lancé"})
}

func (a *App) apiImage(w http.ResponseWriter, r *http.Request) {
	local, err := a.image(r.PathValue("taille"), r.PathValue("nom"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
	http.ServeFile(w, r, local)
}

// ---------- badges techniques ----------

// Badges : ce qu'on affiche sur une affiche (4K, HDR, Atmos…), d'après la meilleure version.
type Badges struct {
	Resolution string `json:"resolution,omitempty"` // « 4K », « 1080p »…
	HDR        string `json:"hdr,omitempty"`
	Son        string `json:"son,omitempty"` // « Atmos », « DTS-HD MA »…
}

func libelleResolution(l, h int, lu string) string {
	switch {
	case l >= 3200 || h >= 1800:
		return "4K"
	case l >= 1800 || h >= 1000:
		return "1080p"
	case l >= 1200 || h >= 700:
		return "720p"
	case l > 0:
		return "SD"
	}
	switch lu {
	case "2160p":
		return "4K"
	}
	return lu
}

func rangResolution(s string) int {
	return map[string]int{"4K": 4, "1080p": 3, "720p": 2, "SD": 1}[s]
}

func badgesDe(an *Analyse, resolutionLue string) Badges {
	var b Badges
	if an == nil {
		b.Resolution = libelleResolution(0, 0, resolutionLue)
		return b
	}
	if an.Video != nil {
		b.Resolution = libelleResolution(an.Video.Largeur, an.Video.Hauteur, resolutionLue)
		b.HDR = an.Video.HDR
	}
	for _, p := range an.Audios {
		nom := nomCodecAudio(p.Codec, p.Profil)
		switch {
		case p.Atmos:
			b.Son = "Atmos"
		case b.Son == "" && (nom == "DTS-HD MA" || nom == "TrueHD" || nom == "DTS:X"):
			b.Son = nom
		}
	}
	return b
}

func meilleur(a, b Badges) Badges {
	if rangResolution(b.Resolution) > rangResolution(a.Resolution) {
		a.Resolution = b.Resolution
	}
	if b.HDR == "Dolby Vision" || a.HDR == "" {
		if b.HDR != "" {
			a.HDR = b.HDR
		}
	}
	if b.Son == "Atmos" || a.Son == "" {
		if b.Son != "" {
			a.Son = b.Son
		}
	}
	return a
}

func analyseDe(s sql.NullString) *Analyse {
	if !s.Valid {
		return nil
	}
	var an Analyse
	if json.Unmarshal([]byte(s.String), &an) != nil {
		return nil
	}
	for i := range an.SousTitres { // noms refaits à chaque lecture : les analyses anciennes en profitent
		an.SousTitres[i].Nom = nomSousTitre(an.SousTitres[i])
	}
	return &an
}

// ---------- fichiers (versions) ----------

type Version struct {
	ID         int64    `json:"id"`
	Nom        string   `json:"nom"` // nom du fichier
	Taille     int64    `json:"taille"`
	Edition    string   `json:"edition,omitempty"`
	ISO        bool     `json:"iso"`
	Badges     Badges   `json:"badges"`
	Saison     int      `json:"saison,omitempty"`
	Episode    int      `json:"episode,omitempty"`
	EpisodeFin int      `json:"episode_fin,omitempty"`
	Partage    string   `json:"partage,omitempty"` // lecture directe : smb://…
	Flux       string   `json:"flux"`              // lecture par le serveur (HTTP)
	Analyse    *Analyse `json:"analyse,omitempty"`
	Progres    *Progres `json:"progression,omitempty"`
	AjouteLe   int64    `json:"ajoute_le"`
}

type Progres struct {
	Position float64 `json:"position"`
	Duree    float64 `json:"duree"`
	Vu       bool    `json:"vu"`
	MajLe    int64   `json:"maj_le"`
}

const colonnesVersion = `x.id, x.racine, x.chemin, x.taille, IFNULL(x.edition,''), IFNULL(x.resolution_lue,''), IFNULL(x.saison,0),
	IFNULL(x.episode,0), IFNULL(x.episode_fin,0), x.analyse, x.ajoute_le, p.position, p.duree, p.vu, p.maj_le`

// versions : fichiers répondant à une condition, avec la progression du profil.
func (a *App) versions(profil int64, condition string, args ...any) ([]Version, error) {
	args = append([]any{profil}, args...)
	rows, err := a.db.Query(`SELECT `+colonnesVersion+` FROM fichiers x
		LEFT JOIN progression p ON p.fichier_id = x.id AND p.profil_id = ?
		WHERE `+condition+` ORDER BY x.saison, x.episode, x.taille DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Version
	for rows.Next() {
		var v Version
		var racine, chemin, resLue string
		var an sql.NullString
		var pos, duree sql.NullFloat64
		var vu, maj sql.NullInt64
		if err := rows.Scan(&v.ID, &racine, &chemin, &v.Taille, &v.Edition, &resLue, &v.Saison, &v.Episode, &v.EpisodeFin,
			&an, &v.AjouteLe, &pos, &duree, &vu, &maj); err != nil {
			return nil, err
		}
		v.Nom = path.Base(chemin)
		v.ISO = estISO(chemin)
		v.Analyse = analyseDe(an)
		v.Badges = badgesDe(v.Analyse, resLue)
		if rc := a.cfg.racine(racine); rc != nil && rc.Partage != "" {
			v.Partage = rc.Partage + "/" + chemin
		}
		v.Flux = "/api/fichiers/" + strconv.FormatInt(v.ID, 10) + "/flux"
		if pos.Valid {
			v.Progres = &Progres{Position: pos.Float64, Duree: duree.Float64, Vu: vu.Int64 == 1, MajLe: maj.Int64}
		}
		l = append(l, v)
	}
	return l, rows.Err()
}

// ---------- films ----------

type FilmCourt struct {
	ID       int64   `json:"id"`
	Titre    string  `json:"titre"`
	Annee    int     `json:"annee,omitempty"`
	Affiche  string  `json:"affiche,omitempty"`
	Fond     string  `json:"fond,omitempty"`
	SagaID   int64   `json:"saga_id,omitempty"`
	Note     float64 `json:"note,omitempty"`
	Genres   string  `json:"genres,omitempty"`
	Age      string  `json:"age,omitempty"`
	AjouteLe int64   `json:"ajoute_le"`
	Versions int     `json:"versions"`
	Badges   Badges  `json:"badges"`
	Vu       bool    `json:"vu"`
	Avance   float64 `json:"avance,omitempty"` // 0..1 si commencé
}

// listeFilms : tous les films (ou ceux d'une condition) avec badges et « vu » du profil.
func (a *App) listeFilms(profil int64, condition string, args ...any) ([]FilmCourt, error) {
	if condition == "" {
		condition = "1=1"
	}
	condition = "(" + condition + ") AND " + a.filtreProfil(profil, "f")
	rows, err := a.db.Query(`SELECT f.id, f.titre, IFNULL(f.annee,0), IFNULL(f.affiche,''), IFNULL(f.fond,''), `+sagaDuFilm+`,
		IFNULL(f.note,0), IFNULL(f.genres,''), IFNULL(f.age,''), f.ajoute_le FROM films f WHERE `+condition, args...)
	if err != nil {
		return nil, err
	}
	var films []FilmCourt
	index := map[int64]int{}
	for rows.Next() {
		var f FilmCourt
		var affiche, fond string
		if err := rows.Scan(&f.ID, &f.Titre, &f.Annee, &affiche, &fond, &f.SagaID, &f.Note, &f.Genres, &f.Age, &f.AjouteLe); err != nil {
			rows.Close()
			return nil, err
		}
		f.Affiche, f.Fond = urlImage("w342", affiche), urlImage("original", fond)
		index[f.ID] = len(films)
		films = append(films, f)
	}
	rows.Close()
	// Versions, badges, progression : une seule requête pour tous les fichiers de films.
	rows, err = a.db.Query(`SELECT g.film_id, x.analyse, IFNULL(x.resolution_lue,''), x.ajoute_le, p.position, p.duree, p.vu
		FROM fichiers x JOIN groupes g ON g.cle = x.groupe
		LEFT JOIN progression p ON p.fichier_id = x.id AND p.profil_id = ?
		WHERE g.film_id IS NOT NULL`, profil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ajoute int64
		var an sql.NullString
		var res string
		var pos, duree sql.NullFloat64
		var vu sql.NullInt64
		if rows.Scan(&id, &an, &res, &ajoute, &pos, &duree, &vu) != nil {
			continue
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		f := &films[i]
		f.Versions++
		f.Badges = meilleur(f.Badges, badgesDe(analyseDe(an), res))
		if ajoute > f.AjouteLe {
			f.AjouteLe = ajoute
		}
		if vu.Int64 == 1 {
			f.Vu = true
		} else if pos.Valid && duree.Float64 > 0 {
			f.Avance = max(f.Avance, pos.Float64/duree.Float64)
		}
	}
	return films, nil
}

func trier(films []FilmCourt, tri string) {
	switch tri {
	case "titre":
		sort.Slice(films, func(i, j int) bool { return cle(films[i].Titre) < cle(films[j].Titre) })
	case "annee":
		sort.Slice(films, func(i, j int) bool { return films[i].Annee > films[j].Annee })
	case "note":
		sort.Slice(films, func(i, j int) bool { return films[i].Note > films[j].Note })
	default: // ajout
		sort.Slice(films, func(i, j int) bool { return films[i].AjouteLe > films[j].AjouteLe })
	}
}

func (a *App) apiFilms(w http.ResponseWriter, r *http.Request) {
	films, err := a.listeFilms(profilDe(r), "")
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	trier(films, r.URL.Query().Get("tri"))
	if films == nil {
		films = []FilmCourt{}
	}
	repondre(w, 200, films)
}

func (a *App) apiFilm(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	profil := profilDe(r)
	var f struct {
		ID            int64     `json:"id"`
		TMDB          int64     `json:"tmdb_id,omitempty"`
		Titre         string    `json:"titre"`
		TitreOriginal string    `json:"titre_original,omitempty"`
		Annee         int       `json:"annee,omitempty"`
		Resume        string    `json:"resume,omitempty"`
		Slogan        string    `json:"slogan,omitempty"`
		Affiche       string    `json:"affiche,omitempty"`
		Fond          string    `json:"fond,omitempty"`
		Note          float64   `json:"note,omitempty"`
		Duree         int       `json:"duree,omitempty"`
		Genres        string    `json:"genres,omitempty"`
		Age           string    `json:"age,omitempty"`
		Sortie        string    `json:"sortie,omitempty"`
		Saga          any       `json:"saga,omitempty"`
		Versions      []Version `json:"versions"`
		Enfants       any       `json:"enfants,omitempty"` // pour les adultes : le choix forcé et les âges qui voient ce film
	}
	var sagaID int64
	var affiche, fond string
	err := a.db.QueryRow(`SELECT id, IFNULL(tmdb_id,0), titre, IFNULL(titre_original,''), IFNULL(annee,0), IFNULL(resume,''),
		IFNULL(slogan,''), IFNULL(affiche,''), IFNULL(fond,''), IFNULL(note,0), IFNULL(duree,0), IFNULL(genres,''), IFNULL(age,''),
		IFNULL(sortie,''), IFNULL(saga_id,0) FROM films WHERE id=?`, id).Scan(&f.ID, &f.TMDB, &f.Titre, &f.TitreOriginal, &f.Annee,
		&f.Resume, &f.Slogan, &affiche, &fond, &f.Note, &f.Duree, &f.Genres, &f.Age, &f.Sortie, &sagaID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !a.visiblePour(profil, "films", id)) {
		erreur(w, 404, "film inconnu")
		return
	} else if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	f.Affiche, f.Fond = urlImage("w500", affiche), urlImage("original", fond)
	f.Versions, err = a.versions(profil, `x.groupe IN (SELECT cle FROM groupes WHERE film_id=?)`, id)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	if sagaID != 0 {
		if s, err := a.saga(sagaID, profil); err == nil {
			f.Saga = s
		}
	}
	if !a.estEnfant(profil) {
		f.Enfants = a.pourEnfants("film", id)
	}
	repondre(w, 200, f)
}

func (a *App) apiCorriger(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		var corps struct {
			TMDB int `json:"tmdb_id"`
		}
		if !ok || lireCorps(r, &corps) != nil || corps.TMDB <= 0 {
			erreur(w, 400, "il faut {\"tmdb_id\": …}")
			return
		}
		if !a.tmdb.actif() {
			erreur(w, 409, "pas de clé TMDB dans les réglages")
			return
		}
		if err := a.corriger(genre, id, corps.TMDB); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		// La fiche corrigée a un nouvel identifiant : l'appli s'en sert pour rouvrir la bonne page.
		var nouveau int64
		a.db.QueryRow(`SELECT id FROM `+tablePour(genre)+` WHERE tmdb_id=?`, corps.TMDB).Scan(&nouveau)
		repondre(w, 200, map[string]any{"message": "corrigé", "id": nouveau})
	}
}

// ---------- sagas ----------

type FilmSaga struct {
	TMDB    int64      `json:"tmdb_id"`
	Titre   string     `json:"titre"`
	Annee   int        `json:"annee,omitempty"`
	Sortie  string     `json:"sortie,omitempty"`
	Affiche string     `json:"affiche,omitempty"`
	Resume  string     `json:"resume,omitempty"`
	Film    *FilmCourt `json:"film,omitempty"` // nil = pas sur le NAS (affiché en grisé)
}

func (a *App) saga(id, profil int64) (map[string]any, error) {
	var nom, resume, affiche, fond string
	if err := a.db.QueryRow(`SELECT nom, IFNULL(resume,''), IFNULL(affiche,''), IFNULL(fond,'') FROM sagas WHERE id=?`, id).
		Scan(&nom, &resume, &affiche, &fond); err != nil {
		return nil, err
	}
	appliquerChoix(a.imagesChoisies(), "saga:"+strconv.FormatInt(id, 10), &affiche, &fond)
	cle := "saga:" + strconv.FormatInt(id, 10)
	dans := `(f.saga_id = ? OR f.id IN (SELECT g.id FROM ajouts_groupes g WHERE g.genre='film' AND g.cle=?))`
	presents, err := a.listeFilms(profil, dans, id, cle)
	if err != nil {
		return nil, err
	}
	parTMDB := map[int64]*FilmCourt{}
	rows, err := a.db.Query(`SELECT f.id, IFNULL(f.tmdb_id,0) FROM films f WHERE `+dans, id, cle)
	if err != nil {
		return nil, err
	}
	idTMDB := map[int64]int64{}
	for rows.Next() {
		var fid, t int64
		rows.Scan(&fid, &t)
		idTMDB[fid] = t
	}
	rows.Close()
	for i := range presents {
		parTMDB[idTMDB[presents[i].ID]] = &presents[i]
	}
	rows, err = a.db.Query(`SELECT tmdb_id, IFNULL(titre,''), IFNULL(annee,0), IFNULL(sortie,''), IFNULL(affiche,''), IFNULL(resume,'')
		FROM saga_films WHERE saga_id=? ORDER BY CASE WHEN IFNULL(sortie,'')='' THEN '9999' ELSE sortie END`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	films := []FilmSaga{}
	aujourdhui := time.Now().Format("2006-01-02")
	nbPresents := 0
	for rows.Next() {
		var f FilmSaga
		var aff string
		rows.Scan(&f.TMDB, &f.Titre, &f.Annee, &f.Sortie, &aff, &f.Resume)
		f.Affiche = urlImage("w342", aff)
		f.Film = parTMDB[f.TMDB]
		if f.Film != nil {
			nbPresents++
		} else if f.Sortie == "" || f.Sortie > aujourdhui {
			continue // pas encore sorti : on ne le montre pas comme « manquant »
		}
		films = append(films, f)
		delete(parTMDB, f.TMDB)
	}
	// films ajoutés à la main (absents de la collection TMDB), rangés par date de sortie
	for t, fc := range parTMDB {
		f := FilmSaga{TMDB: t, Titre: fc.Titre, Annee: fc.Annee, Affiche: fc.Affiche, Film: fc}
		a.db.QueryRow(`SELECT IFNULL(sortie,''), IFNULL(resume,'') FROM films WHERE id=?`, fc.ID).Scan(&f.Sortie, &f.Resume)
		films = append(films, f)
		nbPresents++
	}
	sort.SliceStable(films, func(i, j int) bool {
		di, dj := films[i].Sortie, films[j].Sortie
		if di == "" {
			di = "9999"
		}
		if dj == "" {
			dj = "9999"
		}
		return di < dj
	})
	return map[string]any{"id": id, "nom": nom, "resume": resume, "affiche": urlImage("w342", affiche),
		"fond": urlImage("original", fond), "films": films, "presents": nbPresents, "total": len(films)}, nil
}

func (a *App) apiSagas(w http.ResponseWriter, r *http.Request) {
	choix := a.imagesChoisies()
	dansSaga := "(" + filmDansSaga + ") AND " + a.filtreProfil(profilDe(r), "f")
	rows, err := a.db.Query(`SELECT s.id, s.nom, IFNULL(s.affiche,''), IFNULL(s.fond,''),
		(SELECT COUNT(*) FROM films f WHERE `+dansSaga+`),
		(SELECT COUNT(*) FROM saga_films sf WHERE sf.saga_id = s.id AND IFNULL(sf.sortie,'') <> '' AND sf.sortie <= ?)
		FROM sagas s WHERE EXISTS (SELECT 1 FROM films f WHERE `+dansSaga+`) ORDER BY s.nom`, time.Now().Format("2006-01-02"))
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	defer rows.Close()
	l := []map[string]any{}
	for rows.Next() {
		var id int64
		var nom, aff, fond string
		var presents, total int
		rows.Scan(&id, &nom, &aff, &fond, &presents, &total)
		appliquerChoix(choix, "saga:"+strconv.FormatInt(id, 10), &aff, &fond)
		l = append(l, map[string]any{"id": id, "nom": nom, "affiche": urlImage("w342", aff), "fond": urlImage("original", fond),
			"presents": presents, "total": max(total, presents)})
	}
	repondre(w, 200, l)
}

func (a *App) apiSaga(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	s, err := a.saga(id, profilDe(r))
	if errors.Is(err, sql.ErrNoRows) {
		erreur(w, 404, "saga inconnue")
		return
	} else if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	repondre(w, 200, s)
}

// ---------- séries ----------

type SerieCourte struct {
	ID       int64  `json:"id"`
	Titre    string `json:"titre"`
	Annee    int    `json:"annee,omitempty"`
	Affiche  string `json:"affiche,omitempty"`
	Fond     string `json:"fond,omitempty"`
	Genres   string `json:"genres,omitempty"`
	Age      string `json:"age,omitempty"`
	Episodes int    `json:"episodes"`
	Saisons  int    `json:"saisons"`
	AVoir    int    `json:"a_voir"`
	MajLe    int64  `json:"maj_le"`
}

func (a *App) listeSeries(profil int64, condition string, args ...any) ([]SerieCourte, error) {
	if condition == "" {
		condition = "1=1"
	}
	condition = "(" + condition + ") AND " + a.filtreProfil(profil, "s")
	args = append([]any{profil}, args...)
	rows, err := a.db.Query(`SELECT s.id, s.titre, IFNULL(s.annee,0), IFNULL(s.affiche,''), IFNULL(s.fond,''), IFNULL(s.genres,''),
		IFNULL(s.age,''), IFNULL(s.maj_le, s.ajoute_le),
		COUNT(DISTINCT x.saison * 10000 + x.episode), COUNT(DISTINCT x.saison),
		COUNT(DISTINCT CASE WHEN IFNULL(p.vu,0) = 0 THEN x.saison * 10000 + x.episode END),
		MAX(x.ajoute_le)
		FROM series s JOIN groupes g ON g.serie_id = s.id JOIN fichiers x ON x.groupe = g.cle
		LEFT JOIN progression p ON p.fichier_id = x.id AND p.profil_id = ?
		WHERE `+condition+` GROUP BY s.id ORDER BY MAX(x.ajoute_le) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []SerieCourte{}
	for rows.Next() {
		var s SerieCourte
		var aff, fond string
		var dernier int64
		if err := rows.Scan(&s.ID, &s.Titre, &s.Annee, &aff, &fond, &s.Genres, &s.Age, &s.MajLe, &s.Episodes, &s.Saisons, &s.AVoir, &dernier); err != nil {
			return nil, err
		}
		s.Affiche, s.Fond = urlImage("w342", aff), urlImage("original", fond)
		s.MajLe = max(s.MajLe, dernier)
		l = append(l, s)
	}
	return l, nil
}

// racinesDeCategorie : noms des racines de séries d'une catégorie (« » = séries ordinaires).
func (a *App) racinesDeCategorie(categorie string) []any {
	l := []any{}
	for _, r := range a.cfg.Racines {
		if r.Type == "series" && r.Categorie == categorie {
			l = append(l, r.Nom)
		}
	}
	return l
}

// apiSeries : ?categorie=mangas pour une catégorie à part ; sans, les séries ordinaires seulement.
func (a *App) apiSeries(w http.ResponseWriter, r *http.Request) {
	racines := a.racinesDeCategorie(r.URL.Query().Get("categorie"))
	if len(racines) == 0 {
		repondre(w, 200, []SerieCourte{})
		return
	}
	marques := strings.TrimSuffix(strings.Repeat("?,", len(racines)), ",")
	l, err := a.listeSeries(profilDe(r), "x.racine IN ("+marques+")", racines...)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	if r.URL.Query().Get("tri") == "titre" {
		sort.Slice(l, func(i, j int) bool { return cle(l[i].Titre) < cle(l[j].Titre) })
	}
	repondre(w, 200, l)
}

type EpisodeFiche struct {
	Saison    int       `json:"saison"`
	Episode   int       `json:"episode"`
	Titre     string    `json:"titre,omitempty"`
	Resume    string    `json:"resume,omitempty"`
	Image     string    `json:"image,omitempty"`
	Diffusion string    `json:"diffusion,omitempty"`
	Duree     int       `json:"duree,omitempty"`
	Etat      string    `json:"etat"` // « present », « manquant », « a_venir »
	Versions  []Version `json:"versions,omitempty"`
}

func (a *App) apiSerie(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	profil := profilDe(r)
	fiche := map[string]any{}
	var tmdbID int64
	var titre, orig, resume, aff, fond, genres, age, statut string
	var annee int
	var note float64
	err := a.db.QueryRow(`SELECT IFNULL(tmdb_id,0), titre, IFNULL(titre_original,''), IFNULL(annee,0), IFNULL(resume,''),
		IFNULL(affiche,''), IFNULL(fond,''), IFNULL(note,0), IFNULL(genres,''), IFNULL(age,''), IFNULL(statut,'')
		FROM series WHERE id=?`, id).Scan(&tmdbID, &titre, &orig, &annee, &resume, &aff, &fond, &note, &genres, &age, &statut)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !a.visiblePour(profil, "series", id)) {
		erreur(w, 404, "série inconnue")
		return
	} else if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	fiche["id"], fiche["tmdb_id"], fiche["titre"], fiche["titre_original"], fiche["annee"] = id, tmdbID, titre, orig, annee
	fiche["resume"], fiche["affiche"], fiche["fond"], fiche["note"] = resume, urlImage("w500", aff), urlImage("original", fond), note
	fiche["genres"], fiche["age"], fiche["statut"] = genres, age, statut

	versions, err := a.versions(profil, `x.groupe IN (SELECT cle FROM groupes WHERE serie_id=?)`, id)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	type cleEp struct{ s, e int }
	eps := map[cleEp]*EpisodeFiche{}
	ordre := []cleEp{}
	ajouter := func(k cleEp) *EpisodeFiche {
		if e, ok := eps[k]; ok {
			return e
		}
		e := &EpisodeFiche{Saison: k.s, Episode: k.e, Etat: "manquant"}
		eps[k] = e
		ordre = append(ordre, k)
		return e
	}
	rows, err := a.db.Query(`SELECT saison, episode, IFNULL(titre,''), IFNULL(resume,''), IFNULL(image,''), IFNULL(diffusion,''), IFNULL(duree,0)
		FROM episodes_tmdb WHERE serie_id=?`, id)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	aujourdhui := time.Now().Format("2006-01-02")
	for rows.Next() {
		var k cleEp
		var t, res, img, diff string
		var duree int
		rows.Scan(&k.s, &k.e, &t, &res, &img, &diff, &duree)
		e := ajouter(k)
		e.Titre, e.Resume, e.Image, e.Diffusion, e.Duree = t, res, urlImage("w300", img), diff, duree
		if diff == "" || diff > aujourdhui {
			e.Etat = "a_venir"
		}
	}
	rows.Close()
	for _, v := range versions {
		fin := max(v.EpisodeFin, v.Episode)
		for n := v.Episode; n <= fin; n++ {
			e := ajouter(cleEp{v.Saison, n})
			e.Etat = "present"
			e.Versions = append(e.Versions, v)
		}
	}
	sort.Slice(ordre, func(i, j int) bool {
		if ordre[i].s != ordre[j].s {
			return ordre[i].s < ordre[j].s
		}
		return ordre[i].e < ordre[j].e
	})
	// Saisons : celles qui ont au moins un fichier, plus les « Spéciaux » seulement s'ils sont présents.
	type saison struct {
		Numero   int             `json:"numero"`
		Nom      string          `json:"nom"`
		Resume   string          `json:"resume,omitempty"`
		Affiche  string          `json:"affiche,omitempty"`
		Presents int             `json:"presents"`
		Absente  bool            `json:"absente,omitempty"` // aucun épisode sur le NAS (à demander)
		Episodes []*EpisodeFiche `json:"episodes"`
	}
	infos := map[int]*saison{}
	rows, err = a.db.Query(`SELECT numero, IFNULL(nom,''), IFNULL(resume,''), IFNULL(affiche,'') FROM saisons WHERE serie_id=?`, id)
	if err == nil {
		for rows.Next() {
			s := &saison{}
			var aff string
			rows.Scan(&s.Numero, &s.Nom, &s.Resume, &aff)
			s.Affiche = urlImage("w342", aff)
			infos[s.Numero] = s
		}
		rows.Close()
	}
	var saisons []*saison
	parNumero := map[int]*saison{}
	for _, k := range ordre {
		s, ok := parNumero[k.s]
		if !ok {
			s = infos[k.s]
			if s == nil {
				s = &saison{Numero: k.s}
			}
			if s.Nom == "" {
				s.Nom = "Saison " + strconv.Itoa(k.s)
			}
			s.Episodes = []*EpisodeFiche{}
			parNumero[k.s] = s
			saisons = append(saisons, s)
		}
		e := eps[k]
		if e.Etat == "present" {
			s.Presents++
		}
		s.Episodes = append(s.Episodes, e)
	}
	// Les saisons absentes du NAS restent visibles (grisées, à demander), sauf les « Spéciaux »
	// et celles dont aucun épisode n'est encore sorti.
	garde := []*saison{}
	for _, s := range saisons {
		sortie := false
		for _, e := range s.Episodes {
			if e.Etat != "a_venir" {
				sortie = true
			}
		}
		if s.Presents > 0 || (s.Numero > 0 && sortie) {
			s.Absente = s.Presents == 0
			garde = append(garde, s)
		}
	}
	fiche["saisons"] = garde
	if !a.estEnfant(profil) {
		fiche["enfants"] = a.pourEnfants("serie", id)
	}
	repondre(w, 200, fiche)
}

// ---------- fichier seul ----------

func (a *App) apiFichier(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	l, err := a.versions(profilDe(r), "x.id = ?", id)
	if err != nil || len(l) == 0 {
		erreur(w, 404, "fichier inconnu")
		return
	}
	v := l[0]
	rep := map[string]any{"version": v}
	var genre string
	var filmID, serieID sql.NullInt64
	a.db.QueryRow(`SELECT x.genre, g.film_id, g.serie_id FROM fichiers x JOIN groupes g ON g.cle = x.groupe WHERE x.id=?`, id).
		Scan(&genre, &filmID, &serieID)
	rep["genre"] = genre
	if filmID.Valid {
		var titre string
		var fond string
		a.db.QueryRow(`SELECT titre, IFNULL(fond,'') FROM films WHERE id=?`, filmID.Int64).Scan(&titre, &fond)
		rep["film"] = map[string]any{"id": filmID.Int64, "titre": titre, "fond": urlImage("w1280", fond)} // fond : écran de chargement
	}
	if serieID.Valid {
		var titre, titreEp string
		var fond string
		a.db.QueryRow(`SELECT titre, IFNULL(fond,'') FROM series WHERE id=?`, serieID.Int64).Scan(&titre, &fond)
		a.db.QueryRow(`SELECT IFNULL(titre,'') FROM episodes_tmdb WHERE serie_id=? AND saison=? AND episode=?`, serieID.Int64, v.Saison, v.Episode).Scan(&titreEp)
		rep["serie"] = map[string]any{"id": serieID.Int64, "titre": titre, "titre_episode": titreEp, "fond": urlImage("w1280", fond)}
		if in := a.introDe(id, serieID.Int64, v.Saison, v.Analyse); in != nil {
			rep["intro"] = in
		}
		if suivant := a.episodeSuivant(serieID.Int64, v.Saison, max(v.Episode, v.EpisodeFin)); suivant != 0 {
			rep["suivant"] = suivant
		}
	}
	rep["sous_titres_externes"] = a.sousTitresDe(id) // ajoutés depuis l'appli, ou posés à côté de la vidéo
	repondre(w, 200, rep)
}

// episodeSuivant : le fichier de l'épisode qui suit (0 = aucun).
func (a *App) episodeSuivant(serie int64, saison, episode int) int64 {
	var id int64
	a.db.QueryRow(`SELECT x.id FROM fichiers x JOIN groupes g ON g.cle = x.groupe
		WHERE g.serie_id = ? AND (x.saison > ? OR (x.saison = ? AND x.episode > ?)) AND x.saison > 0
		ORDER BY x.saison, x.episode, x.taille DESC LIMIT 1`, serie, saison, saison, episode).Scan(&id)
	return id
}

// ---------- progression ----------

func (a *App) apiProgression(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Profil   int64   `json:"profil_id"`
		Fichier  int64   `json:"fichier_id"`
		Position float64 `json:"position"`
		Duree    float64 `json:"duree"`
	}
	if lireCorps(r, &c) != nil || c.Profil <= 0 || c.Fichier <= 0 {
		erreur(w, 400, "il faut profil_id, fichier_id, position, duree")
		return
	}
	// « Vu » quand il reste moins de 8 % (le générique) ou moins de 2 minutes.
	vu := c.Duree > 0 && (c.Position/c.Duree >= 0.92 || c.Duree-c.Position < 120 && c.Duree > 600)
	position := c.Position
	if vu {
		position = 0
	}
	_, err := a.db.Exec(`INSERT INTO progression(profil_id, fichier_id, position, duree, vu, maj_le) VALUES(?,?,?,?,?,?)
		ON CONFLICT(profil_id, fichier_id) DO UPDATE SET position=excluded.position, duree=excluded.duree,
		vu=MAX(progression.vu, excluded.vu), maj_le=excluded.maj_le`,
		c.Profil, c.Fichier, position, c.Duree, vu, time.Now().Unix())
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	repondre(w, 200, map[string]any{"vu": vu})
}

// apiVu : marquer vu / pas vu un fichier, un film, une saison ou une série entière.
func (a *App) apiVu(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Profil  int64 `json:"profil_id"`
		Fichier int64 `json:"fichier_id"`
		Film    int64 `json:"film_id"`
		Serie   int64 `json:"serie_id"`
		Saison  *int  `json:"saison"`
		Vu      bool  `json:"vu"`
	}
	if lireCorps(r, &c) != nil || c.Profil <= 0 {
		erreur(w, 400, "il faut profil_id")
		return
	}
	var condition string
	var args []any
	switch {
	case c.Fichier > 0:
		condition, args = "x.id = ?", []any{c.Fichier}
	case c.Film > 0:
		condition, args = "g.film_id = ?", []any{c.Film}
	case c.Serie > 0 && c.Saison != nil:
		condition, args = "g.serie_id = ? AND x.saison = ?", []any{c.Serie, *c.Saison}
	case c.Serie > 0:
		condition, args = "g.serie_id = ?", []any{c.Serie}
	default:
		erreur(w, 400, "il faut fichier_id, film_id ou serie_id")
		return
	}
	rows, err := a.db.Query(`SELECT x.id FROM fichiers x JOIN groupes g ON g.cle = x.groupe WHERE `+condition, args...)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	maintenant := time.Now().Unix()
	for _, id := range ids {
		a.db.Exec(`INSERT INTO progression(profil_id, fichier_id, position, duree, vu, maj_le) VALUES(?,?,0,0,?,?)
			ON CONFLICT(profil_id, fichier_id) DO UPDATE SET vu=excluded.vu, position=0, maj_le=excluded.maj_le`,
			c.Profil, id, c.Vu, maintenant)
	}
	repondre(w, 200, map[string]any{"fichiers": len(ids)})
}

// ---------- accueil ----------

func (a *App) apiAccueil(w http.ResponseWriter, r *http.Request) {
	profil := profilDe(r)
	type Reprise struct {
		Fichier  int64   `json:"fichier_id"`
		Genre    string  `json:"genre"`
		Titre    string  `json:"titre"`
		Detail   string  `json:"detail,omitempty"` // « S02E05 · Le clown »
		Image    string  `json:"image,omitempty"`
		Fond     string  `json:"fond,omitempty"`
		FilmID   int64   `json:"film_id,omitempty"`
		SerieID  int64   `json:"serie_id,omitempty"`
		Position float64 `json:"position"`
		Duree    float64 `json:"duree"`
		Suivant  bool    `json:"suivant,omitempty"` // épisode suivant (pas encore commencé)
		MajLe    int64   `json:"maj_le"`
	}
	reprises := []Reprise{}
	if profil > 0 {
		// Dernière activité par film / par série.
		rows, err := a.db.Query(`SELECT x.id, x.genre, IFNULL(g.film_id,0), IFNULL(g.serie_id,0), IFNULL(x.saison,0), IFNULL(x.episode,0),
			IFNULL(x.episode_fin,0), p.position, p.duree, p.vu, p.maj_le
			FROM progression p JOIN fichiers x ON x.id = p.fichier_id JOIN groupes g ON g.cle = x.groupe
			WHERE p.profil_id = ? AND p.maj_le > ? ORDER BY p.maj_le DESC`, profil, time.Now().AddDate(0, -3, 0).Unix())
		if err == nil {
			type ligne struct {
				fichier, film, serie int64
				genre                string
				s, e, ef             int
				pos, duree           float64
				vu                   bool
				maj                  int64
			}
			var lignes []ligne
			for rows.Next() {
				var l ligne
				rows.Scan(&l.fichier, &l.genre, &l.film, &l.serie, &l.s, &l.e, &l.ef, &l.pos, &l.duree, &l.vu, &l.maj)
				lignes = append(lignes, l)
			}
			rows.Close()
			vus := map[string]bool{}
			for _, l := range lignes {
				k := "f" + strconv.FormatInt(l.film, 10)
				if l.serie != 0 {
					k = "s" + strconv.FormatInt(l.serie, 10)
				}
				if vus[k] {
					continue
				}
				vus[k] = true
				rp := Reprise{Fichier: l.fichier, Genre: l.genre, FilmID: l.film, SerieID: l.serie, Position: l.pos, Duree: l.duree, MajLe: l.maj}
				if l.vu || l.pos < 30 {
					if l.serie == 0 || !l.vu {
						continue // film fini, ou à peine commencé
					}
					// Série : on propose l'épisode suivant, s'il n'a pas déjà été vu.
					suivant := a.episodeSuivant(l.serie, l.s, max(l.e, l.ef))
					if suivant == 0 || a.compter(`SELECT COUNT(*) FROM progression WHERE profil_id=? AND fichier_id=? AND vu=1`, profil, suivant) > 0 {
						continue
					}
					rp.Fichier, rp.Suivant, rp.Position, rp.Duree = suivant, true, 0, 0
					a.db.QueryRow(`SELECT IFNULL(saison,0), IFNULL(episode,0) FROM fichiers WHERE id=?`, suivant).Scan(&l.s, &l.e)
				}
				if l.serie != 0 {
					var aff, fond, titreEp, img string
					a.db.QueryRow(`SELECT titre, IFNULL(affiche,''), IFNULL(fond,'') FROM series WHERE id=?`, l.serie).Scan(&rp.Titre, &aff, &fond)
					a.db.QueryRow(`SELECT IFNULL(titre,''), IFNULL(image,'') FROM episodes_tmdb WHERE serie_id=? AND saison=? AND episode=?`, l.serie, l.s, l.e).Scan(&titreEp, &img)
					rp.Detail = "S" + deuxChiffres(l.s) + "E" + deuxChiffres(l.e)
					if titreEp != "" {
						rp.Detail += " · " + titreEp
					}
					rp.Image, rp.Fond = urlImage("w300", img), urlImage("original", fond)
					if rp.Image == "" {
						rp.Image = urlImage("w780", fond)
					}
				} else {
					var aff, fond string
					a.db.QueryRow(`SELECT titre, IFNULL(affiche,''), IFNULL(fond,'') FROM films WHERE id=?`, l.film).Scan(&rp.Titre, &aff, &fond)
					rp.Image, rp.Fond = urlImage("w780", fond), urlImage("original", fond)
				}
				reprises = append(reprises, rp)
				if len(reprises) >= 20 {
					break
				}
			}
		}
	}
	films, _ := a.listeFilms(profil, "")
	trier(films, "ajout")
	if len(films) > 20 {
		films = films[:20]
	}
	series, _ := a.listeSeries(profil, "")
	if len(series) > 20 {
		series = series[:20]
	}
	if films == nil {
		films = []FilmCourt{}
	}
	repondre(w, 200, map[string]any{"reprendre": reprises, "films_recents": films, "series_recentes": series})
}

func deuxChiffres(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// ---------- recherche ----------

func (a *App) apiRecherche(w http.ResponseWriter, r *http.Request) {
	q := cle(r.URL.Query().Get("q"))
	if len(q) < 2 {
		repondre(w, 200, map[string]any{"films": []any{}, "series": []any{}})
		return
	}
	profil := profilDe(r)
	films, _ := a.listeFilms(profil, "")
	var fl []FilmCourt
	for _, f := range films {
		if strings.Contains(cle(f.Titre), q) {
			fl = append(fl, f)
		}
	}
	// Titres originaux aussi (« Harry Potter » trouve « Harry Potter à l'école des sorciers »).
	series, _ := a.listeSeries(profil, "")
	var sl []SerieCourte
	for _, s := range series {
		if strings.Contains(cle(s.Titre), q) {
			sl = append(sl, s)
		}
	}
	if fl == nil {
		fl = []FilmCourt{}
	}
	if sl == nil {
		sl = []SerieCourte{}
	}
	repondre(w, 200, map[string]any{"films": fl, "series": sl})
}

// ---------- profils ----------

type Profil struct {
	ID      int64  `json:"id"`
	Nom     string `json:"nom"`
	Avatar  string `json:"avatar,omitempty"`
	AvecPin bool   `json:"avec_pin"`
	Enfant  bool   `json:"enfant"`
	Age     int    `json:"age_max,omitempty"` // âge d'un profil enfant (6, 10, 12, 16)
}

func empreintePin(pin string) string {
	sel := make([]byte, 8)
	rand.Read(sel)
	h := sha256.Sum256(append(sel, []byte(pin)...))
	return hex.EncodeToString(sel) + "$" + hex.EncodeToString(h[:])
}

func pinCorrect(empreinte, pin string) bool {
	morceaux := strings.SplitN(empreinte, "$", 2)
	if len(morceaux) != 2 {
		return false
	}
	sel, err := hex.DecodeString(morceaux[0])
	if err != nil {
		return false
	}
	h := sha256.Sum256(append(sel, []byte(pin)...))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(h[:])), []byte(morceaux[1])) == 1
}

func (a *App) apiProfils(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`SELECT id, nom, IFNULL(avatar,''), IFNULL(pin,'') <> '', enfant, IFNULL(age_max,0) FROM profils ORDER BY id`)
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	defer rows.Close()
	l := []Profil{}
	for rows.Next() {
		var p Profil
		rows.Scan(&p.ID, &p.Nom, &p.Avatar, &p.AvecPin, &p.Enfant, &p.Age)
		if c := compteDe(r); c != nil && len(c.Profils) > 0 && !slices.Contains(c.Profils, p.ID) {
			continue // compte limité à certains profils (accès par internet)
		}
		if p.Enfant && p.Age == 0 {
			p.Age = 10
		}
		p.Enfant = p.Age > 0
		l = append(l, p)
	}
	repondre(w, 200, l)
}

type corpsProfil struct {
	Nom    *string `json:"nom"`
	Avatar *string `json:"avatar"`
	Pin    *string `json:"pin"` // "" = retirer le code
	Enfant *bool   `json:"enfant"`
	Age    *int    `json:"age_max"` // 0 = adulte, sinon 6, 10, 12 ou 16
	// Pour modifier un profil protégé : son code actuel.
	PinActuel string `json:"pin_actuel"`
}

func pinValide(p string) bool {
	if p == "" {
		return true
	}
	if len(p) < 4 || len(p) > 8 {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (a *App) apiCreerProfil(w http.ResponseWriter, r *http.Request) {
	var c corpsProfil
	if lireCorps(r, &c) != nil || c.Nom == nil || strings.TrimSpace(*c.Nom) == "" || len(*c.Nom) > 40 {
		erreur(w, 400, "il faut un nom (40 caractères au plus)")
		return
	}
	pin := ""
	if c.Pin != nil && *c.Pin != "" {
		if !pinValide(*c.Pin) {
			erreur(w, 400, "le code doit faire 4 à 8 chiffres")
			return
		}
		pin = empreintePin(*c.Pin)
	}
	avatar := ""
	if c.Avatar != nil && avatarValide(*c.Avatar) && !strings.HasPrefix(*c.Avatar, "/api/photos/") {
		avatar = *c.Avatar
	}
	age := 0
	if c.Enfant != nil && *c.Enfant {
		age = 10
	}
	if c.Age != nil {
		if *c.Age != 0 && niveauDe(*c.Age) == nil {
			erreur(w, 400, "âge inconnu (6, 10, 12 ou 16)")
			return
		}
		age = *c.Age
	}
	enfant := age > 0
	res, err := a.db.Exec(`INSERT INTO profils(nom, avatar, pin, enfant, age_max, cree_le) VALUES(?,?,?,?,?,?)`,
		strings.TrimSpace(*c.Nom), avatar, pin, enfant, age, time.Now().Unix())
	if err != nil {
		erreur(w, 409, "ce nom existe déjà")
		return
	}
	oublierEnfants()
	id, _ := res.LastInsertId()
	repondre(w, 201, Profil{ID: id, Nom: strings.TrimSpace(*c.Nom), Avatar: avatar, AvecPin: pin != "", Enfant: enfant, Age: age})
}

func (a *App) verifierProfil(id int64, pin string) (bool, error) {
	var empreinte string
	if err := a.db.QueryRow(`SELECT IFNULL(pin,'') FROM profils WHERE id=?`, id).Scan(&empreinte); err != nil {
		return false, err
	}
	return empreinte == "" || pinCorrect(empreinte, pin), nil
}

func (a *App) apiModifierProfil(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	var c corpsProfil
	if !ok || lireCorps(r, &c) != nil {
		erreur(w, 400, "requête invalide")
		return
	}
	bon, err := a.verifierProfil(id, c.PinActuel)
	if err != nil {
		erreur(w, 404, "profil inconnu")
		return
	}
	if !bon {
		erreur(w, 403, "code incorrect")
		return
	}
	if c.Nom != nil && strings.TrimSpace(*c.Nom) != "" {
		if _, err := a.db.Exec(`UPDATE profils SET nom=? WHERE id=?`, strings.TrimSpace(*c.Nom), id); err != nil {
			erreur(w, 409, "ce nom existe déjà")
			return
		}
	}
	if c.Avatar != nil && !strings.HasPrefix(*c.Avatar, "/api/photos/") { // une photo s'envoie par /photo
		if !avatarValide(*c.Avatar) {
			erreur(w, 400, "image de profil invalide")
			return
		}
		a.db.Exec(`UPDATE profils SET avatar=? WHERE id=?`, *c.Avatar, id)
		a.oublierPhotos(id, "")
	}
	// L'âge d'un profil ne se change pas depuis l'appli (un enfant pourrait s'en libérer) : page des réglages, avec son mot de passe.
	if c.Pin != nil {
		if !pinValide(*c.Pin) {
			erreur(w, 400, "le code doit faire 4 à 8 chiffres")
			return
		}
		e := ""
		if *c.Pin != "" {
			e = empreintePin(*c.Pin)
		}
		a.db.Exec(`UPDATE profils SET pin=? WHERE id=?`, e, id)
	}
	repondre(w, 200, map[string]string{"message": "enregistré"})
}

func (a *App) apiSupprimerProfil(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	var c corpsProfil
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	lireCorps(r, &c)
	bon, err := a.verifierProfil(id, c.PinActuel)
	if err != nil {
		erreur(w, 404, "profil inconnu")
		return
	}
	if !bon {
		erreur(w, 403, "code incorrect")
		return
	}
	a.db.Exec(`DELETE FROM progression WHERE profil_id=?`, id)
	a.db.Exec(`DELETE FROM profils WHERE id=?`, id)
	a.oublierPhotos(id, "")
	oublierEnfants()
	repondre(w, 200, map[string]string{"message": "supprimé"})
}

func (a *App) apiVerifierPin(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	var c struct {
		Pin string `json:"pin"`
	}
	if !ok || lireCorps(r, &c) != nil {
		erreur(w, 400, "requête invalide")
		return
	}
	bon, err := a.verifierProfil(id, c.Pin)
	if err != nil {
		erreur(w, 404, "profil inconnu")
		return
	}
	if !bon {
		time.Sleep(700 * time.Millisecond) // freine les essais en rafale
		erreur(w, 403, "code incorrect")
		return
	}
	repondre(w, 200, map[string]bool{"ok": true})
}

// fichierLocal : chemin sur le disque d'un fichier de la base.
func (a *App) fichierLocal(id int64) (string, error) {
	var racine, chemin string
	if err := a.db.QueryRow(`SELECT racine, chemin FROM fichiers WHERE id=?`, id).Scan(&racine, &chemin); err != nil {
		return "", err
	}
	complet, ok := a.cheminComplet(racine, chemin)
	if !ok {
		return "", os.ErrNotExist
	}
	return complet, nil
}
