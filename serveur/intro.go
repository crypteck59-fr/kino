package main

// « Passer le générique » des séries : d'après les chapitres du fichier (« Intro », « Opening »…),
// sinon d'après le générique marqué à la main dans le lecteur, une fois pour toute la saison
// (ou pour un seul épisode quand il n'est pas au même moment), sinon trouvé tout seul (generique_auto.go).

import (
	"net/http"
	"strings"
)

type Intro struct {
	Debut  float64 `json:"debut"`
	Fin    float64 `json:"fin"`
	Source string  `json:"source"` // chapitre | saison | episode
}

func introDesChapitres(an *Analyse) *Intro {
	if an == nil {
		return nil
	}
	for i, c := range an.Chapitres {
		t := strings.ToLower(strings.TrimSpace(c.Titre))
		if !(strings.Contains(t, "intro") || strings.Contains(t, "opening") || strings.Contains(t, "générique de début") ||
			t == "op" || t == "générique" || t == "generique") {
			continue
		}
		fin := c.Fin
		if fin <= c.Debut && i+1 < len(an.Chapitres) {
			fin = an.Chapitres[i+1].Debut
		}
		if d := fin - c.Debut; d >= 5 && d <= 300 && c.Debut < 900 {
			return &Intro{c.Debut, fin, "chapitre"}
		}
	}
	return nil
}

func (a *App) introDe(fichier, serie int64, saison int, an *Analyse) *Intro {
	var in Intro
	// marqué pour cet épisode, puis pour la saison, puis les chapitres
	if a.db.QueryRow(`SELECT debut, fin FROM intros WHERE serie_id=? AND saison=? AND fichier_id=?`, serie, saison, fichier).
		Scan(&in.Debut, &in.Fin) == nil {
		in.Source = "episode"
		return &in
	}
	if c := introDesChapitres(an); c != nil {
		return c
	}
	if a.db.QueryRow(`SELECT debut, fin FROM intros WHERE serie_id=? AND saison=? AND fichier_id=0`, serie, saison).
		Scan(&in.Debut, &in.Fin) == nil {
		in.Source = "saison"
		return &in
	}
	return a.introAuto(fichier) // trouvé tout seul en comparant le son des épisodes (generique_auto.go)
}

// POST /api/fichiers/{id}/intro {"debut":12.5,"fin":97} : pour la saison, et pour cet épisode s'il
// avait déjà un générique de saison ailleurs. DELETE : oublie le générique de cet épisode et de la saison.
func (a *App) apiIntro(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	var serie int64
	var saison int
	if a.db.QueryRow(`SELECT IFNULL(g.serie_id,0), IFNULL(x.saison,0) FROM fichiers x JOIN groupes g ON g.cle=x.groupe WHERE x.id=?`, id).
		Scan(&serie, &saison) != nil || serie == 0 {
		erreur(w, 400, "ce n'est pas un épisode")
		return
	}
	if r.Method == http.MethodDelete {
		a.db.Exec(`DELETE FROM intros WHERE serie_id=? AND saison=? AND fichier_id IN (0, ?)`, serie, saison, id)
		repondre(w, 200, map[string]string{"message": "générique oublié"})
		return
	}
	var c struct {
		Debut float64 `json:"debut"`
		Fin   float64 `json:"fin"`
	}
	if lireCorps(r, &c) != nil || c.Debut < 0 || c.Fin-c.Debut < 3 || c.Fin-c.Debut > 600 {
		erreur(w, 400, "générique invalide (entre 3 s et 10 min)")
		return
	}
	// La saison a déjà un générique à un autre moment : celui-ci ne vaut que pour cet épisode.
	var d float64
	cible := int64(0)
	if a.db.QueryRow(`SELECT debut FROM intros WHERE serie_id=? AND saison=? AND fichier_id=0`, serie, saison).Scan(&d) == nil &&
		(d-c.Debut > 5 || c.Debut-d > 5) {
		cible = id
	}
	if _, err := a.db.Exec(`INSERT INTO intros(serie_id, saison, fichier_id, debut, fin) VALUES(?,?,?,?,?)
		ON CONFLICT(serie_id, saison, fichier_id) DO UPDATE SET debut=excluded.debut, fin=excluded.fin`,
		serie, saison, cible, c.Debut, c.Fin); err != nil {
		erreur(w, 500, err.Error())
		return
	}
	pour := "toute la saison"
	if cible != 0 {
		pour = "cet épisode"
	}
	repondre(w, 200, map[string]string{"message": "Générique enregistré pour " + pour})
}
