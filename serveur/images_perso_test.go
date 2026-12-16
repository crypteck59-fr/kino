package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImagePersoGroupe(t *testing.T) {
	a, _ := appDeTest(t)
	a.db.Exec(`INSERT INTO sagas(id, nom, affiche) VALUES(10, 'Saga test', 'tmdb.jpg')`)
	png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 40)
	if r := appeler(t, a, "POST", "/api/sagas/10/image/perso?type=affiche", "pas une image"); r["_code"].(float64) != 400 {
		t.Fatalf("texte accepté comme image : %v", r)
	}
	if r := appeler(t, a, "POST", "/api/sagas/10/image/perso?type=autre", png); r["_code"].(float64) != 400 {
		t.Fatalf("type inconnu accepté : %v", r)
	}
	r := appeler(t, a, "POST", "/api/sagas/10/image/perso?type=affiche", png)
	nom, _ := r["chemin"].(string)
	if !strings.HasPrefix(nom, "perso-saga-10-a-") || !strings.HasSuffix(nom, ".png") {
		t.Fatalf("nom inattendu : %v", r)
	}
	// servie comme une image TMDB, à toutes les tailles, sans aller chez TMDB
	for _, taille := range []string{"w342", "w780", "original"} {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/image/"+taille+"/"+nom, nil))
		if w.Code != 200 || w.Body.String() != png {
			t.Fatalf("image non servie en %s : %d", taille, w.Code)
		}
	}
	// devenue l'affiche choisie, et proposée en tête (« moi ») pour y revenir plus tard
	if c := a.imagesChoisies()["saga:10"]; c[0] != nom {
		t.Fatalf("choix non enregistré : %v", c)
	}
	l := appeler(t, a, "GET", "/api/sagas/10/images", "")
	aff := l["affiches"].([]any)
	if len(aff) == 0 || aff[0].(map[string]any)["chemin"] != nom || aff[0].(map[string]any)["langue"] != "moi" || l["affiche_actuelle"] != nom {
		t.Fatalf("image perso pas proposée en tête : %v", l)
	}
	// le fond n'est pas touché ; « remettre l'image d'origine » marche toujours
	appeler(t, a, "POST", "/api/sagas/10/image", `{"type":"affiche","chemin":""}`)
	if c := a.imagesChoisies()["saga:10"]; c[0] != "" {
		t.Fatalf("retour à l'origine raté : %v", c)
	}
	// univers à l'identifiant bizarre : nom de fichier propre
	r = appeler(t, a, "POST", "/api/univers/Star%20Wars!/image/perso?type=fond", png)
	if n, _ := r["chemin"].(string); !strings.HasPrefix(n, "perso-univers-star-wars-f-") {
		t.Fatalf("nom d'univers mal nettoyé : %v", r)
	}
	// une image perso inconnue n'est pas demandée à TMDB
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/image/w342/perso-saga-10-a-1.jpg", nil))
	if w.Code != 404 {
		t.Fatalf("image perso absente : %d", w.Code)
	}
}
