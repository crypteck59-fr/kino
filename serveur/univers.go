package main

// Univers : des groupes faits à la main qui réunissent films ET séries dans un ordre voulu
// (ex. l'Univers Marvel : Saga de l'Infini puis Saga du Multivers), là où les « sagas » de TMDB
// ne connaissent qu'une franchise à la fois (Iron Man, Thor…).
// Les univers livrés avec Kino sont dans univers/*.json ; un fichier du même nom dans
// DATA_DIR/univers/ les remplace (ou en ajoute d'autres), sans recompiler.

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

//go:embed univers/*.json
var universLivres embed.FS

type ElementUnivers struct {
	Type    string `json:"type"` // « film » ou « serie »
	TMDB    int64  `json:"tmdb"`
	Titre   string `json:"titre"`
	Sortie  string `json:"sortie"` // AAAA-MM-JJ
	Affiche string `json:"affiche"`
}

type PartieUnivers struct {
	Nom       string           `json:"nom"`
	SousTitre string           `json:"sous_titre"`
	Elements  []ElementUnivers `json:"elements"` // ordre de sortie
	Chrono    []int64          `json:"chrono"`   // ordre de l'histoire (identifiants TMDB), facultatif
}

type Univers struct {
	ID          string          `json:"id"`
	Nom         string          `json:"nom"`
	Description string          `json:"description"`
	Parties     []PartieUnivers `json:"parties"`
}

// chargerUnivers : ceux livrés avec Kino, remplacés ou complétés par ceux de DATA_DIR/univers/.
func (a *App) chargerUnivers() []Univers {
	l := a.chargerUniversListe()
	ajouts := a.ajoutsUnivers()
	for i := range l {
		if e := ajouts[l[i].ID]; len(e) > 0 {
			l[i].Parties = append(l[i].Parties, PartieUnivers{Nom: "Ajoutés à la main", Elements: e})
		}
	}
	return l
}

// chargerUniversListe : les univers tels qu'écrits (sans les ajouts à la main).
func (a *App) chargerUniversListe() []Univers {
	parID := map[string]Univers{}
	lire := func(nom string, data []byte) {
		var u Univers
		if err := json.Unmarshal(data, &u); err != nil || u.ID == "" {
			log.Printf("univers %s illisible : %v", nom, err)
			return
		}
		parID[u.ID] = u
	}
	if l, err := universLivres.ReadDir("univers"); err == nil {
		for _, e := range l {
			if data, err := universLivres.ReadFile("univers/" + e.Name()); err == nil {
				lire(e.Name(), data)
			}
		}
	}
	dossier := filepath.Join(a.cfg.dossierDonnees, "univers")
	if l, err := os.ReadDir(dossier); err == nil {
		for _, e := range l {
			if strings.HasSuffix(e.Name(), ".json") {
				if data, err := os.ReadFile(filepath.Join(dossier, e.Name())); err == nil {
					lire(e.Name(), data)
				}
			}
		}
	}
	var l []Univers
	for _, u := range parID {
		l = append(l, u)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Nom < l[j].Nom })
	return l
}

// presents : identifiants Kino des films et séries de l'univers présents sur le NAS, par identifiant TMDB.
func (a *App) presents(u Univers) (films, series map[int64]int64) {
	films, series = map[int64]int64{}, map[int64]int64{}
	for _, table := range []struct {
		nom string
		m   map[int64]int64
		typ string
	}{{"films", films, "film"}, {"series", series, "serie"}} {
		var ids []any
		for _, p := range u.Parties {
			for _, e := range p.Elements {
				if e.Type == table.typ {
					ids = append(ids, e.TMDB)
				}
			}
		}
		if len(ids) == 0 {
			continue
		}
		rows, err := a.db.Query(`SELECT tmdb_id, id FROM `+table.nom+` WHERE tmdb_id IN (`+marques(len(ids))+`)`, ids...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var t, id int64
			if rows.Scan(&t, &id) == nil {
				table.m[t] = id
			}
		}
		rows.Close()
	}
	return
}

