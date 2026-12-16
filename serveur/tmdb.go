package main

// TMDB (themoviedb.org) : affiches, résumés, sagas, épisodes. Gratuit avec une clé.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type TMDB struct {
	cle, langue string
	base        string
	client      *http.Client
}

func nouveauTMDB(cle, langue string) *TMDB {
	base := os.Getenv("TMDB_BASE") // pour les essais (faux serveur)
	if base == "" {
		base = "https://api.themoviedb.org/3"
	}
	return &TMDB{cle: strings.TrimSpace(cle), langue: langue, base: base, client: &http.Client{Timeout: 20 * time.Second}}
}

func (t *TMDB) actif() bool { return t != nil && t.cle != "" }

var errIntrouvable = errors.New("introuvable sur TMDB")

func (t *TMDB) get(chemin string, params url.Values, dest any) error {
	if params == nil {
		params = url.Values{}
	}
	if params.Get("language") == "" && t.langue != "" {
		params.Set("language", t.langue)
	}
	jeton := len(t.cle) > 40 // jeton « v4 » (long) ou clé « v3 » (32 caractères)
	if !jeton {
		params.Set("api_key", t.cle)
	}
	for essai := 0; essai < 4; essai++ {
		req, _ := http.NewRequest("GET", t.base+chemin+"?"+params.Encode(), nil)
		if jeton {
			req.Header.Set("Authorization", "Bearer "+t.cle)
		}
		req.Header.Set("Accept", "application/json")
		rep, err := t.client.Do(req)
		if err != nil {
			time.Sleep(time.Duration(essai+1) * time.Second)
			continue
		}
		corps, _ := io.ReadAll(io.LimitReader(rep.Body, 8<<20))
		rep.Body.Close()
		switch {
		case rep.StatusCode == 429:
			attente, _ := strconv.Atoi(rep.Header.Get("Retry-After"))
			time.Sleep(time.Duration(max(attente, 1)) * time.Second)
			continue
		case rep.StatusCode == 404:
			return errIntrouvable
		case rep.StatusCode == 401:
			return errors.New("clé TMDB refusée")
		case rep.StatusCode != 200:
			return fmt.Errorf("TMDB %s : code %d", chemin, rep.StatusCode)
		}
		return json.Unmarshal(corps, dest)
	}
	return fmt.Errorf("TMDB %s : pas de réponse", chemin)
}

// ---------- recherche ----------

type resultatTMDB struct {
	ID         int     `json:"id"`
	Titre      string  `json:"title"`
	Nom        string  `json:"name"`
	TitreOrig  string  `json:"original_title"`
	NomOrig    string  `json:"original_name"`
	Sortie     string  `json:"release_date"`
	Diffusion  string  `json:"first_air_date"`
	Popularite float64 `json:"popularity"`
}

func anneeDe(date string) int {
	if len(date) >= 4 {
		a, _ := strconv.Atoi(date[:4])
		return a
	}
	return 0
}

var reNumeroFinal = regexp.MustCompile(`\s+\d{1,2}$`)

// requetes : les textes à essayer, du plus précis au plus large.
func requetes(titre, alt string) []string {
	var l []string
	ajoute := func(s string) {
		s = strings.TrimSpace(strings.NewReplacer(" - ", " ", " : ", " ").Replace(s))
		for _, x := range l {
			if strings.EqualFold(x, s) {
				return
			}
		}
		if s != "" {
			l = append(l, s)
		}
	}
	if alt != "" {
		ajoute(reNumeroFinal.ReplaceAllString(titre, "") + " " + alt) // « The Hobbit An Unexpected Journey »
		ajoute(alt)
	}
	ajoute(titre)
	// Repli : numéro de rangement devant (« 01 James Bond 007 contre Dr No »), sigle en trop à la fin (« Casino Royale UC »).
	sans := reNumeroRangement.ReplaceAllString(titre, "")
	ajoute(sans)
	ajoute(reSigleFinal.ReplaceAllString(sans, ""))
	return l
}

var (
	reNumeroRangement = regexp.MustCompile(`^\d{1,3}\s+`)
	reSigleFinal      = regexp.MustCompile(`\s+[A-Z]{2,3}$`)
)

// choisir : le meilleur résultat, en tenant compte de l'année (±1 an toléré).
func choisir(res []resultatTMDB, annee int, titre string) int {
	if len(res) == 0 {
		return 0
	}
	if annee == 0 {
		// Sans année : le titre exact d'abord, sinon le premier (TMDB trie par pertinence).
		for _, r := range res {
			if cle(r.Titre+r.Nom) == cle(titre) || cle(r.TitreOrig+r.NomOrig) == cle(titre) {
				return r.ID
			}
		}
		return res[0].ID
	}
	for _, r := range res {
		if anneeDe(r.Sortie+r.Diffusion) == annee {
			return r.ID
		}
	}
	for _, r := range res {
		if d := anneeDe(r.Sortie+r.Diffusion) - annee; d >= -1 && d <= 1 {
			return r.ID
		}
	}
	return 0
}

