package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Cas tirés de la vraie médiathèque du NAS.
func TestLireFilm(t *testing.T) {
	cas := []struct {
		fichier, dossier, titre, alt string
		annee                        int
		edition                      string
	}{
		{"Harry.Potter.And.The.Chamber.Of.Secrets.2002.MULTI.2160p.WEBRip.MAX.DV.HDR.x265.EAC3.5.1-Amen.mkv", "", "Harry Potter And The Chamber Of Secrets", "", 2002, ""},
		{"Avatar.The.Way.of.Water.2022.MULTi.VF2.HDR.DV.2160p.WEB.H265-FW-Wawacity.promo.mkv", "", "Avatar The Way of Water", "", 2022, ""},
		{"La Communauté De L'Anneau MULTI Bluray 1080p EXTENDED DTS HDMA x264 -MAN OF STYLE.mkv", "", "La Communauté De L'Anneau", "", 0, "Version longue"},
		{"The Hobbit 3 (The Battle Of The Five Armies) Bluray1080p EXTENDED Multi DTS HDMA x264-MAN OF STYLE.mkv", "", "The Hobbit 3", "The Battle Of The Five Armies", 0, "Version longue"},
		{"Iron Man 2 (2010).mkv", "Marvel Cinematic Universe Chronological Edition V8 x265 10bits Bluray Ripp 1080P Multi VFF Phoenix", "Iron Man 2", "", 2010, ""},
		{"Avengers L'ère d'Ultron (2015).mkv", "", "Avengers L'ère d'Ultron", "", 2015, ""},
		{"zootopia.2.2025.multi.truefrench.1080p.bluray.x264-ulysse.mkv", "", "zootopia 2", "", 2025, ""},
		{"1917.2019.MULTi.1080p.BluRay.x264.mkv", "", "1917", "", 2019, ""},
		{"Bebe.Part.En.Vadrouille.1994.MULTi.1080p.HDLight.x264-BACKUP.mkv", "", "Bebe Part En Vadrouille", "", 1994, ""},
		{"Backrooms.2026.1080p.WEB-DL[Ben The Men].mkv", "", "Backrooms", "", 2026, ""},
		{"Camp.Rock.2.The.Final.Jam.mkv", "Camp Rock 2 - The Final Jam (2010)", "Camp Rock 2 The Final Jam", "", 2010, ""},
		{"Mon Film.iso", "", "Mon Film", "", 0, ""},
	}
	for _, c := range cas {
		n := LireFilm(c.fichier, c.dossier)
		if n.Titre != c.titre || n.Annee != c.annee || n.Alternatif != c.alt || n.Edition != c.edition {
			t.Errorf("%s\n  obtenu : %q (%q) %d %q\n  voulu  : %q (%q) %d %q", c.fichier, n.Titre, n.Alternatif, n.Annee, n.Edition, c.titre, c.alt, c.annee, c.edition)
		}
	}
}

