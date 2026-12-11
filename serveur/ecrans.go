package main

// « Lancer sur la télé » (0.11.0) : depuis Kino sur l'ordinateur, on choisit un film et c'est Kino Player sur la télé qui le lit.
//   - Chaque télé où Kino est ouvert attend les ordres : GET /api/ecrans/attendre?id=…&nom=…&lit=… (réponse au bout de 25 s au plus).
//     Une télé qui n'a pas demandé depuis 40 s n'est plus proposée.
//   - Les autres applis : GET /api/ecrans (la liste), POST /api/ecrans/{id}/lancer {fichier, profil, depuis_debut, de}.
//   - Tout reste en mémoire ; seulement à la maison (fermé par la porte internet).

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type ordreEcran struct {
	Action      string `json:"action"` // « lancer »
	Fichier     int64  `json:"fichier"`
	Profil      int64  `json:"profil"`
	DepuisDebut bool   `json:"depuis_debut"`
	De          string `json:"de"` // qui l'a envoyé (« PC du salon »)
}

type ecran struct {
	ID     string    `json:"id"`
	Nom    string    `json:"nom"`
	Lit    string    `json:"lit,omitempty"` // titre en cours, vide = libre
	vu     time.Time // dernière demande
	ordres chan ordreEcran
}

type ecrans struct {
	sync.Mutex
	l map[string]*ecran
}

const (
	attenteEcran = 25 * time.Second
	oubliEcran   = 40 * time.Second
)

func (e *ecrans) prendre(id string) *ecran {
	e.Lock()
	defer e.Unlock()
	if e.l == nil {
		e.l = map[string]*ecran{}
	}
	c := e.l[id]
	if c == nil {
		c = &ecran{ID: id, ordres: make(chan ordreEcran, 4)}
		e.l[id] = c
	}
	return c
}

func propre(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

// GET /api/ecrans/attendre (la télé)
func (a *App) apiEcranAttendre(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := propre(q.Get("id"), 64)
	if len(id) < 8 {
		erreur(w, 400, "identifiant de l'écran manquant")
		return
	}
	c := a.ecrans.prendre(id)
	a.ecrans.Lock()
	c.Nom, c.Lit, c.vu = propre(q.Get("nom"), 40), propre(q.Get("lit"), 120), time.Now()
	if c.Nom == "" {
		c.Nom = "Télé"
	}
	a.ecrans.Unlock()
	if q.Get("etat") == "1" { // juste dire ce qui passe (un film commence ou s'arrête) : les ordres restent pour l'attente en cours
		repondre(w, 200, map[string]any{"ordre": nil})
		return
	}
	attente := attenteEcran
	if q.Get("vite") == "1" { // juste se signaler (au démarrage)
		attente = 0
	}
	select {
	case o := <-c.ordres:
		repondre(w, 200, map[string]any{"ordre": o})
	case <-time.After(attente):
		repondre(w, 200, map[string]any{"ordre": nil})
	case <-r.Context().Done():
	}
	a.ecrans.Lock()
	c.vu = time.Now()
	a.ecrans.Unlock()
}

// GET /api/ecrans (les autres applis)
func (a *App) apiEcrans(w http.ResponseWriter, r *http.Request) {
	a.ecrans.Lock()
	l := []ecran{}
	for id, c := range a.ecrans.l {
		if time.Since(c.vu) > oubliEcran+attenteEcran {
			delete(a.ecrans.l, id)
			continue
		}
		l = append(l, ecran{ID: c.ID, Nom: c.Nom, Lit: c.Lit})
	}
	a.ecrans.Unlock()
	sort.Slice(l, func(i, j int) bool { return l[i].Nom < l[j].Nom })
	repondre(w, 200, l)
}

// POST /api/ecrans/{id}/lancer
func (a *App) apiEcranLancer(w http.ResponseWriter, r *http.Request) {
	var o ordreEcran
	if err := lireCorps(r, &o); err != nil || o.Fichier <= 0 {
		erreur(w, 400, "demande invalide")
		return
	}
	var existe int
	if a.db.QueryRow(`SELECT COUNT(*) FROM fichiers WHERE id=?`, o.Fichier).Scan(&existe); existe == 0 || !a.fichierVisible(o.Profil, o.Fichier) {
		erreur(w, 404, "fichier inconnu")
		return
	}
	a.ecrans.Lock()
	c := a.ecrans.l[r.PathValue("id")]
	present := c != nil && time.Since(c.vu) < oubliEcran+attenteEcran
	a.ecrans.Unlock()
	if !present {
		erreur(w, 404, "Cette télé ne répond plus : Kino est-il toujours ouvert dessus ?")
		return
	}
	o.Action, o.De = "lancer", propre(o.De, 40)
	select {
	case c.ordres <- o:
		repondre(w, 200, map[string]any{"ok": true, "nom": c.Nom})
	default:
		erreur(w, 409, "La télé a déjà des demandes en attente : réessaie dans un instant.")
	}
}