func (t *TMDB) chercher(genre, titre, alt string, annee int) (int, error) {
	chemin, champAnnee := "/search/movie", "year"
	if genre == "serie" {
		chemin, champAnnee = "/search/tv", "first_air_date_year"
	}
	for _, q := range requetes(titre, alt) {
		for _, avecAnnee := range []bool{true, false} {
			if avecAnnee && annee == 0 {
				continue
			}
			p := url.Values{"query": {q}, "include_adult": {"false"}}
			if avecAnnee {
				p.Set(champAnnee, strconv.Itoa(annee))
			}
			var rep struct {
				Results []resultatTMDB `json:"results"`
			}
			if err := t.get(chemin, p, &rep); err != nil {
				return 0, err
			}
			anneeVoulue := annee
			if genre == "serie" && !avecAnnee {
				anneeVoulue = 0 // l'année d'un nom de série est souvent celle de la saison, pas du début
			}
			if id := choisir(rep.Results, anneeVoulue, q); id != 0 {
				return id, nil
			}
		}
	}
	return 0, errIntrouvable
}

// ---------- fiches ----------

type genreTMDB struct {
	Nom string `json:"name"`
}

func nomsGenres(g []genreTMDB) string {
	var l []string
	for _, x := range g {
		l = append(l, x.Nom)
	}
	return strings.Join(l, ", ")
}

type ficheFilm struct {
	ID         int         `json:"id"`
	Titre      string      `json:"title"`
	TitreOrig  string      `json:"original_title"`
	Resume     string      `json:"overview"`
	Slogan     string      `json:"tagline"`
	Affiche    string      `json:"poster_path"`
	Fond       string      `json:"backdrop_path"`
	Sortie     string      `json:"release_date"`
	Duree      int         `json:"runtime"`
	Note       float64     `json:"vote_average"`
	Genres     []genreTMDB `json:"genres"`
	Collection *struct {
		ID int `json:"id"`
	} `json:"belongs_to_collection"`
	Sorties struct {
		Resultats []struct {
			Pays    string `json:"iso_3166_1"`
			Sorties []struct {
				Certif string `json:"certification"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
}

func (f *ficheFilm) age() string {
	for _, pays := range []string{"FR", "US"} {
		for _, r := range f.Sorties.Resultats {
			if r.Pays != pays {
				continue
			}
			for _, s := range r.Sorties {
				if s.Certif != "" {
					return pays + ":" + s.Certif
				}
			}
		}
	}
	return ""
}

type ficheSerie struct {
	ID      int         `json:"id"`
	Nom     string      `json:"name"`
	NomOrig string      `json:"original_name"`
	Resume  string      `json:"overview"`
	Affiche string      `json:"poster_path"`
	Fond    string      `json:"backdrop_path"`
	Debut   string      `json:"first_air_date"`
	Note    float64     `json:"vote_average"`
	Statut  string      `json:"status"`
	Genres  []genreTMDB `json:"genres"`
	Saisons []struct {
		Numero  int    `json:"season_number"`
		Nom     string `json:"name"`
		Resume  string `json:"overview"`
		Affiche string `json:"poster_path"`
		NbEp    int    `json:"episode_count"`
	} `json:"seasons"`
	Ages struct {
		Resultats []struct {
			Pays   string `json:"iso_3166_1"`
			Certif string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
}

func (s *ficheSerie) age() string {
	for _, pays := range []string{"FR", "US"} {
		for _, r := range s.Ages.Resultats {
			if r.Pays == pays && r.Certif != "" {
				return pays + ":" + r.Certif
			}
		}
	}
	return ""
}

type saisonTMDB struct {
	Episodes []struct {
		Numero    int    `json:"episode_number"`
		Nom       string `json:"name"`
		Resume    string `json:"overview"`
		Image     string `json:"still_path"`
		Diffusion string `json:"air_date"`
		Duree     int    `json:"runtime"`
	} `json:"episodes"`
}

type collectionTMDB struct {
	ID      int    `json:"id"`
	Nom     string `json:"name"`
	Resume  string `json:"overview"`
	Affiche string `json:"poster_path"`
	Fond    string `json:"backdrop_path"`
	Films   []struct {
		ID      int    `json:"id"`
		Titre   string `json:"title"`
		Sortie  string `json:"release_date"`
		Affiche string `json:"poster_path"`
		Resume  string `json:"overview"`
	} `json:"parts"`
}

// ---------- images (gardées en cache sur le NAS) ----------

var (
	reImage      = regexp.MustCompile(`^[A-Za-z0-9_-]{4,80}\.(jpg|png|svg|webp)$`)
	taillesImage = map[string]bool{"w92": true, "w154": true, "w185": true, "w300": true, "w342": true, "w500": true, "w780": true, "w1280": true, "original": true}
)

// image renvoie le chemin local de l'image, téléchargée au besoin.
func (a *App) image(taille, nom string) (string, error) {
	if !taillesImage[taille] || !reImage.MatchString(nom) {
		return "", errIntrouvable
	}
	if estImagePerso(nom) { // image envoyée depuis l'appli : la même pour toutes les tailles, jamais chez TMDB
		local := filepath.Join(a.dossierImagesPerso(), nom)
		if _, err := os.Stat(local); err != nil {
			return "", errIntrouvable
		}
		return local, nil
	}
	local := filepath.Join(a.cfg.dossierDonnees, "images", taille, nom)
	if _, err := os.Stat(local); err == nil {
		return local, nil
	}
	rep, err := a.tmdb.client.Get("https://image.tmdb.org/t/p/" + taille + "/" + nom)
	if err != nil {
		return "", err
	}
	defer rep.Body.Close()
	if rep.StatusCode != 200 {
		return "", fmt.Errorf("image %s : code %d", nom, rep.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return "", err
	}
	tmp := local + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, io.LimitReader(rep.Body, 20<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return local, os.Rename(tmp, local)
}

func journalTMDB(format string, args ...any) {
	log.Printf("tmdb : "+format, args...)
}
