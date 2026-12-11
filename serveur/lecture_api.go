package main

// API de la lecture (BD, mangas, comics) : bibliothèque, séries, tomes, pages et progression par profil.

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const schemaLecture = `
-- page où chaque profil en est dans chaque livre (livre = identifiant uuid de Calibre)
CREATE TABLE IF NOT EXISTS lecture(
	profil_id INTEGER NOT NULL, livre TEXT NOT NULL,
	page INTEGER NOT NULL DEFAULT 0, pages INTEGER NOT NULL DEFAULT 0,
	fini INTEGER NOT NULL DEFAULT 0, maj_le INTEGER NOT NULL,
	PRIMARY KEY(profil_id, livre)
);`

func (a *App) routesLecture(m *http.ServeMux) {
	m.HandleFunc("GET /api/lecture", a.apiLecture)
	m.HandleFunc("GET /api/lecture/series/{cle}", a.apiLectureSerie)
	m.HandleFunc("GET /api/lecture/livres/{id}", a.apiLectureLivre)
	m.HandleFunc("GET /api/lecture/livres/{id}/page/{n}", a.apiLecturePage)
	m.HandleFunc("GET /api/lecture/livres/{id}/miniature/{n}", a.apiLectureMiniature)
	m.HandleFunc("GET /api/lecture/livres/{id}/couverture", a.apiLectureCouverture)
	m.HandleFunc("POST /api/lecture/progression", a.apiLectureProgression)
	m.HandleFunc("POST /api/lecture/lu", a.apiLectureLu)
}

// Avancée d'un profil dans un livre.
type avancee struct {
	Page  int   `json:"page"`
	Pages int   `json:"pages"`
	Fini  bool  `json:"fini"`
	Maj   int64 `json:"maj"`
}

func (a *App) avancees(profil int64) map[string]avancee {
	m := map[string]avancee{}
	rows, err := a.db.Query(`SELECT livre, page, pages, fini, maj_le FROM lecture WHERE profil_id = ?`, profil)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var livre string
		var v avancee
		if rows.Scan(&livre, &v.Page, &v.Pages, &v.Fini, &v.Maj) == nil {
			m[livre] = v
		}
	}
	return m
}

// jsonLivre : un tome tel que l'appli l'affiche (avec l'avancée du profil).
func jsonLivre(l *Livre, av map[string]avancee) map[string]any {
	v := av[l.uuid]
	return map[string]any{
		"id": l.ID, "titre": l.Titre, "serie": l.Serie, "cle_serie": l.CleSerie, "tome": l.Tome,
		"auteurs": l.Auteurs, "annee": l.Annee, "genre": l.Genre, "format": l.Format,
		"couverture": fmt.Sprintf("/api/lecture/livres/%d/couverture?v=%d", l.ID, l.modifie),
		"page":       v.Page, "pages": v.Pages, "fini": v.Fini, "commence": v.Page > 0 || v.Fini, "maj": v.Maj,
	}
}

type serieLecture struct {
	cle    string
	livres []*Livre
}

func grouperSeries(livres []*Livre) []*serieLecture {
	par := map[string]*serieLecture{}
	var l []*serieLecture
	for _, x := range livres {
		s := par[x.CleSerie]
		if s == nil {
			s = &serieLecture{cle: x.CleSerie}
			par[x.CleSerie] = s
			l = append(l, s)
		}
		s.livres = append(s.livres, x)
	}
	return l
}

// genreSerie : le genre le plus présent dans la série.
func genreSerie(s *serieLecture) string {
	n := map[string]int{}
	meilleur := ""
	for _, x := range s.livres {
		n[x.Genre]++
		if n[x.Genre] > n[meilleur] {
			meilleur = x.Genre
		}
	}
	return meilleur
}

// suivantALire : le tome en cours le plus récent, sinon le premier pas fini, sinon le premier.
func suivantALire(s *serieLecture, av map[string]avancee) *Livre {
	var enCours *Livre
	for _, x := range s.livres {
		v := av[x.uuid]
		if !v.Fini && v.Page > 0 && (enCours == nil || v.Maj > av[enCours.uuid].Maj) {
			enCours = x
		}
	}
	if enCours != nil {
		return enCours
	}
	for _, x := range s.livres {
		if !av[x.uuid].Fini {
			return x
		}
	}
	return s.livres[0]
}

func jsonSerie(s *serieLecture, av map[string]avancee) map[string]any {
	premier := s.livres[0]
	lus, ajoute := 0, int64(0)
	enCours := false
	for _, x := range s.livres {
		v := av[x.uuid]
		if v.Fini {
			lus++
		} else if v.Page > 0 {
			enCours = true
		}
		ajoute = max(ajoute, x.Ajoute)
	}
	return map[string]any{
		"cle": s.cle, "titre": premier.Serie, "genre": genreSerie(s), "auteurs": premier.Auteurs,
		"couverture": jsonLivre(premier, av)["couverture"], "tomes": len(s.livres), "lus": lus,
		"en_cours": enCours, "ajoute": ajoute,
	}
}

