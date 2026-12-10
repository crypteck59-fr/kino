package main

// Personnaliser une fiche depuis l'appli : actualiser depuis TMDB, choisir une autre affiche ou image de fond,
// chercher le bon titre quand Kino s'est trompé (la correction elle-même : apiCorriger).

import (
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// table : « films » ou « series » selon la route.
func tablePour(genre string) string {
	if genre == "serie" {
		return "series"
	}
	return "films"
}

func (a *App) tmdbDe(genre string, id int64) (int, bool) {
	var t sql.NullInt64
	if a.db.QueryRow(`SELECT tmdb_id FROM `+tablePour(genre)+` WHERE id=?`, id).Scan(&t) != nil {
		return 0, false
	}
	return int(t.Int64), true
}

// apiActualiser : relit la fiche sur TMDB (titre, résumé, images, saisons…) ; les images choisies à la main restent.
// Une fiche que TMDB ne connaissait pas est cherchée de nouveau.
func (a *App) apiActualiser(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		if !ok {
			erreur(w, 400, "identifiant invalide")
			return
		}
		if !a.tmdb.actif() {
			erreur(w, 409, "pas de clé TMDB dans les réglages")
			return
		}
		tmdb, existe := a.tmdbDe(genre, id)
		if !existe {
			erreur(w, 404, "fiche inconnue")
			return
		}
		var err error
		if tmdb > 0 {
			if genre == "serie" {
				_, err = a.enregistrerSerie(tmdb, sql.NullInt64{Int64: id, Valid: true})
			} else {
				_, err = a.enregistrerFilm(tmdb, sql.NullInt64{Int64: id, Valid: true})
			}
		} else {
			col := "film_id"
			if genre == "serie" {
				col = "serie_id"
			}
			a.db.Exec(`UPDATE groupes SET essaye_le=0 WHERE `+col+`=?`, id)
			a.identifierGroupes()
		}
		if err != nil {
			erreur(w, 502, "TMDB : "+err.Error())
			return
		}
		repondre(w, 200, map[string]any{"message": "actualisé", "id": id})
	}
}

type imageTMDB struct {
	Chemin  string  `json:"file_path"`
	Langue  string  `json:"iso_639_1"`
	Note    float64 `json:"vote_average"`
	Largeur int     `json:"width"`
}

