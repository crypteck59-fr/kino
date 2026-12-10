package main

// Demandes par Jellyseerr / Overseerr : pour un film ou une série qui n'est pas sur le NAS,
// l'appli peut le « demander ». Kino transmet à Jellyseerr (clé gardée ici, jamais envoyée aux
// applis), qui passe la demande à Radarr / Sonarr avec ses propres réglages. Une fois le fichier
// rangé dans les dossiers, le scan de Kino le trouve comme d'habitude.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type seerr struct {
	url, cle string
	client   *http.Client

	mu    sync.Mutex
	cache map[string]etatCache
}

type etatCache struct {
	etat string
	le   time.Time
}

func nouveauSeerr(c *Config) *seerr {
	return &seerr{
		url:    strings.TrimRight(c.SeerrURL, "/"),
		cle:    c.SeerrCle,
		client: &http.Client{Timeout: 15 * time.Second},
		cache:  map[string]etatCache{},
	}
}

func (s *seerr) actif() bool { return s.url != "" && s.cle != "" }

func (s *seerr) appel(methode, chemin string, corps any, dest any) error {
	var lecteur io.Reader
	if corps != nil {
		b, _ := json.Marshal(corps)
		lecteur = bytes.NewReader(b)
	}
	req, err := http.NewRequest(methode, s.url+"/api/v1"+chemin, lecteur)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", s.cle)
	req.Header.Set("Accept", "application/json")
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rep, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("Jellyseerr injoignable")
	}
	defer rep.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(rep.Body, 4<<20))
	if rep.StatusCode >= 300 {
		var e struct{ Message string }
		_ = json.Unmarshal(b, &e)
		if e.Message == "" {
			e.Message = rep.Status
		}
		return fmt.Errorf("Jellyseerr : %s", e.Message)
	}
	if dest != nil {
		return json.Unmarshal(b, dest)
	}
	return nil
}

// Statuts de Jellyseerr (mediaInfo.status) → mots de l'appli.
func etatSeerr(statut int) string {
	switch statut {
	case 2:
		return "demande" // en attente d'accord
	case 3:
		return "en_cours" // envoyé à Radarr / Sonarr, téléchargement en cours
	case 4:
		return "partiel"
	case 5:
		return "disponible" // arrivé (le scan de Kino va le trouver)
	}
	return "" // jamais demandé
}

func cleSeerr(genre string, tmdb int64) string { return fmt.Sprintf("%s:%d", genre, tmdb) }

// etat : où en est ce titre dans Jellyseerr (cache de 2 minutes).
func (s *seerr) etat(genre string, tmdb int64) (string, error) {
	k := cleSeerr(genre, tmdb)
	s.mu.Lock()
	if c, ok := s.cache[k]; ok && time.Since(c.le) < 2*time.Minute {
		s.mu.Unlock()
		return c.etat, nil
	}
	s.mu.Unlock()
	var r struct {
		MediaInfo *struct {
			Status int `json:"status"`
		} `json:"mediaInfo"`
	}
	if err := s.appel("GET", fmt.Sprintf("/%s/%d", typeSeerr(genre), tmdb), nil, &r); err != nil {
		return "", err
	}
	e := ""
	if r.MediaInfo != nil {
		e = etatSeerr(r.MediaInfo.Status)
	}
	s.mu.Lock()
	s.cache[k] = etatCache{e, time.Now()}
	s.mu.Unlock()
	return e, nil
}

func typeSeerr(genre string) string {
	if genre == "serie" {
		return "tv"
	}
	return "movie"
}

// demander : envoie la demande (toutes les saisons pour une série).
func (s *seerr) demander(genre string, tmdb int64, choix []int) (string, error) {
	corps := map[string]any{"mediaType": typeSeerr(genre), "mediaId": tmdb}
	if genre == "serie" && len(choix) > 0 {
		corps["seasons"] = choix // seulement ces saisons
	} else if genre == "serie" {
		var tv struct {
			Seasons []struct {
				SeasonNumber int `json:"seasonNumber"`
			} `json:"seasons"`
		}
		if err := s.appel("GET", fmt.Sprintf("/tv/%d", tmdb), nil, &tv); err != nil {
			return "", err
		}
		saisons := []int{}
		for _, x := range tv.Seasons {
			if x.SeasonNumber > 0 {
				saisons = append(saisons, x.SeasonNumber)
			}
		}
		corps["seasons"] = saisons
	}
	var r struct {
		Status int `json:"status"` // 1 en attente, 2 accepté…
	}
	if err := s.appel("POST", "/request", corps, &r); err != nil {
		return "", err
	}
	e := "demande"
	if r.Status == 2 {
		e = "en_cours"
	}
	s.mu.Lock()
	s.cache[cleSeerr(genre, tmdb)] = etatCache{e, time.Now()}
	s.mu.Unlock()
	return e, nil
}