func (a *App) apiLecture(w http.ResponseWriter, r *http.Request) {
	livres := a.biblio.tous()
	av := a.avancees(profilDe(r))
	series := grouperSeries(livres)
	sort.SliceStable(series, func(i, j int) bool {
		return strings.ToLower(sansAccents(series[i].livres[0].Serie)) < strings.ToLower(sansAccents(series[j].livres[0].Serie))
	})
	genres := map[string]bool{}
	ls := []map[string]any{}
	for _, s := range series {
		ls = append(ls, jsonSerie(s, av))
		genres[genreSerie(s)] = true
	}
	// « Reprendre la lecture » : un tome par série, le dernier ouvert d'abord.
	type enCours struct {
		l   *Livre
		maj int64
	}
	var ec []enCours
	for _, s := range series {
		x := suivantALire(s, av)
		v := av[x.uuid]
		if v.Page > 0 && !v.Fini {
			ec = append(ec, enCours{x, v.Maj})
		}
	}
	sort.Slice(ec, func(i, j int) bool { return ec[i].maj > ec[j].maj })
	reprendre := []map[string]any{}
	for i, e := range ec {
		if i == 12 {
			break
		}
		reprendre = append(reprendre, jsonLivre(e.l, av))
	}
	ordre := []string{}
	for _, g := range []string{"manga", "bd", "comics", "webtoon", "livre"} {
		if genres[g] {
			ordre = append(ordre, g)
		}
	}
	repondre(w, 200, map[string]any{"series": ls, "reprendre": reprendre, "genres": ordre})
}

func (a *App) apiLectureSerie(w http.ResponseWriter, r *http.Request) {
	cle := r.PathValue("cle")
	var s *serieLecture
	for _, x := range grouperSeries(a.biblio.tous()) {
		if x.cle == cle {
			s = x
		}
	}
	if s == nil {
		erreur(w, 404, "série introuvable")
		return
	}
	av := a.avancees(profilDe(r))
	j := jsonSerie(s, av)
	tomes := []map[string]any{}
	resume, editeur, annee := "", "", 0
	for _, x := range s.livres {
		tomes = append(tomes, jsonLivre(x, av))
		if resume == "" {
			resume = x.Resume
		}
		if editeur == "" {
			editeur = x.Editeur
		}
		if annee == 0 || (x.Annee > 0 && x.Annee < annee) {
			annee = x.Annee
		}
	}
	j["livres"] = tomes
	j["resume"], j["editeur"], j["annee"] = resume, editeur, annee
	j["suivant"] = jsonLivre(suivantALire(s, av), av)
	repondre(w, 200, j)
}

func (a *App) livreDe(w http.ResponseWriter, r *http.Request) *Livre {
	id, ok := idDe(r, "id")
	var l *Livre
	if ok {
		l = a.biblio.livre(id)
	}
	if l == nil {
		erreur(w, 404, "livre introuvable")
	}
	return l
}

// apiLectureLivre : ce qu'il faut à la liseuse (nombre et forme des pages, sens, tomes voisins).
func (a *App) apiLectureLivre(w http.ResponseWriter, r *http.Request) {
	l := a.livreDe(w, r)
	if l == nil {
		return
	}
	p, err := a.biblio.pages(l)
	if err != nil {
		erreur(w, 500, "ouverture impossible : "+err.Error())
		return
	}
	av := a.avancees(profilDe(r))
	j := jsonLivre(l, av)
	j["nb_pages"], j["formes"] = len(p.noms), p.formes
	j["sens"] = "ltr"
	if l.Genre == "manga" {
		j["sens"] = "rtl"
	}
	j["mode"] = "pages"
	if l.Genre == "webtoon" || formeMediane(p.formes) > 0 && formeMediane(p.formes) < 0.45 {
		j["mode"] = "defilement" // pages très hautes : un webtoon
	}
	// Tomes voisins de la série (pour « tome suivant »).
	for _, s := range grouperSeries(a.biblio.tous()) {
		if s.cle != l.CleSerie {
			continue
		}
		for i, x := range s.livres {
			if x.ID == l.ID {
				if i > 0 {
					j["precedent"] = jsonLivre(s.livres[i-1], av)
				}
				if i+1 < len(s.livres) {
					j["suivant"] = jsonLivre(s.livres[i+1], av)
				}
			}
		}
	}
	repondre(w, 200, j)
}

func formeMediane(f []float64) float64 {
	var l []float64
	for _, x := range f {
		if x > 0 {
			l = append(l, x)
		}
	}
	if len(l) == 0 {
		return 0
	}
	sort.Float64s(l)
	return l[len(l)/2]
}

