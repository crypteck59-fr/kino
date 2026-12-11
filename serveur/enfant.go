package main

// Profils enfants : chaque profil a un âge (0 = adulte, sinon 6, 10, 12 ou 16 ans). Un profil enfant ne voit que les films
// et séries de son âge, d'après la classification de TMDB (France d'abord, sinon États-Unis : colonne age = « FR:TP », « US:PG »…).
// Pour les plus jeunes, certains genres sont toujours cachés (la France classe « tous publics » Austin Powers ou Les Évadés).
// Les adultes peuvent forcer un titre : « cacher aux enfants » ou « montrer aux enfants » (table choix_enfants, pour tous les enfants).
// Les BD ne sont pas montrées aux enfants (elles n'ont pas d'âge).

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// Niveau : ce qu'un âge laisse voir.
type Niveau struct {
	Age        int      // 6, 10, 12, 16
	Nom        string   // pour la page des réglages
	Classes    []string // classifications permises
	Interdits  []string // genres toujours cachés
	SansClasse bool     // titres sans classification : tous (true) ou seulement Animation / Familial (false)
	Jeunesse   bool     // seulement les titres en Animation ou Familial, même classés
}

var niveaux = []Niveau{
	{Age: 6, Nom: "Jusqu'à 6 ans", Classes: []string{"FR:TP", "FR:U", "US:G", "US:TV-Y", "US:TV-Y7", "US:TV-Y7-FV", "US:TV-G"},
		Interdits: []string{"Horreur", "Thriller", "Crime", "Guerre"}, Jeunesse: true},
	{Age: 10, Nom: "Jusqu'à 10 ans", Classes: []string{"FR:TP", "FR:U", "FR:10", "US:G", "US:PG", "US:TV-Y", "US:TV-Y7", "US:TV-Y7-FV", "US:TV-G", "US:TV-PG"},
		Interdits: []string{"Horreur", "Thriller", "Crime", "Guerre"}},
	{Age: 12, Nom: "Jusqu'à 12 ans", Classes: []string{"FR:TP", "FR:U", "FR:10", "FR:12", "US:G", "US:PG", "US:PG-13", "US:TV-Y", "US:TV-Y7", "US:TV-Y7-FV", "US:TV-G", "US:TV-PG", "US:TV-14"},
		Interdits: []string{"Horreur"}},
	{Age: 16, Nom: "Jusqu'à 16 ans", Classes: []string{"FR:TP", "FR:U", "FR:10", "FR:12", "FR:16", "US:G", "US:PG", "US:PG-13", "US:R", "US:TV-Y", "US:TV-Y7", "US:TV-Y7-FV", "US:TV-G", "US:TV-PG", "US:TV-14"},
		SansClasse: true},
}

// niveauDe : le niveau d'un âge (l'ancien « profil enfant » sans âge vaut 10 ans).
func niveauDe(age int) *Niveau {
	for i := range niveaux {
		if niveaux[i].Age == age {
			return &niveaux[i]
		}
	}
	return nil
}

// condition : la règle d'un niveau en SQL, sur la table d'alias t (films f ou séries s) dont le genre est « film » ou « serie ».
func (n *Niveau) condition(t, genre string) string {
	l := make([]string, len(n.Classes))
	for i, c := range n.Classes {
		l[i] = "'" + c + "'"
	}
	age, genres := "IFNULL("+t+".age,'')", "IFNULL("+t+".genres,'')"
	jeunesse := "(" + genres + " LIKE '%Animation%' OR " + genres + " LIKE '%Familial%')"
	sansClasse := jeunesse
	if n.SansClasse {
		sansClasse = "1=1"
	}
	cond := "((" + age + " IN (" + strings.Join(l, ",") + ") OR (" + age + " = '' AND " + sansClasse + "))"
	if n.Jeunesse {
		cond += " AND " + jeunesse
	}
	for _, g := range n.Interdits {
		cond += " AND " + genres + " NOT LIKE '%" + g + "%'"
	}
	cond += ")"
	return "((" + cond + " AND NOT " + choixForce(t, genre, "'cacher'") + ") OR " + choixForce(t, genre, "'montrer','enfants'") + ")"
}

// choixForce : le titre a-t-il un de ces choix forcés (« cacher », « montrer », « enfants » = seulement pour les enfants) ?
func choixForce(t, genre, choix string) string {
	return "EXISTS (SELECT 1 FROM choix_enfants ce WHERE ce.genre='" + genre + "' AND ce.id=" + t + ".id AND ce.choix IN (" + choix + "))"
}

