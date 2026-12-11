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

func TestNiveauxEtChoix(t *testing.T) {
	a, _ := appDeTest(t)
	if _, err := a.scanner(); err != nil {
		t.Fatal(err)
	}
	a.db.Exec(`INSERT INTO profils(nom, enfant, age_max, cree_le) VALUES('Petit', 1, 6, 0), ('Ado', 1, 12, 0), ('Grand', 1, 16, 0), ('Adulte', 0, 0, 0)`)
	oublierEnfants()
	id := func(nom string) (n int64) { a.db.QueryRow(`SELECT id FROM profils WHERE nom=?`, nom).Scan(&n); return }
	var film int64
	a.db.QueryRow(`SELECT id FROM films`).Scan(&film)
	voit := func(nom string) bool {
		l, _ := appeler(t, a, "GET", fmt.Sprintf("/api/films?profil=%d", id(nom)), "")["_liste"].([]any)
		return len(l) == 1
	}
	cas := []struct {
		age, genres               string
		petit, ado, grand, adulte bool
	}{
		{"US:PG", "Aventure", false, true, true, true},       // 10 ans et plus ; pas pour un tout-petit (pas un film jeunesse)
		{"FR:TP", "Animation", true, true, true, true},       // dessin animé tous publics : tout le monde
		{"FR:12", "Action", false, true, true, true},         // 12 ans
		{"FR:16", "Drame", false, false, true, true},         // 16 ans
		{"US:R", "Horreur", false, false, true, true},        // l'horreur classée R : seulement 16 ans et adultes
		{"FR:TP", "Comédie, Crime", false, true, true, true}, // crime : caché jusqu'à 10 ans, vu à 12
		{"", "Drame", false, false, true, true},              // sans classification : 16 ans et adultes
	}
	for _, c := range cas {
		a.db.Exec(`UPDATE films SET age=?, genres=?`, c.age, c.genres)
		if voit("Petit") != c.petit || voit("Ado") != c.ado || voit("Grand") != c.grand || voit("Adulte") != c.adulte {
			t.Errorf("%s / %s : petit %v ado %v grand %v adulte %v attendus", c.age, c.genres, c.petit, c.ado, c.grand, c.adulte)
		}
	}

	// Un adulte cache un film de 6 ans à tous les enfants, puis en montre un autre interdit.
	a.db.Exec(`UPDATE films SET age='FR:TP', genres='Animation'`)
	r := appeler(t, a, "POST", fmt.Sprintf("/api/films/%d/enfants?profil=%d", film, id("Adulte")), `{"choix":"cacher"}`)
	if r["choix"] != "cacher" || voit("Petit") || voit("Ado") || !voit("Adulte") {
		t.Fatalf("film caché aux enfants : %v", r)
	}
	a.db.Exec(`UPDATE films SET age='FR:16', genres='Drame'`)
	appeler(t, a, "POST", fmt.Sprintf("/api/films/%d/enfants?profil=%d", film, id("Adulte")), `{"choix":"montrer"}`)
	if !voit("Petit") || !voit("Ado") {
		t.Fatal("film montré aux enfants malgré son âge")
	}
	appeler(t, a, "POST", fmt.Sprintf("/api/films/%d/enfants?profil=%d", film, id("Adulte")), `{"choix":""}`)
	if voit("Petit") {
		t.Fatal("retour à la règle de l'âge")
	}
	// « Seulement pour les enfants » : vu par les enfants, caché aux adultes (liste et fiche).
	appeler(t, a, "POST", fmt.Sprintf("/api/films/%d/enfants?profil=%d", film, id("Adulte")), `{"choix":"enfants"}`)
	if !voit("Petit") || !voit("Grand") || voit("Adulte") {
		t.Fatal("film seulement pour les enfants mal filtré")
	}
	if c := appeler(t, a, "GET", fmt.Sprintf("/api/films/%d?profil=%d", film, id("Adulte")), "")["_code"].(float64); c != 404 {
		t.Fatalf("fiche d'un film pour enfants ouverte par un adulte : %v", c)
	}
	if l, _ := appeler(t, a, "GET", "/api/films", "")["_liste"].([]any); len(l) != 1 {
		t.Fatal("sans profil, tout reste visible")
	}
	appeler(t, a, "PUT", "/api/reglages/enfants", `{"genre":"film","id":`+fmt.Sprint(film)+`,"choix":""}`) // sans connexion : refusé
	if !voit("Petit") {
		t.Fatal("les réglages ont changé sans mot de passe")
	}
	a.db.Exec(`DELETE FROM choix_enfants`)
	// Un enfant ne peut ni forcer un titre, ni changer son âge depuis l'appli.
	if appeler(t, a, "POST", fmt.Sprintf("/api/films/%d/enfants?profil=%d", film, id("Petit")), `{"choix":"montrer"}`)["_code"].(float64) != 403 {
		t.Fatal("un enfant ne doit pas pouvoir forcer un titre")
	}
	appeler(t, a, "PUT", fmt.Sprintf("/api/profils/%d", id("Petit")), `{"enfant":false,"age_max":0}`)
	oublierEnfants()
	if a.ageProfil(id("Petit")) != 6 {
		t.Fatal("l'âge ne doit pas changer depuis l'appli")
	}
	// La fiche d'un adulte dit qui voit le film ; celle d'un enfant ne le dit pas.
	f := appeler(t, a, "GET", fmt.Sprintf("/api/films/%d?profil=%d", film, id("Adulte")), "")
	if e, _ := f["enfants"].(map[string]any); e == nil || len(e["ages"].([]any)) != 1 {
		t.Fatalf("âges du film FR:16 attendus [16] : %v", f["enfants"])
	}
	// Création d'un profil avec un âge, et liste des profils.
	appeler(t, a, "POST", "/api/profils", `{"nom":"Lou","age_max":12}`)
	l := appeler(t, a, "GET", "/api/profils", "")["_liste"].([]any)
	trouve := false
	for _, p := range l {
		m := p.(map[string]any)
		if m["nom"] == "Lou" && m["age_max"].(float64) == 12 && m["enfant"] == true {
			trouve = true
		}
	}
	if !trouve {
		t.Fatal("profil Lou 12 ans introuvable")
	}
}