func (a *App) apiLecturePage(w http.ResponseWriter, r *http.Request) {
	l := a.livreDe(w, r)
	if l == nil {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	p, err2 := a.biblio.pages(l)
	if err != nil || err2 != nil {
		erreur(w, 404, "page introuvable")
		return
	}
	// ?l=1200 : page réduite (téléphone, petite télé) ; sinon l'image telle quelle.
	if lg, _ := strconv.Atoi(r.URL.Query().Get("l")); lg > 0 {
		lg = largeurPermise(lg)
		chemin, err := a.biblio.reduite(fmt.Sprint("page|", l.fichier, "|", l.modifie, "|", n), lg, func() (io.ReadCloser, error) {
			rc, _, _, err := a.biblio.ouvrirPage(l, p, n)
			return rc, err
		})
		if err != nil {
			erreur(w, 404, err.Error())
			return
		}
		servirImage(w, r, chemin)
		return
	}
	rc, typ, taille, err := a.biblio.ouvrirPage(l, p, n)
	if err != nil {
		erreur(w, 404, err.Error())
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	if taille >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(taille, 10))
	}
	io.Copy(w, rc)
}

func largeurPermise(l int) int {
	for _, p := range []int{160, 240, 400, 800, 1200, 1600} {
		if l <= p {
			return p
		}
	}
	return 2000
}

func servirImage(w http.ResponseWriter, r *http.Request, chemin string) {
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, chemin)
}

func (a *App) apiLectureMiniature(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	q.Set("l", "240")
	r.URL.RawQuery = q.Encode()
	a.apiLecturePage(w, r)
}

// apiLectureCouverture : cover.jpg de Calibre, sinon la première page ; réduite (?l=, 400 par défaut).
func (a *App) apiLectureCouverture(w http.ResponseWriter, r *http.Request) {
	l := a.livreDe(w, r)
	if l == nil {
		return
	}
	lg, _ := strconv.Atoi(r.URL.Query().Get("l"))
	if lg <= 0 {
		lg = 400
	}
	lg = largeurPermise(lg)
	ouvrir := func() (io.ReadCloser, error) {
		if l.couverture != "" {
			if rc, _, _, err := ouvrirFichierLocal(l.couverture, ""); err == nil {
				return rc, nil
			}
		}
		p, err := a.biblio.pages(l)
		if err != nil {
			return nil, err
		}
		rc, _, _, err := a.biblio.ouvrirPage(l, p, 0)
		return rc, err
	}
	chemin, err := a.biblio.reduite(fmt.Sprint("couverture|", l.couverture, "|", l.fichier, "|", l.modifie), lg, ouvrir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	servirImage(w, r, chemin)
}

func (a *App) apiLectureProgression(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Profil int64 `json:"profil_id"`
		Livre  int64 `json:"livre_id"`
		Page   int   `json:"page"`
		Pages  int   `json:"pages"`
		Fini   bool  `json:"fini"`
	}
	if err := lireCorps(r, &c); err != nil || c.Profil <= 0 {
		erreur(w, 400, "demande invalide")
		return
	}
	l := a.biblio.livre(c.Livre)
	if l == nil {
		erreur(w, 404, "livre introuvable")
		return
	}
	fini := c.Fini || (c.Pages > 0 && c.Page >= c.Pages-1)
	_, err := a.db.Exec(`INSERT INTO lecture(profil_id, livre, page, pages, fini, maj_le) VALUES(?,?,?,?,?,?)
		ON CONFLICT(profil_id, livre) DO UPDATE SET page = excluded.page, pages = excluded.pages,
		fini = MAX(fini, excluded.fini), maj_le = excluded.maj_le`,
		c.Profil, l.uuid, max(0, c.Page), c.Pages, fini, time.Now().Unix())
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	repondre(w, 200, map[string]any{"fini": fini})
}

// apiLectureLu : « Marquer comme lu » (lu = true) ou « Recommencer » (lu = false : retour à la première page).
func (a *App) apiLectureLu(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Profil int64   `json:"profil_id"`
		Livres []int64 `json:"livres"`
		Lu     bool    `json:"lu"`
	}
	if err := lireCorps(r, &c); err != nil || c.Profil <= 0 {
		erreur(w, 400, "demande invalide")
		return
	}
	for _, id := range c.Livres {
		l := a.biblio.livre(id)
		if l == nil {
			continue
		}
		if c.Lu {
			a.db.Exec(`INSERT INTO lecture(profil_id, livre, page, pages, fini, maj_le) VALUES(?,?,0,0,1,?)
				ON CONFLICT(profil_id, livre) DO UPDATE SET fini = 1, maj_le = excluded.maj_le`, c.Profil, l.uuid, time.Now().Unix())
		} else {
			a.db.Exec(`DELETE FROM lecture WHERE profil_id = ? AND livre = ?`, c.Profil, l.uuid)
		}
	}
	repondre(w, 200, map[string]bool{"ok": true})
}
