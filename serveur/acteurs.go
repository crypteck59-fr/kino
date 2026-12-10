package main

// Distribution d'un film ou d'une série : acteurs et rôles, d'après TMDB (gardée 1 jour en mémoire).

import (
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

type Acteur struct {
	Nom   string `json:"nom"`
	Role  string `json:"role,omitempty"`
	Photo string `json:"photo,omitempty"`
	TMDB  int64  `json:"tmdb_id"`
	Ep    int    `json:"episodes,omitempty"` // série : nombre d'épisodes joués
}

var (
	acteursMu    sync.Mutex
	acteursCache = map[string]struct {
		l  []Acteur
		le time.Time
	}{}
)

func (a *App) apiActeurs(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		if !ok {
			erreur(w, 400, "identifiant invalide")
			return
		}
		var tmdb int64
		a.db.QueryRow(`SELECT IFNULL(tmdb_id,0) FROM `+tablePour(genre)+` WHERE id=?`, id).Scan(&tmdb)
		if tmdb <= 0 || !a.tmdb.actif() {
			repondre(w, 200, []Acteur{})
			return
		}
		cle := genre + ":" + strconv.FormatInt(tmdb, 10)
		acteursMu.Lock()
		c, ok := acteursCache[cle]
		acteursMu.Unlock()
		if ok && time.Since(c.le) < 24*time.Hour {
			repondre(w, 200, c.l)
			return
		}
		l := []Acteur{}
		if genre == "film" {
			var rep struct {
				Cast []struct {
					ID         int64  `json:"id"`
					Nom        string `json:"name"`
					Personnage string `json:"character"`
					Photo      string `json:"profile_path"`
				} `json:"cast"`
			}
			if err := a.tmdb.get("/movie/"+strconv.FormatInt(tmdb, 10)+"/credits", url.Values{}, &rep); err != nil {
				erreur(w, 502, "TMDB : "+err.Error())
				return
			}
			for _, x := range rep.Cast {
				if len(l) >= 30 {
					break
				}
				l = append(l, Acteur{Nom: x.Nom, Role: x.Personnage, Photo: urlImage("w185", sansBarre(x.Photo)), TMDB: x.ID})
			}
		} else {
			// aggregate_credits : tous les acteurs de la série, avec leurs rôles et le nombre d'épisodes
			var rep struct {
				Cast []struct {
					ID    int64  `json:"id"`
					Nom   string `json:"name"`
					Photo string `json:"profile_path"`
					Roles []struct {
						Personnage string `json:"character"`
					} `json:"roles"`
					Episodes int `json:"total_episode_count"`
				} `json:"cast"`
			}
			if err := a.tmdb.get("/tv/"+strconv.FormatInt(tmdb, 10)+"/aggregate_credits", url.Values{}, &rep); err != nil {
				erreur(w, 502, "TMDB : "+err.Error())
				return
			}
			for _, x := range rep.Cast {
				if len(l) >= 30 {
					break
				}
				role := ""
				if len(x.Roles) > 0 {
					role = x.Roles[0].Personnage
				}
				l = append(l, Acteur{Nom: x.Nom, Role: role, Photo: urlImage("w185", sansBarre(x.Photo)), TMDB: x.ID, Ep: x.Episodes})
			}
		}
		acteursMu.Lock()
		acteursCache[cle] = struct {
			l  []Acteur
			le time.Time
		}{l, time.Now()}
		acteursMu.Unlock()
		repondre(w, 200, l)
	}
}
