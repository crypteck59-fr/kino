package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhotoProfil(t *testing.T) {
	a, _ := appDeTest(t)
	appeler(t, a, "POST", "/api/profils", `{"nom":"Zoé","pin":"1234"}`)
	var id int64
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Zoé'`).Scan(&id)
	png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 40)
	url := fmt.Sprintf("/api/profils/%d/photo", id)
	if r := appeler(t, a, "POST", url+"?pin=0000", png); r["_code"].(float64) != 403 {
		t.Fatalf("mauvais code accepté : %v", r)
	}
	if r := appeler(t, a, "POST", url+"?pin=1234", "pas une image"); r["_code"].(float64) != 400 {
		t.Fatalf("texte accepté comme image : %v", r)
	}
	r := appeler(t, a, "POST", url+"?pin=1234", png)
	avatar, _ := r["avatar"].(string)
	if !strings.HasPrefix(avatar, "/api/photos/") || !strings.HasSuffix(avatar, ".png") {
		t.Fatalf("avatar inattendu : %v", r)
	}
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest("GET", avatar, nil))
	if w.Code != 200 || w.Body.String() != png {
		t.Fatalf("photo non servie : %d", w.Code)
	}
	// Retour à un émoji : la photo est effacée ; une adresse extérieure est refusée.
	appeler(t, a, "PUT", fmt.Sprintf("/api/profils/%d", id), `{"avatar":"🦊","pin_actuel":"1234"}`)
	if l, _ := filepath.Glob(filepath.Join(a.dossierPhotos(), "*")); len(l) != 0 {
		t.Fatalf("photo pas effacée : %v", l)
	}
	if r := appeler(t, a, "PUT", fmt.Sprintf("/api/profils/%d", id), `{"avatar":"http://ailleurs/x.jpg","pin_actuel":"1234"}`); r["_code"].(float64) != 400 {
		t.Fatalf("adresse extérieure acceptée : %v", r)
	}
	// Affiche de la bibliothèque.
	if r := appeler(t, a, "PUT", fmt.Sprintf("/api/profils/%d", id), `{"avatar":"/api/image/w342/affiche.jpg","pin_actuel":"1234"}`); r["_code"].(float64) != 200 {
		t.Fatalf("affiche refusée : %v", r)
	}
	// Suppression du profil : sa photo part avec.
	appeler(t, a, "POST", url+"?pin=1234", png)
	appeler(t, a, "DELETE", fmt.Sprintf("/api/profils/%d", id), `{"pin_actuel":"1234"}`)
	if l, _ := os.ReadDir(a.dossierPhotos()); len(l) != 0 {
		t.Fatal("photo restée après la suppression du profil")
	}
	// Nom de fichier piégé.
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/photos/..%2Flecteur.db", nil))
	if w.Code != 404 {
		t.Fatalf("fichier hors du dossier servi : %d", w.Code)
	}
}
