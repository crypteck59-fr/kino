package main

// Images de fond : TMDB donne par défaut une image souvent couverte de texte (titre, « un film de… »).
// On préfère la mieux notée des images SANS texte, en grande taille. Une image choisie à la main
// (Personnaliser) n'est jamais remplacée.

import (
	"log"
	"net/url"
	"strconv"
	"time"
)

// meilleurFond : chemin TMDB (sans « / ») de la meilleure image de fond sans texte, ou "".
func (a *App) meilleurFond(genre string, tmdb int) string {
	if !a.tmdb.actif() || tmdb <= 0 {
		return ""
	}
	chemin := "/movie/"
	if genre == "serie" {
		chemin = "/tv/"
	}
	var rep struct {
		Fonds []struct {
			imageTMDB
			Votes int `json:"vote_count"`
		} `json:"backdrops"`
	}
	if err := a.tmdb.get(chemin+strconv.Itoa(tmdb)+"/images", url.Values{"include_image_language": {"null"}}, &rep); err != nil {
		return ""
	}
	meilleur, score := "", -1.0
	for _, f := range rep.Fonds {
		if f.Langue != "" || f.Largeur < 1280 {
			continue
		}
		// la note compte surtout ; un peu de bonus pour les votes et la grande taille
		sc := f.Note*10 + float64(min(f.Votes, 20)) + float64(min(f.Largeur, 3840))/1000
		if sc > score {
			meilleur, score = sansBarre(f.Chemin), sc
		}
	}
	return meilleur
}

// refaireFonds : une fois pour toute la bibliothèque (au démarrage, doucement), puis pour chaque nouveau titre.
func (a *App) refaireFonds() {
	for _, t := range []struct{ table, genre string }{{"films", "film"}, {"series", "serie"}} {
		rows, err := a.db.Query(`SELECT id, tmdb_id FROM ` + t.table + ` WHERE IFNULL(tmdb_id,0) > 0 AND IFNULL(fond_auto,0) = 0`)
		if err != nil {
			continue
		}
		type el struct{ id, tmdb int64 }
		var l []el
		for rows.Next() {
			var e el
			rows.Scan(&e.id, &e.tmdb)
			l = append(l, e)
		}
		rows.Close()
		changes := 0
		for _, e := range l {
			if f := a.meilleurFond(t.genre, int(e.tmdb)); f != "" {
				a.db.Exec(`UPDATE `+t.table+` SET fond = COALESCE(fond_choisi, ?), fond_auto = 1 WHERE id = ?`, f, e.id)
				changes++
			} else {
				a.db.Exec(`UPDATE `+t.table+` SET fond_auto = 1 WHERE id = ?`, e.id)
			}
			time.Sleep(250 * time.Millisecond) // TMDB : on reste très en dessous de sa limite
		}
		if len(l) > 0 {
			log.Printf("images de fond sans texte : %d %s sur %d", changes, t.table, len(l))
		}
	}
}