// ageProfil : l'âge du profil (0 = adulte), lu en base et gardé 30 s (appelé à chaque demande).
var cacheAges struct {
	sync.Mutex
	m   map[int64]int
	fin time.Time
}

func (a *App) ageProfil(profil int64) int {
	if profil <= 0 {
		return 0
	}
	cacheAges.Lock()
	defer cacheAges.Unlock()
	if cacheAges.m == nil || time.Now().After(cacheAges.fin) {
		cacheAges.m = map[int64]int{}
		cacheAges.fin = time.Now().Add(30 * time.Second)
		if rows, err := a.db.Query(`SELECT id, enfant, IFNULL(age_max,0) FROM profils`); err == nil {
			for rows.Next() {
				var id int64
				var enfant bool
				var age int
				if rows.Scan(&id, &enfant, &age) == nil {
					if age == 0 && enfant {
						age = 10
					}
					cacheAges.m[id] = age
				}
			}
			rows.Close()
		}
	}
	return cacheAges.m[profil]
}

func (a *App) estEnfant(profil int64) bool { return a.ageProfil(profil) > 0 }

// oublierEnfants : après la création ou la modification d'un profil.
func oublierEnfants() {
	cacheAges.Lock()
	cacheAges.m = nil
	cacheAges.Unlock()
}

// filtreProfil : la condition SQL à ajouter pour ce profil (t = « f » pour les films, « s » pour les séries).
// Un adulte ne voit pas les titres « seulement pour les enfants » ; sans profil (anciens appels), tout est visible.
func (a *App) filtreProfil(profil int64, t string) string {
	if profil <= 0 {
		return "1=1"
	}
	genre := "film"
	if t == "s" {
		genre = "serie"
	}
	n := niveauDe(a.ageProfil(profil))
	if n == nil {
		return "NOT " + choixForce(t, genre, "'enfants'")
	}
	return n.condition(t, genre)
}

// visiblePour : ce film / cette série (table « films » ou « series ») peut-il être ouvert par ce profil ?
func (a *App) visiblePour(profil int64, table string, id int64) bool {
	if profil <= 0 {
		return true
	}
	t := "f"
	if table == "series" {
		t = "s"
	}
	var n int
	a.db.QueryRow(`SELECT COUNT(*) FROM `+table+` `+t+` WHERE `+t+`.id = ? AND `+a.filtreProfil(profil, t), id).Scan(&n)
	return n > 0
}

// garderPourEnfant : dans un univers, ne garde que les titres que ce profil peut voir.
func (a *App) garderPourEnfant(profil int64, films, series map[int64]int64) {
	if profil <= 0 {
		return
	}
	for tmdb, id := range films {
		if !a.visiblePour(profil, "films", id) {
			delete(films, tmdb)
		}
	}
	for tmdb, id := range series {
		if !a.visiblePour(profil, "series", id) {
			delete(series, tmdb)
		}
	}
}

// pourEnfants : ce qu'on dit d'un titre sur sa fiche (profils adultes) : le choix forcé, et ce que voit chaque âge.
func (a *App) pourEnfants(genre string, id int64) map[string]any {
	table, t := "films", "f"
	if genre == "serie" {
		table, t = "series", "s"
	}
	var choix string
	a.db.QueryRow(`SELECT choix FROM choix_enfants WHERE genre=? AND id=?`, genre, id).Scan(&choix)
	ages := []int{}
	for i := range niveaux {
		var n int
		a.db.QueryRow(`SELECT COUNT(*) FROM `+table+` `+t+` WHERE `+t+`.id = ? AND `+niveaux[i].condition(t, genre), id).Scan(&n)
		if n > 0 {
			ages = append(ages, niveaux[i].Age)
		}
	}
	return map[string]any{"choix": choix, "ages": ages}
}

