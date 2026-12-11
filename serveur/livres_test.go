package main

import (
	"slices"
	"testing"
)

func TestLireTitreLivre(t *testing.T) {
	cas := []struct {
		brut, serie string
		tome        float64
		annee       int
		auteurs     []string
	}{
		{"Deadpool Samurai T01 (Kasama-Uesugi) (2022) [Digital-1200] (PapriKa+)", "Deadpool Samurai", 1, 2022, []string{"Kasama", "Uesugi"}},
		{"One Piece - Tome 105 - Le rêve de Luffy", "One Piece", 105, 0, nil},
		{"Solo Leveling Vol. 3", "Solo Leveling", 3, 0, nil},
		{"Astérix #12", "Astérix", 12, 0, nil},
		{"Blacksad 06", "Blacksad", 6, 0, nil},
		{"Batman 1989", "", 0, 0, nil}, // 4 chiffres : pas un tome
		{"Akira T3.5 (Otomo) (1990)", "Akira", 3.5, 1990, []string{"Otomo"}},
		{"L'Arabe du futur", "", 0, 0, nil},
	}
	for _, c := range cas {
		r := lireTitreLivre(c.brut)
		if r.serie != c.serie || r.tome != c.tome || r.annee != c.annee || !slices.Equal(r.auteurs, c.auteurs) {
			t.Errorf("%q → série %q tome %v année %d auteurs %v", c.brut, r.serie, r.tome, r.annee, r.auteurs)
		}
	}
}

func TestGenreLivre(t *testing.T) {
	if g := genreLivre(nil, "Deadpool Samurai [Manga FR]", "", "CBZ"); g != "manga" {
		t.Error("manga attendu, lu", g)
	}
	if g := genreLivre([]string{"Webtoon"}, "", "", "CBZ"); g != "webtoon" {
		t.Error("webtoon attendu, lu", g)
	}
	if g := genreLivre(nil, "Spider-Man", "Marvel", "CBR"); g != "comics" {
		t.Error("comics attendu, lu", g)
	}
	if g := genreLivre(nil, "Blacksad", "", "CBZ"); g != "bd" {
		t.Error("bd attendu, lu", g)
	}
	if g := genreLivre([]string{"Guide"}, "Guide", "", "EPUB"); g != "livre" {
		t.Error("livre attendu, lu", g)
	}
}

func TestTriNaturel(t *testing.T) {
	l := []string{"p10.jpg", "p2.jpg", "000a.jpg", "000.jpg", "p1.jpg"}
	trierNaturel(l)
	if !slices.Equal(l, []string{"000.jpg", "000a.jpg", "p1.jpg", "p2.jpg", "p10.jpg"}) {
		t.Error(l)
	}
	if cleSerie("L'Arabe du futur — Tome") != "l-arabe-du-futur-tome" || cleSerie("Élan vital") != "elan-vital" {
		t.Error(cleSerie("L'Arabe du futur — Tome"), cleSerie("Élan vital"))
	}
}
