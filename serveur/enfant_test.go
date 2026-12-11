package main

import (
	"fmt"
	"testing"
)

func TestProfilEnfant(t *testing.T) {
	a, _ := appDeTest(t)
	if _, err := a.scanner(); err != nil {
		t.Fatal(err)
	}
	a.db.Exec(`INSERT INTO profils(nom, enfant, cree_le) VALUES('Papa', 0, 0), ('Romy', 1, 0)`)
	oublierEnfants()
	var papa, romy, film, serie int64
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Papa'`).Scan(&papa)
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Romy'`).Scan(&romy)
	a.db.QueryRow(`SELECT id FROM films`).Scan(&film)
	a.db.QueryRow(`SELECT id FROM series`).Scan(&serie)
	nb := func(url string) int {
		l, _ := appeler(t, a, "GET", url, "")["_liste"].([]any)
		return len(l)
	}
	code := func(url string) float64 { return appeler(t, a, "GET", url, "")["_code"].(float64) }

	// Film « 12 ans » et série « 16 ans » : cachés à Romy, visibles pour Papa.
	a.db.Exec(`UPDATE films SET age='FR:12', genres='Aventure'`)
	a.db.Exec(`UPDATE series SET age='FR:16', genres='Drame'`)
	if nb(fmt.Sprintf("/api/films?profil=%d", papa)) != 1 || nb(fmt.Sprintf("/api/films?profil=%d", romy)) != 0 {
		t.Fatal("le film 12 ans devrait être caché au profil enfant seulement")
	}
	if nb(fmt.Sprintf("/api/series?profil=%d", romy)) != 0 || code(fmt.Sprintf("/api/series/%d?profil=%d", serie, romy)) != 404 {
		t.Fatal("la série 16 ans ne doit pas s'ouvrir pour un enfant")
	}
	if code(fmt.Sprintf("/api/films/%d?profil=%d", film, romy)) != 404 || code(fmt.Sprintf("/api/films/%d?profil=%d", film, papa)) != 200 {
		t.Fatal("la fiche du film : 404 pour l'enfant, 200 pour l'adulte")
	}
	if nb(fmt.Sprintf("/api/sagas?profil=%d", romy)) != 0 || nb(fmt.Sprintf("/api/sagas?profil=%d", papa)) != 1 {
		t.Fatal("la saga ne doit apparaître que s'il y a un film pour l'enfant")
	}
	r := appeler(t, a, "GET", fmt.Sprintf("/api/recherche?q=harry&profil=%d", romy), "")
	if l, _ := r["films"].([]any); len(l) != 0 {
		t.Fatal("la recherche ne doit pas trouver le film pour l'enfant")
	}

	// Tous publics : visible. Sans classification : seulement Animation / Familial. Horreur : jamais.
	a.db.Exec(`UPDATE films SET age='FR:TP'`)
	if nb(fmt.Sprintf("/api/films?profil=%d", romy)) != 1 || code(fmt.Sprintf("/api/films/%d?profil=%d", film, romy)) != 200 {
		t.Fatal("un film tous publics doit être visible")
	}
	a.db.Exec(`UPDATE films SET age='', genres='Aventure'`)
	if nb(fmt.Sprintf("/api/films?profil=%d", romy)) != 0 {
		t.Fatal("sans classification et pas pour enfants : caché")
	}
	a.db.Exec(`UPDATE films SET age='', genres='Animation, Familial'`)
	if nb(fmt.Sprintf("/api/films?profil=%d", romy)) != 1 {
		t.Fatal("dessin animé sans classification : visible")
	}
	a.db.Exec(`UPDATE films SET age='US:PG', genres='Horreur'`)
	if nb(fmt.Sprintf("/api/films?profil=%d", romy)) != 0 {
		t.Fatal("l'horreur n'est jamais montrée à un enfant")
	}

	// Pas de BD pour un enfant ; sans profil (anciennes applis), rien ne change.
	if appeler(t, a, "GET", fmt.Sprintf("/api/lecture?profil=%d", romy), "")["_code"].(float64) != 404 {
		t.Fatal("la lecture doit être fermée au profil enfant")
	}
	a.db.Exec(`UPDATE films SET age='FR:16', genres='Drame'`)
	if nb("/api/films") != 1 {
		t.Fatal("sans profil, tout reste visible")
	}
}

func TestAgeEnfantOK(t *testing.T) {
	for _, c := range []struct {
		age, genres string
		ok          bool
	}{{"FR:TP", "Comédie", true}, {"FR:U", "", true}, {"US:PG", "Aventure", true}, {"US:PG-13", "Action", false}, {"FR:12", "Animation", false},
		{"FR:10", "Animation", false}, {"", "Animation", true}, {"", "Drame", false}, {"FR:TP", "Horreur, Comédie", false}, {"FR:TP", "Comédie, Crime", false}, {"FR:TP", "Drame, Guerre", false}, {"US:TV-Y7", "Animation", true}} {
		if ageEnfantOK(c.age, c.genres) != c.ok {
			t.Errorf("%q / %q : %v attendu", c.age, c.genres, c.ok)
		}
	}
}