// apiImagesTMDB : les affiches et images de fond proposées par TMDB pour cette fiche.
func (a *App) apiImagesTMDB(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		if !ok {
			erreur(w, 400, "identifiant invalide")
			return
		}
		tmdb, _ := a.tmdbDe(genre, id)
		if tmdb <= 0 || !a.tmdb.actif() {
			erreur(w, 409, "fiche sans TMDB : corrige-la d'abord")
			return
		}
		chemin := "/movie/"
		if genre == "serie" {
			chemin = "/tv/"
		}
		var rep struct {
			Affiches []imageTMDB `json:"posters"`
			Fonds    []imageTMDB `json:"backdrops"`
		}
		// Les affiches françaises d'abord, puis anglaises, puis sans texte.
		p := url.Values{"include_image_language": {"fr,en,null"}}
		if err := a.tmdb.get(chemin+strconv.Itoa(tmdb)+"/images", p, &rep); err != nil {
			erreur(w, 502, "TMDB : "+err.Error())
			return
		}
		var actuelle, fond string
		a.db.QueryRow(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM `+tablePour(genre)+` WHERE id=?`, id).Scan(&actuelle, &fond)
		liste := func(l []imageTMDB, taille string, max int) []map[string]any {
			rang := map[string]int{"fr": 0, "en": 1, "": 2}
			// tri stable : langue puis note
			for i := 1; i < len(l); i++ {
				for j := i; j > 0; j-- {
					x, y := l[j-1], l[j]
					rx, okx := rang[x.Langue]
					ry, oky := rang[y.Langue]
					if !okx {
						rx = 3
					}
					if !oky {
						ry = 3
					}
					if rx > ry || (rx == ry && x.Note < y.Note) {
						l[j-1], l[j] = y, x
					}
				}
			}
			out := []map[string]any{}
			for _, x := range l {
				if len(out) >= max {
					break
				}
				nom := sansBarre(x.Chemin)
				out = append(out, map[string]any{"chemin": nom, "url": urlImage(taille, nom), "langue": x.Langue})
			}
			return out
		}
		repondre(w, 200, map[string]any{
			"affiches": liste(rep.Affiches, "w342", 40), "fonds": liste(rep.Fonds, "w780", 30),
			"affiche_actuelle": actuelle, "fond_actuel": fond,
		})
	}
}

// apiChoisirImage : {"type":"affiche"|"fond","chemin":"abc.jpg"} ; chemin vide = revenir à l'image de TMDB.
func (a *App) apiChoisirImage(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		var corps struct {
			Type   string `json:"type"`
			Chemin string `json:"chemin"`
		}
		if !ok || lireCorps(r, &corps) != nil || (corps.Type != "affiche" && corps.Type != "fond") {
			erreur(w, 400, `il faut {"type":"affiche"|"fond","chemin":…}`)
			return
		}
		corps.Chemin = sansBarre(strings.TrimSpace(corps.Chemin))
		if corps.Chemin != "" && !reImage.MatchString(corps.Chemin) {
			erreur(w, 400, "image invalide")
			return
		}
		col, choisie := "affiche", "affiche_choisie"
		if corps.Type == "fond" {
			col, choisie = "fond", "fond_choisi"
		}
		t := tablePour(genre)
		if corps.Chemin == "" {
			a.db.Exec(`UPDATE `+t+` SET `+choisie+`=NULL WHERE id=?`, id)
			if tmdb, _ := a.tmdbDe(genre, id); tmdb > 0 && a.tmdb.actif() {
				if genre == "serie" {
					a.enregistrerSerie(tmdb, sql.NullInt64{Int64: id, Valid: true})
				} else {
					a.enregistrerFilm(tmdb, sql.NullInt64{Int64: id, Valid: true})
				}
			}
		} else if _, err := a.db.Exec(`UPDATE `+t+` SET `+col+`=?, `+choisie+`=? WHERE id=?`, corps.Chemin, corps.Chemin, id); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, map[string]string{"message": "image changée"})
	}
}

// apiChercherTMDB : ?genre=film|serie&q=…&annee=… : les titres possibles, pour corriger une fiche.
func (a *App) apiChercherTMDB(w http.ResponseWriter, r *http.Request) {
	if !a.tmdb.actif() {
		erreur(w, 409, "pas de clé TMDB dans les réglages")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		repondre(w, 200, []any{})
		return
	}
	chemin, champAnnee := "/search/movie", "year"
	if r.URL.Query().Get("genre") == "serie" {
		chemin, champAnnee = "/search/tv", "first_air_date_year"
	}
	p := url.Values{"query": {q}, "include_adult": {"false"}}
	if an := r.URL.Query().Get("annee"); an != "" {
		p.Set(champAnnee, an)
	}
	var rep struct {
		Results []struct {
			ID      int    `json:"id"`
			Titre   string `json:"title"`
			Nom     string `json:"name"`
			Orig    string `json:"original_title"`
			OrigNom string `json:"original_name"`
			Sortie  string `json:"release_date"`
			Debut   string `json:"first_air_date"`
			Affiche string `json:"poster_path"`
			Resume  string `json:"overview"`
		} `json:"results"`
	}
	if err := a.tmdb.get(chemin, p, &rep); err != nil {
		erreur(w, 502, "TMDB : "+err.Error())
		return
	}
	taille := "w154"
	if r.URL.Query().Get("affiches") == "grandes" { // résultats affichés en cartes (recherche)
		taille = "w342"
	}
	table := "films"
	if r.URL.Query().Get("genre") == "serie" {
		table = "series"
	}
	l := []map[string]any{}
	for i, x := range rep.Results {
		if i >= 12 {
			break
		}
		titre, orig, date := x.Titre+x.Nom, x.Orig+x.OrigNom, x.Sortie+x.Debut
		e := map[string]any{"tmdb_id": x.ID, "titre": titre, "titre_original": orig, "annee": anneeDe(date),
			"affiche": urlImage(taille, sansBarre(x.Affiche)), "resume": x.Resume}
		// Déjà sur le NAS ? (l'appli ne propose alors pas de le demander)
		var id int64
		if a.db.QueryRow(`SELECT id FROM `+table+` WHERE tmdb_id=?`, x.ID).Scan(&id) == nil {
			e["present_id"] = id
		}
		l = append(l, e)
	}
	repondre(w, 200, l)
}
