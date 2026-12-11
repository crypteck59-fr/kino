package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLancerSurLaTele(t *testing.T) {
	a, _ := appDeTest(t)
	if _, err := a.scanner(); err != nil {
		t.Fatal(err)
	}
	var fichier int64
	a.db.QueryRow(`SELECT id FROM fichiers ORDER BY id LIMIT 1`).Scan(&fichier)

	// Personne n'écoute : liste vide, lancer refusé.
	if l := appeler(t, a, "GET", "/api/ecrans", "")["_liste"].([]any); len(l) != 0 {
		t.Fatalf("écrans fantômes : %v", l)
	}
	if c := appeler(t, a, "POST", "/api/ecrans/tele-salon-1/lancer", fmt.Sprintf(`{"fichier":%d}`, fichier))["_code"]; c != 404.0 {
		t.Fatalf("lancer sans télé : %v", c)
	}

	// La télé se signale, puis attend.
	appeler(t, a, "GET", "/api/ecrans/attendre?id=tele-salon-1&nom=Salon&vite=1", "")
	l := appeler(t, a, "GET", "/api/ecrans", "")["_liste"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["nom"] != "Salon" {
		t.Fatalf("liste : %v", l)
	}
	recu := make(chan string, 1)
	go func() {
		req := httptest.NewRequest("GET", "/api/ecrans/attendre?id=tele-salon-1&nom=Salon", nil)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		recu <- w.Body.String()
	}()
	time.Sleep(100 * time.Millisecond)
	if r := appeler(t, a, "POST", "/api/ecrans/tele-salon-1/lancer", fmt.Sprintf(`{"fichier":%d,"profil":0,"de":"PC"}`, fichier)); r["_code"] != 200.0 {
		t.Fatalf("lancer : %v", r)
	}
	select {
	case b := <-recu:
		var v struct{ Ordre ordreEcran }
		json.Unmarshal([]byte(b), &v)
		if v.Ordre.Action != "lancer" || v.Ordre.Fichier != fichier || v.Ordre.De != "PC" {
			t.Fatalf("ordre reçu : %s", b)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("la télé n'a rien reçu")
	}

	// Un profil enfant n'envoie pas un fichier qu'il ne voit pas (fichier pas encore reconnu = adultes seulement).
	a.db.Exec(`INSERT INTO profils(nom, enfant, age_max, cree_le) VALUES('Romy', 1, 6, 0)`)
	oublierEnfants()
	var romy int64
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Romy'`).Scan(&romy)
	if !a.fichierVisible(romy, fichier) {
		if c := appeler(t, a, "POST", "/api/ecrans/tele-salon-1/lancer", fmt.Sprintf(`{"fichier":%d,"profil":%d}`, fichier, romy))["_code"]; c != 404.0 {
			t.Fatalf("enfant : %v", c)
		}
	}

	// Fermé depuis internet.
	if !fermeAInternet(httptest.NewRequest("GET", "/api/ecrans", strings.NewReader(""))) {
		t.Fatal("écrans ouverts sur internet")
	}
}