func marques(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (u Univers) total() int {
	n := 0
	for _, p := range u.Parties {
		n += len(p.Elements)
	}
	return n
}

// apiUniversListe : les univers dont au moins un titre est sur le NAS, avec les films qu'ils regroupent
// (l'appli s'en sert pour réunir ces films dans une seule carte, comme une saga).
func (a *App) apiUniversListe(w http.ResponseWriter, r *http.Request) {
	l := []map[string]any{}
	choix := a.imagesChoisies()
	profil := profilDe(r)
	for _, u := range a.chargerUnivers() {
		films, series := a.presents(u)
		a.garderPourEnfant(profil, films, series)
		if len(films)+len(series) == 0 {
			continue
		}
		ids := []int64{}
		for _, id := range films {
			ids = append(ids, id)
		}
		// Image : la grande image du premier film présent, dans l'ordre de sortie.
		var affiche, fond string
		for _, p := range u.Parties {
			for _, e := range p.Elements {
				if id, ok := films[e.TMDB]; ok && e.Type == "film" && fond == "" {
					a.db.QueryRow(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM films WHERE id=?`, id).Scan(&affiche, &fond)
				}
			}
		}
		appliquerChoix(choix, "univers:"+u.ID, &affiche, &fond)
		l = append(l, map[string]any{"id": u.ID, "nom": u.Nom, "description": u.Description,
			"affiche": urlImage("w342", affiche), "fond": urlImage("original", fond),
			"presents": len(films) + len(series), "total": u.total(), "films": ids})
	}
	repondre(w, 200, l)
}

// apiUnivers : le détail, partie par partie, en ordre de sortie ou (?ordre=chrono) de l'histoire.
func (a *App) apiUnivers(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var u *Univers
	for _, x := range a.chargerUnivers() {
		if x.ID == id {
			u = &x
			break
		}
	}
	if u == nil {
		erreur(w, 404, "univers inconnu")
		return
	}
	profil := profilDe(r)
	films, series := a.presents(*u)
	a.garderPourEnfant(profil, films, series)
	if len(films)+len(series) == 0 {
		erreur(w, 404, "univers inconnu")
		return
	}
	// Fiches courtes (affiche, vu, avancement) des titres présents.
	ficheFilm := map[int64]FilmCourt{}
	if len(films) > 0 {
		var ids []any
		for _, id := range films {
			ids = append(ids, id)
		}
		if l, err := a.listeFilms(profil, "f.id IN ("+marques(len(ids))+")", ids...); err == nil {
			for _, f := range l {
				ficheFilm[f.ID] = f
			}
		}
	}
	ficheSerie := map[int64]SerieCourte{}
	if len(series) > 0 {
		var ids []any
		for _, id := range series {
			ids = append(ids, id)
		}
		if l, err := a.listeSeries(profil, "s.id IN ("+marques(len(ids))+")", ids...); err == nil {
			for _, s := range l {
				ficheSerie[s.ID] = s
			}
		}
	}
	chrono := r.URL.Query().Get("ordre") == "chrono"
	aujourdhui := time.Now().Format("2006-01-02")
	var parties []map[string]any
	var fond string
	for _, p := range u.Parties {
		elements := p.Elements
		if chrono && len(p.Chrono) > 0 {
			rang := map[int64]int{}
			for i, t := range p.Chrono {
				rang[t] = i
			}
			elements = append([]ElementUnivers(nil), p.Elements...)
			sort.SliceStable(elements, func(i, j int) bool {
				ri, oki := rang[elements[i].TMDB]
				rj, okj := rang[elements[j].TMDB]
				if !oki {
					ri = len(rang) + i
				}
				if !okj {
					rj = len(rang) + j
				}
				return ri < rj
			})
		}
		l := []map[string]any{}
		nb := 0
		for _, e := range elements {
			annee := 0
			if len(e.Sortie) >= 4 {
				annee = anneeDe(e.Sortie)
			}
			x := map[string]any{"type": e.Type, "tmdb": e.TMDB, "titre": e.Titre, "annee": annee,
				"affiche": urlImage("w342", e.Affiche), "a_venir": e.Sortie == "" || e.Sortie > aujourdhui}
			if e.Type == "film" {
				if id, ok := films[e.TMDB]; ok {
					f := ficheFilm[id]
					x["id"], x["present"], x["vu"], x["avance"], x["badges"] = id, true, f.Vu, f.Avance, f.Badges
					if f.Titre != "" {
						x["titre"] = f.Titre
					}
					if f.Affiche != "" {
						x["affiche"] = f.Affiche
					}
					x["fond"] = f.Fond
					if fond == "" {
						fond = f.Fond
					}
					nb++
				}
			} else if id, ok := series[e.TMDB]; ok {
				s := ficheSerie[id]
				x["id"], x["present"], x["vu"], x["a_voir"], x["episodes"] = id, true, s.Episodes > 0 && s.AVoir == 0, s.AVoir, s.Episodes
				if s.Affiche != "" {
					x["affiche"] = s.Affiche
				}
				x["fond"] = s.Fond
				nb++
			}
			l = append(l, x)
		}
		parties = append(parties, map[string]any{"nom": p.Nom, "sous_titre": p.SousTitre, "elements": l,
			"presents": nb, "total": len(elements), "chrono_possible": len(p.Chrono) > 0})
	}
	if c, ok := a.imagesChoisies()["univers:"+u.ID]; ok && c[1] != "" {
		fond = urlImage("original", c[1])
	}
	repondre(w, 200, map[string]any{"id": u.ID, "nom": u.Nom, "description": u.Description, "fond": fond, "parties": parties})
}
