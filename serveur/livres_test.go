package main

import (
	"os"
	"path/filepath"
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

func TestNomsLibres(t *testing.T) {
	cas := []struct {
		base, serie string
		tome        float64
	}{
		{"Dreamland Remaster.T01", "Dreamland", 1},
		{"Dreamland.T21", "Dreamland", 21},
		{"Dreamland T11 (Reno LEMAIRE) [eBook officiel 1200]", "Dreamland", 11},
		{"zzInjustice 2 - 01", "Injustice 2", 1},
		{"Comics.FR.-.Injustice (Les Dieux sont parmi nous) - Intégrale - 02 - Année Deux (Urban Comics - Urban Games) [Digital-2750] (TONER-Mafalda)", "Injustice - Intégrale", 2},
		{"Berserk T03 (Miura) (2004) [Digital-1920] [Manga FR] (PRiNTER-PapriKa+)", "Berserk", 3},
	}
	b := &Bibliotheque{indices: map[string]string{}}
	for _, c := range cas {
		l := b.preparerLibres([]fichierLibre{{rel: "x/" + c.base + ".cbr", format: "CBR"}}, nil)[0]
		if l.Serie != c.serie || l.Tome != c.tome {
			t.Errorf("%q : série %q tome %v, attendu %q %v", c.base, l.Serie, l.Tome, c.serie, c.tome)
		}
	}
}

// Un dossier « Livres » sans Calibre (que des fichiers, ex. rangés par Mylar3) est trouvé et lu.
func TestLivresSansCalibre(t *testing.T) {
	racine := t.TempDir()
	films := filepath.Join(racine, "Films")
	serie := filepath.Join(racine, "Livres", "Batman (2016)")
	if err := os.MkdirAll(films, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(serie, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Batman 001 (2016).cbz", "Batman 002 (2016).cbz"} {
		if err := os.WriteFile(filepath.Join(serie, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &Config{Racines: []Racine{{Nom: "Films", Type: "films", Dossier: films}}, dossierDonnees: t.TempDir()}
	b := nouvelleBibliotheque(cfg)
	if b.dossier != filepath.Join(racine, "Livres") {
		t.Fatalf("dossier des livres = %q", b.dossier)
	}
	b.actualiser(true)
	if len(b.livres) != 2 {
		t.Fatalf("%d livres trouvés, 2 attendus", len(b.livres))
	}
	for _, l := range b.livres {
		if l.Serie != "Batman" || (l.Tome != 1 && l.Tome != 2) {
			t.Errorf("livre mal lu : série %q tome %v", l.Serie, l.Tome)
		}
	}
}