func TestLireEpisode(t *testing.T) {
	cas := []struct {
		chemin      string
		titre       string
		annee, s, e int
	}{
		{"Gotham/Saison 1/Gotham.S01E22.FiNAL.MULTi.1080p.WEB.H264-FW.mkv", "Gotham", 0, 1, 22},
		{"Paris Police/1900/Paris.Police.1900.S01E01.FRENCH.1080p.WEB.H264-TFA.mkv", "Paris Police 1900", 0, 1, 1},
		{"The witcher S4/The.Witcher.2019.S04E01.Ce.qui.ne.vous.tue.pas.MULTi.1080p.WEB.DDP.5.1.Atmos.AV1-BTT/The.Witcher.2019.S04E01.Ce.qui.MULTi.1080p.WEB.AV1-BTT.mkv", "The witcher", 2019, 4, 1},
		{"The Crown/Season 4/The Crown - 4x01 - Protecteur de la reine.mkv", "The Crown", 0, 4, 1},
		{"The Crown/Season 5/The Crown_S05E03_Mou Mou.mkv", "The Crown", 0, 5, 3},
		{"CIA (2026)/Season 1/CIA.2026.S01EP03.VOSTFR.1080p.WEB.x265.EAC3-NewBe.mkv", "CIA", 2026, 1, 3},
		{"Lupin/Season 3/Lupin (2021).S04E08.FiNAL.FRENCH.1080p.WEB.H265-SUPPLY.mkv", "Lupin", 2021, 4, 8},
		{"9-1-1/Season 5/9-1-1.2018.S05E14.MULTi.1080p.WEBRip.10bits.x265.DDP5.1-Jarod.mkv", "9-1-1", 2018, 5, 14},
		{"Cat's Eyes (FR)/Saison 1/Cats.Eyes.S01E01.FRENCH.mkv", "Cat's Eyes", 0, 1, 1},
		{"Star Academy/Season 14/Star.Academy.S14E08.Quotidienne.5.2026-10-16.FRENCH.TF1P.1080p.WEB.H264-BYOR.mkv", "Star Academy", 0, 14, 8},
		{"Wakfu/Season 4/Wakfu S04E05 FRENCH 1080p WEB x264 AAC -Tsundere-Raws (ADN).mkv", "Wakfu", 0, 4, 5},
		{"L´ete 36/L.ete.36.S01E02.FRENCH.mkv", "L'ete 36", 0, 1, 2},
		{"Lucky (2026)/Season 1/Lucky.2026.S01E06.Wherever.You.Go.MULTi.AD.1080p.ATV.WEB.SDR.H265-BYOR.mkv", "Lucky", 2026, 1, 6},
		{"Naruto/Naruto.Shippuden.E095.MULTi.1080p.x264-Raton.mkv", "Naruto", 0, 1, 95},
	}
	for _, c := range cas {
		parts := strings.Split(c.chemin, "/")
		n := LireEpisode(parts[len(parts)-1], parts[:len(parts)-1])
		if n.Titre != c.titre || n.Annee != c.annee || n.Saison != c.s || n.Episode != c.e || !n.EstEpisode {
			t.Errorf("%s\n  obtenu : %q %d S%dE%d (%v)\n  voulu  : %q %d S%dE%d", c.chemin, n.Titre, n.Annee, n.Saison, n.Episode, n.EstEpisode, c.titre, c.annee, c.s, c.e)
		}
	}
}

// LISTE=liste.txt go test -run TestListe -v : affiche la lecture de toute une liste de chemins.
func TestListe(t *testing.T) {
	f := os.Getenv("LISTE")
	if f == "" {
		t.Skip("LISTE non fourni")
	}
	fh, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "/")
		if len(parts) < 2 || !extVideo(parts[len(parts)-1]) {
			continue
		}
		var n NomLu
		if parts[0] == "Séries" {
			n = LireEpisode(parts[len(parts)-1], parts[1:len(parts)-1])
			if !n.EstEpisode {
				fmt.Printf("SANS ÉPISODE  %s\n", sc.Text())
			}
			fmt.Printf("S  %-40s %d S%02dE%02d\n", n.Titre, n.Annee, n.Saison, n.Episode)
		} else {
			parent := ""
			if len(parts) > 2 {
				parent = parts[len(parts)-2]
			}
			n = LireFilm(parts[len(parts)-1], parent)
			fmt.Printf("F  %-50s %d (%s) %s\n", n.Titre, n.Annee, n.Alternatif, n.Edition)
		}
	}
}

func TestRequetesReplis(t *testing.T) {
	cas := map[string][]string{
		"01 James Bond 007 contre Dr No": {"01 James Bond 007 contre Dr No", "James Bond 007 contre Dr No"},
		"21 Casino Royale UC":            {"21 Casino Royale UC", "Casino Royale UC", "Casino Royale"},
		"1917":                           {"1917"},
		"21 Jump Street":                 {"21 Jump Street", "Jump Street"},
	}
	for titre, attendu := range cas {
		if l := requetes(titre, ""); strings.Join(l, "|") != strings.Join(attendu, "|") {
			t.Errorf("%q : %q, attendu %q", titre, l, attendu)
		}
	}
}
