package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// parInternet : une requête arrivée par la porte internet (derrière la porte d'entrée HTTPS).
func parInternet(t *testing.T, a *App, methode, url, corps string, entetes map[string]string) (int, map[string]any, []any) {
	t.Helper()
	req := httptest.NewRequest(methode, url, strings.NewReader(corps))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	for k, v := range entetes {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	a.porteInternet(a.routes()).ServeHTTP(w, req)
	var v any
	json.Unmarshal(w.Body.Bytes(), &v)
	m, _ := v.(map[string]any)
	l, _ := v.([]any)
	return w.Code, m, l
}

func TestPorteInternet(t *testing.T) {
	limiteurConnexion = essais{rates: map[string][]time.Time{}, verrous: map[string]time.Time{}}
	a, _ := appDeTest(t)
	if _, err := a.scanner(); err != nil {
		t.Fatal(err)
	}
	a.cfg.Cle = "cle-de-la-maison"
	a.seerr, a.biblio = nouveauSeerr(a.cfg), nouvelleBibliotheque(a.cfg)
	a.db.Exec(`INSERT INTO profils(nom, enfant, age_max, cree_le) VALUES('Papa', 0, 0, 0), ('Romy', 1, 6, 0)`)
	oublierEnfants()
	var papa, romy int64
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Papa'`).Scan(&papa)
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Romy'`).Scan(&romy)
	a.db.Exec(`INSERT INTO comptes(nom, mdp, profils, cree_le) VALUES('famille', ?, '', 0), ('romy', ?, ?, 0)`,
		hacherMdp("bon-mot-de-passe"), hacherMdp("mdp-de-romy"), fmt.Sprint(romy))

	// Sans compte : rien, sauf la santé (réduite) et la connexion ; jamais les réglages.
	if c, _, _ := parInternet(t, a, "GET", "/api/films", "", nil); c != 401 {
		t.Fatalf("films sans compte : %d", c)
	}
	if c, m, _ := parInternet(t, a, "GET", "/api/sante", "", nil); c != 200 || m["films"] != nil || m["nom"] != "Kino" {
		t.Fatalf("santé par internet : %d %v", c, m)
	}
	for _, u := range []string{"/reglages", "/", "/api/reglages/etat", "/api/reglages"} {
		if c, _, _ := parInternet(t, a, "GET", u, "", nil); c != 404 {
			t.Fatalf("%s ouvert par internet : %d", u, c)
		}
	}

	// Mauvais mot de passe : 5 essais puis blocage (même avec le bon).
	for i := 0; i < 5; i++ {
		if c, _, _ := parInternet(t, a, "POST", "/api/connexion", `{"nom":"famille","mdp":"faux"}`, nil); c != 401 {
			t.Fatalf("essai %d : %d", i, c)
		}
	}
	if c, m, _ := parInternet(t, a, "POST", "/api/connexion", `{"nom":"famille","mdp":"bon-mot-de-passe"}`, nil); c != 429 {
		t.Fatalf("pas bloqué après 5 essais : %d %v", c, m)
	}
	limiteurConnexion = essais{rates: map[string][]time.Time{}, verrous: map[string]time.Time{}}

	// Bon mot de passe : un jeton, qui ouvre tout (sans la clé de la maison), en en-tête ou dans l'adresse.
	c, m, _ := parInternet(t, a, "POST", "/api/connexion", `{"nom":"FAMILLE","mdp":"bon-mot-de-passe","appareil":"Téléphone"}`, nil)
	jeton, _ := m["jeton"].(string)
	if c != 200 || len(jeton) != 64 {
		t.Fatalf("connexion : %d %v", c, m)
	}
	h := map[string]string{"X-Jeton": jeton}
	if c, _, l := parInternet(t, a, "GET", fmt.Sprintf("/api/films?profil=%d", papa), "", h); c != 200 || len(l) != 1 {
		t.Fatalf("films avec le jeton : %d %v", c, l)
	}
	if c, _, l := parInternet(t, a, "GET", "/api/profils?jeton="+jeton, "", nil); c != 200 || len(l) != 2 {
		t.Fatalf("profils (jeton dans l'adresse) : %d %v", c, l)
	}
	// Gestion des profils et tri : à la maison seulement.
	if c, _, _ := parInternet(t, a, "POST", "/api/profils", `{"nom":"Intrus"}`, h); c != 404 {
		t.Fatalf("création de profil par internet : %d", c)
	}
	if c, _, _ := parInternet(t, a, "POST", "/api/scan", "", h); c != 404 {
		t.Fatalf("tri par internet : %d", c)
	}
	// Faux jeton.
	if c, _, _ := parInternet(t, a, "GET", "/api/films", "", map[string]string{"X-Jeton": strings.Repeat("0", 64)}); c != 401 {
		t.Fatalf("faux jeton : %d", c)
	}

	// Compte limité au profil enfant de Romy : il ne voit que Romy, et pas le film (pas pour 6 ans).
	_, m, _ = parInternet(t, a, "POST", "/api/connexion", `{"nom":"romy","mdp":"mdp-de-romy"}`, nil)
	hr := map[string]string{"X-Jeton": m["jeton"].(string)}
	if _, _, l := parInternet(t, a, "GET", "/api/profils", "", hr); len(l) != 1 || l[0].(map[string]any)["nom"] != "Romy" {
		t.Fatalf("profils du compte de Romy : %v", l)
	}
	if _, _, l := parInternet(t, a, "GET", fmt.Sprintf("/api/films?profil=%d", papa), "", hr); len(l) != 0 {
		t.Fatalf("le compte de Romy voit les films de Papa : %v", l)
	}
	var fichier int64
	a.db.QueryRow(`SELECT x.id FROM fichiers x JOIN groupes g ON g.cle = x.groupe WHERE g.film_id IS NOT NULL LIMIT 1`).Scan(&fichier)
	if c, _, _ := parInternet(t, a, "GET", fmt.Sprintf("/api/fichiers/%d/flux", fichier), "", hr); c != 404 {
		t.Fatalf("le compte de Romy lit un film pas pour elle : %d", c)
	}

	// Déconnexion : le jeton ne marche plus.
	parInternet(t, a, "POST", "/api/deconnexion", "", h)
	if c, _, _ := parInternet(t, a, "GET", "/api/films", "", h); c != 401 {
		t.Fatalf("jeton encore valable après déconnexion : %d", c)
	}

	// À la maison : la connexion marche aussi (pour garder le jeton avant de sortir), et la santé donne l'adresse.
	a.cfg.PortInternet, a.cfg.AdresseInternet = "8099", "https://kino.exemple.fr"
	a.cfg.Cle = "" // (avec une clé, l'appli de la maison l'envoie aussi)
	r := appeler(t, a, "POST", "/api/connexion", `{"nom":"famille","mdp":"bon-mot-de-passe"}`)
	if r["_code"].(float64) != 200 || r["adresse_internet"] != "https://kino.exemple.fr" {
		t.Fatalf("connexion à la maison : %v", r)
	}
	req := httptest.NewRequest("GET", "/api/sante", nil)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"internet":"https://kino.exemple.fr"`) {
		t.Fatalf("santé à la maison : %s", w.Body.String())
	}
}