// apiChoixEnfants : depuis la fiche d'un film ou d'une série, un adulte force le titre pour tous les enfants.
// Corps : {"choix": "cacher" | "montrer" | "enfants" | ""} (« enfants » = montré aux enfants et caché aux adultes) ("" = revenir à la règle de l'âge).
func (a *App) apiChoixEnfants(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDe(r, "id")
		var c struct {
			Choix string `json:"choix"`
		}
		if !ok || lireCorps(r, &c) != nil || (c.Choix != "" && c.Choix != "cacher" && c.Choix != "montrer" && c.Choix != "enfants") {
			erreur(w, 400, "requête invalide")
			return
		}
		if a.estEnfant(profilDe(r)) {
			erreur(w, 403, "réservé aux adultes")
			return
		}
		if c.Choix == "" {
			a.db.Exec(`DELETE FROM choix_enfants WHERE genre=? AND id=?`, genre, id)
		} else {
			a.db.Exec(`INSERT INTO choix_enfants(genre, id, choix) VALUES(?,?,?) ON CONFLICT(genre, id) DO UPDATE SET choix=excluded.choix`, genre, id, c.Choix)
		}
		repondre(w, 200, a.pourEnfants(genre, id))
	}
}

// ---------- Page des réglages : l'âge de chaque profil et les titres forcés (protégés par le mot de passe des réglages) ----------

func (a *App) apiReglagesEnfants(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	type profilVu struct {
		ID     int64  `json:"id"`
		Nom    string `json:"nom"`
		Age    int    `json:"age_max"`
		Avatar string `json:"avatar"`
	}
	profils := []profilVu{}
	if rows, err := a.db.Query(`SELECT id, nom, enfant, IFNULL(age_max,0), IFNULL(avatar,'') FROM profils ORDER BY id`); err == nil {
		for rows.Next() {
			var p profilVu
			var enfant bool
			rows.Scan(&p.ID, &p.Nom, &enfant, &p.Age, &p.Avatar)
			if enfant && p.Age == 0 {
				p.Age = 10
			}
			profils = append(profils, p)
		}
		rows.Close()
	}
	type titreVu struct {
		Genre string `json:"genre"`
		ID    int64  `json:"id"`
		Titre string `json:"titre"`
		Annee int    `json:"annee,omitempty"`
		Choix string `json:"choix"`
	}
	titres := []titreVu{}
	if rows, err := a.db.Query(`SELECT c.genre, c.id, c.choix, COALESCE(f.titre, s.titre, '?'), COALESCE(f.annee, s.annee, 0)
		FROM choix_enfants c LEFT JOIN films f ON c.genre='film' AND f.id=c.id LEFT JOIN series s ON c.genre='serie' AND s.id=c.id
		ORDER BY c.choix, 4`); err == nil {
		for rows.Next() {
			var t titreVu
			rows.Scan(&t.Genre, &t.ID, &t.Choix, &t.Titre, &t.Annee)
			titres = append(titres, t)
		}
		rows.Close()
	}
	ages := []map[string]any{{"age": 0, "nom": "Adulte (tout)"}}
	for _, n := range niveaux {
		ages = append(ages, map[string]any{"age": n.Age, "nom": n.Nom})
	}
	repondre(w, 200, map[string]any{"profils": profils, "titres": titres, "ages": ages})
}

// PUT {"profil": id, "age_max": 0|6|10|12|16} ou {"genre": "film", "id": 12, "choix": ""} (retirer un titre forcé)
func (a *App) apiReglagesEnfantsChanger(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	var c struct {
		Profil *int64  `json:"profil"`
		Age    *int    `json:"age_max"`
		Genre  string  `json:"genre"`
		ID     int64   `json:"id"`
		Choix  *string `json:"choix"`
	}
	if lireCorps(r, &c) != nil {
		erreur(w, 400, "requête invalide")
		return
	}
	switch {
	case c.Profil != nil && c.Age != nil:
		if *c.Age != 0 && niveauDe(*c.Age) == nil {
			erreur(w, 400, "âge inconnu")
			return
		}
		a.db.Exec(`UPDATE profils SET age_max=?, enfant=? WHERE id=?`, *c.Age, *c.Age > 0, *c.Profil)
		oublierEnfants()
	case c.Choix != nil && (c.Genre == "film" || c.Genre == "serie"):
		if *c.Choix == "" {
			a.db.Exec(`DELETE FROM choix_enfants WHERE genre=? AND id=?`, c.Genre, c.ID)
		} else if *c.Choix == "cacher" || *c.Choix == "montrer" || *c.Choix == "enfants" {
			a.db.Exec(`INSERT INTO choix_enfants(genre, id, choix) VALUES(?,?,?) ON CONFLICT(genre, id) DO UPDATE SET choix=excluded.choix`, c.Genre, c.ID, *c.Choix)
		}
	default:
		erreur(w, 400, "requête invalide")
		return
	}
	a.apiReglagesEnfants(w, r)
}
