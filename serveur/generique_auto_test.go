package main

import (
	"context"
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// son de synthèse : bruit filtré qui change toutes les 0,3 s (assez riche pour l'empreinte)
func sonAleatoire(r *rand.Rand, secondes float64) []int16 {
	n := int(secondes * empFreq)
	s := make([]int16, n)
	f1, f2 := 400.0, 900.0
	for i := 0; i < n; i++ {
		if i%2400 == 0 {
			f1, f2 = 300+r.Float64()*1500, 300+r.Float64()*1500
		}
		t := float64(i) / empFreq
		v := 0.3*math.Sin(2*math.Pi*f1*t) + 0.2*math.Sin(2*math.Pi*f2*t) + 0.05*(r.Float64()*2-1)
		s[i] = int16(v * 20000)
	}
	return s
}

func TestGeneriqueDeSynthese(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	generique := sonAleatoire(r, 45) // 45 s, identique dans chaque épisode
	debuts := []float64{0, 62, 95.5, 30, 140}
	var emps [][]uint32
	for _, d := range debuts {
		var ep []int16
		ep = append(ep, sonAleatoire(r, d)...)
		ep = append(ep, make([]int16, empFreq/2)...) // un petit silence comme souvent
		ep = append(ep, generique...)
		ep = append(ep, sonAleatoire(r, 200)...)
		emps = append(emps, empreinteSon(ep))
	}
	gens := generiquesDeLaSaison(emps)
	for i, g := range gens {
		attendu := debuts[i] + 0.5
		if math.Abs(g[0]-attendu) > 0.6 || math.Abs(g[1]-(attendu+45)) > 0.8 {
			t.Errorf("épisode %d : trouvé %.1f → %.1f, attendu %.1f → %.1f", i, g[0], g[1], attendu, attendu+45)
		}
	}
	// deux épisodes sans rien en commun : pas de générique inventé
	sans := generiquesDeLaSaison([][]uint32{empreinteSon(sonAleatoire(r, 300)), empreinteSon(sonAleatoire(r, 300))})
	for _, g := range sans {
		if g[1] > g[0] {
			t.Errorf("générique inventé : %.1f → %.1f", g[0], g[1])
		}
	}
	// le silence ne doit pas passer pour un générique
	silence := generiquesDeLaSaison([][]uint32{empreinteSon(make([]int16, 120*empFreq)), empreinteSon(make([]int16, 120*empFreq))})
	for _, g := range silence {
		if g[1] > g[0] {
			t.Errorf("silence pris pour un générique : %.1f → %.1f", g[0], g[1])
		}
	}
}

// Essai sur de vrais épisodes : KINO_GENERIQUE="dossier1|dossier2" (au plus KINO_GENERIQUE_N épisodes par dossier, 4 par défaut).
func TestGeneriqueReel(t *testing.T) {
	liste := os.Getenv("KINO_GENERIQUE")
	if liste == "" {
		t.Skip("KINO_GENERIQUE non fourni")
	}
	a := &App{cfg: &Config{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}}
	for _, dossier := range strings.Split(liste, "|") {
		var fichiers []string
		filepath.WalkDir(dossier, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && extVideo(filepath.Base(p)) {
				fichiers = append(fichiers, p)
			}
			return nil
		})
		sort.Strings(fichiers)
		n := 4
		if v := os.Getenv("KINO_GENERIQUE_N"); v != "" {
			n = int(v[0] - '0')
		}
		if len(fichiers) > n {
			fichiers = fichiers[:n]
		}
		var emps [][]uint32
		for _, f := range fichiers {
			t0 := time.Now()
			cache := filepath.Join(os.TempDir(), "kino-emp2-"+filepath.Base(f)+".bin")
			if b, err := os.ReadFile(cache); err == nil && os.Getenv("KINO_GENERIQUE_CACHE") != "" {
				e := make([]uint32, len(b)/4)
				for k := range e {
					e[k] = binary.LittleEndian.Uint32(b[4*k:])
				}
				emps = append(emps, e)
				continue
			}
			e, err := a.prendreEmpreinte(context.Background(), f, empMaxSecondes)
			b := make([]byte, 4*len(e))
			for k, v := range e {
				binary.LittleEndian.PutUint32(b[4*k:], v)
			}
			os.WriteFile(cache, b, 0o644)
			if err != nil {
				t.Errorf("%s : %v", f, err)
			}
			t.Logf("empreinte %s : %d valeurs en %s", filepath.Base(f), len(e), time.Since(t0).Round(time.Millisecond))
			emps = append(emps, e)
		}
		for i := 0; i+1 < len(emps); i++ {
			if p, ok := passageCommun(emps[i], emps[i+1]); ok {
				t.Logf("  %d/%d : %s → %s  et  %s → %s", i+1, i+2, mmss(tempsEmpreinte(p.a0)), mmss(tempsEmpreinte(p.a1)),
					mmss(tempsEmpreinte(p.b0)), mmss(tempsEmpreinte(p.b1)))
			}
		}
		for i, g := range generiquesDeLaSaison(emps) {
			chap := ""
			if an, err := a.analyser(context.Background(), fichiers[i]); err == nil {
				if c := introDesChapitres(an); c != nil {
					chap = "   (chapitre Intro : " + mmss(c.Debut) + " → " + mmss(c.Fin) + ")"
				}
			}
			t.Logf("%s → générique %s → %s%s", filepath.Base(fichiers[i]), mmss(g[0]), mmss(g[1]), chap)
		}
	}
}

func mmss(s float64) string {
	return time.Duration(s * float64(time.Second)).Round(100 * time.Millisecond).String()
}