type titreSeerr struct {
	Genre   string `json:"genre"` // film | serie
	TMDB    int64  `json:"tmdb"`
	Saisons []int  `json:"saisons,omitempty"` // série : seulement ces saisons (sinon toutes)
}

// etatsSaisons : où en est chaque saison d'une série dans Jellyseerr (« 3 » → « en_cours »).
func (s *seerr) etatsSaisons(tmdb int64) (map[string]string, error) {
	var tv struct {
		MediaInfo *struct {
			Seasons []struct {
				SeasonNumber int `json:"seasonNumber"`
				Status       int `json:"status"`
			} `json:"seasons"`
			Requests []struct {
				Status  int `json:"status"` // 1 en attente, 2 acceptée, 3 refusée
				Seasons []struct {
					SeasonNumber int `json:"seasonNumber"`
				} `json:"seasons"`
			} `json:"requests"`
		} `json:"mediaInfo"`
	}
	if err := s.appel("GET", fmt.Sprintf("/tv/%d", tmdb), nil, &tv); err != nil {
		return nil, err
	}
	res := map[string]string{}
	if tv.MediaInfo == nil {
		return res, nil
	}
	for _, r := range tv.MediaInfo.Requests {
		if r.Status == 3 {
			continue
		}
		for _, x := range r.Seasons {
			res[strconv.Itoa(x.SeasonNumber)] = "demande"
		}
	}
	for _, x := range tv.MediaInfo.Seasons {
		if e := etatSeerr(x.Status); e != "" {
			res[strconv.Itoa(x.SeasonNumber)] = e
		}
	}
	return res, nil
}

// GET /api/demandes/serie/{tmdb} → {"1": "disponible", "3": "en_cours", …}
func (a *App) apiDemandesSaisons(w http.ResponseWriter, r *http.Request) {
	tmdb, ok := idDe(r, "tmdb")
	if !ok || !a.seerr.actif() {
		repondre(w, 200, map[string]string{})
		return
	}
	res, err := a.seerr.etatsSaisons(tmdb)
	if err != nil {
		repondre(w, 200, map[string]string{})
		return
	}
	repondre(w, 200, res)
}

// POST /api/demandes/etats {titres:[{genre,tmdb}]} → {"film:123": "en_cours", …}
func (a *App) apiDemandesEtats(w http.ResponseWriter, r *http.Request) {
	if !a.seerr.actif() {
		repondre(w, 200, map[string]string{})
		return
	}
	var q struct {
		Titres []titreSeerr `json:"titres"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q); err != nil {
		http.Error(w, "demande illisible", 400)
		return
	}
	if len(q.Titres) > 200 {
		q.Titres = q.Titres[:200]
	}
	res := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	places := make(chan struct{}, 6)
	for _, t := range q.Titres {
		if t.TMDB <= 0 || (t.Genre != "film" && t.Genre != "serie") {
			continue
		}
		wg.Add(1)
		go func(t titreSeerr) {
			defer wg.Done()
			places <- struct{}{}
			defer func() { <-places }()
			if e, err := a.seerr.etat(t.Genre, t.TMDB); err == nil && e != "" {
				mu.Lock()
				res[cleSeerr(t.Genre, t.TMDB)] = e
				mu.Unlock()
			}
		}(t)
	}
	wg.Wait()
	repondre(w, 200, res)
}

// POST /api/demandes {genre, tmdb} → {etat}
func (a *App) apiDemander(w http.ResponseWriter, r *http.Request) {
	if !a.seerr.actif() {
		repondre(w, 400, map[string]string{"erreur": "Jellyseerr n'est pas réglé sur le serveur"})
		return
	}
	var t titreSeerr
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&t); err != nil || t.TMDB <= 0 || (t.Genre != "film" && t.Genre != "serie") {
		repondre(w, 400, map[string]string{"erreur": "titre invalide"})
		return
	}
	e, err := a.seerr.demander(t.Genre, t.TMDB, t.Saisons)
	if err != nil {
		repondre(w, 502, map[string]string{"erreur": err.Error()})
		return
	}
	repondre(w, 200, map[string]string{"etat": e})
}
