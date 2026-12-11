package main

// Films et séries rattachés à la main à une saga ou un univers, quand TMDB ne le fait pas
// (cle « saga:10 » ou « univers:mcu », genre « film » / « serie », id = fiche Kino).

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// condition SQL : le film f fait partie de la saga s (par TMDB ou ajouté à la main).
const filmDansSaga = `(f.saga_id = s.id OR f.id IN (SELECT g.id FROM ajouts_groupes g WHERE g.genre='film' AND g.cle='saga:'||s.id))`

// saga affichée pour un film : celle choisie à la main d'abord.
const sagaDuFilm = `IFNULL((SELECT CAST(substr(g.cle,6) AS INTEGER) FROM ajouts_groupes g
	WHERE g.genre='film' AND g.id=f.id AND g.cle LIKE 'saga:%' LIMIT 1), IFNULL(f.saga_id,0))`

// ajoutsUnivers : la partie « Ajoutés à la main » de chaque univers.
func (a *App) ajoutsUnivers() map[string][]ElementUnivers {
	m := map[string][]ElementUnivers{}
	rows, err := a.db.Query(`
		SELECT substr(g.cle,9), 'film', f.tmdb_id, f.titre, IFNULL(f.sortie,''), IFNULL(f.affiche,'')
			FROM ajouts_groupes g JOIN films f ON f.id=g.id WHERE g.genre='film' AND g.cle LIKE 'univers:%' AND f.tmdb_id > 0
		UNION ALL
		SELECT substr(g.cle,9), 'serie', s.tmdb_id, s.titre, IFNULL(s.annee,'') || '', IFNULL(s.affiche,'')
			FROM ajouts_groupes g JOIN series s ON s.id=g.id WHERE g.genre='serie' AND g.cle LIKE 'univers:%' AND s.tmdb_id > 0`)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		var e ElementUnivers
		if rows.Scan(&u, &e.Type, &e.TMDB, &e.Titre, &e.Sortie, &e.Affiche) == nil {
			if len(e.Sortie) == 4 { // série : année seule
				e.Sortie += "-01-01"
			}
			m[u] = append(m[u], e)
		}
	}
	for _, l := range m {
		sort.Slice(l, func(i, j int) bool { return l[i].Sortie < l[j].Sortie })
	}
	return m
}

// GET /api/films/{id}/groupes : les sagas et univers, et ceux dont ce titre fait partie.
func (a *App) apiGroupesDe(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		if !ok {
			erreur(w, 400, "identifiant invalide")
			return
		}
		ajoutes := map[string]bool{}
		if rows, err := a.db.Query(`SELECT cle FROM ajouts_groupes WHERE genre=? AND id=?`, genre, id); err == nil {
			for rows.Next() {
				var c string
				rows.Scan(&c)
				ajoutes[c] = true
			}
			rows.Close()
		}
		type groupe struct {
			Cle    string `json:"cle"`
			Nom    string `json:"nom"`
			Type   string `json:"type"`   // saga | univers
			Auto   bool   `json:"auto"`   // rattaché par TMDB / la liste de Kino
			Ajoute bool   `json:"ajoute"` // rattaché à la main
		}
		l := []groupe{}
		if genre == "film" {
			var sagaAuto int64
			a.db.QueryRow(`SELECT IFNULL(saga_id,0) FROM films WHERE id=?`, id).Scan(&sagaAuto)
			if rows, err := a.db.Query(`SELECT id, nom FROM sagas ORDER BY nom`); err == nil {
				for rows.Next() {
					var sid int64
					var nom string
					rows.Scan(&sid, &nom)
					c := "saga:" + strconv.FormatInt(sid, 10)
					l = append(l, groupe{c, nom, "saga", sid == sagaAuto, ajoutes[c]})
				}
				rows.Close()
			}
		}
		var tmdb int64
		a.db.QueryRow(`SELECT IFNULL(tmdb_id,0) FROM `+tablePour(genre)+` WHERE id=?`, id).Scan(&tmdb)
		typ := genre
		for _, u := range a.chargerUniversListe() {
			auto := false
			for _, p := range u.Parties {
				for _, e := range p.Elements {
					if e.TMDB == tmdb && tmdb > 0 && (e.Type == "film") == (typ == "film") {
						auto = true
					}
				}
			}
			c := "univers:" + u.ID
			l = append(l, groupe{c, u.Nom, "univers", auto, ajoutes[c]})
		}
		repondre(w, 200, l)
	}
}

// POST /api/films/{id}/groupes {"cle":"saga:10","ajouter":true}
func (a *App) apiChangerGroupe(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		var corps struct {
			Cle     string `json:"cle"`
			Ajouter bool   `json:"ajouter"`
		}
		if !ok || lireCorps(r, &corps) != nil {
			erreur(w, 400, `il faut {"cle":…,"ajouter":true|false}`)
			return
		}
		valide := false
		if s, ok := strings.CutPrefix(corps.Cle, "saga:"); ok && genre == "film" {
			n, _ := strconv.ParseInt(s, 10, 64)
			valide = a.compter(`SELECT COUNT(*) FROM sagas WHERE id=?`, n) > 0
		} else if u, ok := strings.CutPrefix(corps.Cle, "univers:"); ok {
			for _, x := range a.chargerUniversListe() {
				valide = valide || x.ID == u
			}
		}
		if !valide {
			erreur(w, 400, "saga ou univers inconnu")
			return
		}
		var err error
		if corps.Ajouter {
			_, err = a.db.Exec(`INSERT OR IGNORE INTO ajouts_groupes(cle, genre, id) VALUES(?,?,?)`, corps.Cle, genre, id)
		} else {
			_, err = a.db.Exec(`DELETE FROM ajouts_groupes WHERE cle=? AND genre=? AND id=?`, corps.Cle, genre, id)
		}
		if err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, map[string]string{"message": "enregistré"})
	}
}
