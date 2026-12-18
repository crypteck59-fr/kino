package main

// Générique des séries trouvé tout seul (0.11.18) : le générique est le passage dont le SON se répète
// d'un épisode à l'autre d'une même saison. Pour chaque épisode, le serveur prend une « empreinte » du son
// des premières minutes (FFmpeg décode l'audio, puis 32 bits par huitième de seconde décrivent comment
// l'énergie se répartit entre les fréquences), puis compare les empreintes des épisodes voisins :
// le plus long passage commun de 10 s à 3 min (dans les 15 premières minutes) est le générique.
// Ordre de priorité (intro.go) : marqué pour l'épisode > chapitre du fichier > marqué pour la saison > trouvé ici.
// Tourne en tâche de fond, un fichier à la fois, en pause pendant les lectures ; rien n'est modifié dans les vidéos.

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"math/bits"
	"math/cmplx"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	empFreq        = 8000                      // Hz : l'audio est ramené à 8 kHz mono
	empFenetre     = 8192                      // échantillons par tranche analysée (1 s)
	empPas         = 1000                      // une empreinte tous les 1000 échantillons = 0,125 s
	empParSeconde  = float64(empFreq) / empPas // 8 empreintes par seconde
	empMaxSecondes = 900.0                     // on regarde au plus les 15 premières minutes
	empVersion     = 2                         // à monter si l'algorithme change (tout est recalculé)
	genMin         = 10.0                      // un générique dure au moins 10 s
	genMax         = 180.0                     // et au plus 3 min
	genEcartBits   = 8                         // deux empreintes « pareilles » : au plus 8 bits sur 32 diffèrent
	genTrou        = 16                        // un passage commun tolère 2 s de différences
)

// --- empreinte du son ---

// fft : transformée de Fourier (taille puissance de 2), en place.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		b := n >> 1
		for ; j&b != 0; b >>= 1 {
			j ^= b
		}
		j ^= b
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(l)))
		for i := 0; i < n; i += l {
			wn := complex(1, 0)
			for k := 0; k < l/2; k++ {
				u, v := x[i+k], x[i+k+l/2]*wn
				x[i+k], x[i+k+l/2] = u+v, u-v
				wn *= w
			}
		}
	}
}

// empreinteSon : une valeur de 32 bits par pas de 0,125 s (0 = silence, jamais comparé).
// Bit m = l'écart d'énergie (en log) entre les bandes m et m+1 a augmenté depuis la tranche d'il y a 0,5 s
// (d'après Haitsma et Kalker, 33 bandes de 300 à 2000 Hz, insensible au volume). Tranches d'1 s et
// dérivée sur 0,5 s : réglage mesuré sur un vrai générique (100 % de ressemblance, contre 1 % au hasard),
// car deux épisodes ne sont jamais découpés exactement au même huitième de seconde.
const empRetard = 4

func empreinteSon(ech []int16) []uint32 {
	if len(ech) < empFenetre*2 {
		return nil
	}
	const nb = 33
	var bornes [nb + 1]int
	for m := 0; m <= nb; m++ {
		f := 300 * math.Pow(2000.0/300, float64(m)/nb)
		bornes[m] = int(f * empFenetre / empFreq)
	}
	hann := make([]float64, empFenetre)
	for i := range hann {
		hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/(empFenetre-1))
	}
	buf := make([]complex128, empFenetre)
	var hist [][nb]float64
	var sortie []uint32
	for debut := 0; debut+empFenetre <= len(ech); debut += empPas {
		var e [nb]float64
		total := 0.0
		for i := 0; i < empFenetre; i++ {
			v := float64(ech[debut+i]) / 32768
			total += v * v
			buf[i] = complex(v*hann[i], 0)
		}
		fft(buf)
		for m := 0; m < nb; m++ {
			for k := bornes[m]; k < bornes[m+1]; k++ {
				r, im := real(buf[k]), imag(buf[k])
				e[m] += r*r + im*im
			}
			e[m] = math.Log(e[m] + 1e-9)
		}
		hist = append(hist, e)
		var mot uint32
		if len(hist) > empRetard {
			p := hist[len(hist)-1-empRetard]
			for m := 0; m < nb-1; m++ {
				if (e[m]-e[m+1])-(p[m]-p[m+1]) > 0 {
					mot |= 1 << m
				}
			}
		}
		// silence (moins de -55 dB) : pas comparable, sinon tous les silences se ressembleraient
		if total/empFenetre < 3e-6 {
			mot = 0
		}
		sortie = append(sortie, mot)
	}
	return sortie
}

// tempsEmpreinte : l'instant (s) que représente l'empreinte n (milieu de la paire de tranches comparées).
func tempsEmpreinte(n int) float64 {
	return (float64(n*empPas) - float64(empRetard*empPas)/2 + empFenetre/2) / empFreq
}

func (a *App) prendreEmpreinte(ctx context.Context, chemin string, secondes float64) ([]uint32, error) {
	ctx, fin := context.WithTimeout(ctx, 6*time.Minute)
	defer fin()
	cmd := exec.CommandContext(ctx, a.cfg.FFmpeg, "-nostdin", "-v", "error", "-t", strconv.FormatFloat(secondes, 'f', 0, 64),
		"-i", entreeFFmpeg(chemin), "-map", "0:a:0", "-vn", "-sn", "-dn", "-ac", "1", "-ar", strconv.Itoa(empFreq), "-f", "s16le", "-")
	cacher(cmd)
	brut, err := cmd.Output()
	if err != nil && len(brut) < empFreq*30 {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			msg = strings.TrimSpace(string(ee.Stderr))
			if len(msg) > 200 {
				msg = msg[:200]
			}
		}
		return nil, fmt.Errorf("ffmpeg : %s", msg)
	}
	ech := make([]int16, len(brut)/2)
	for i := range ech {
		ech[i] = int16(binary.LittleEndian.Uint16(brut[2*i:]))
	}
	return empreinteSon(ech), nil
}

// --- comparaison de deux épisodes ---

type passage struct{ a0, a1, b0, b1 int } // indices d'empreintes (inclus) dans l'épisode A et l'épisode B

func (p passage) longueur() int { return p.a1 - p.a0 + 1 }

// passageCommun : le plus long passage commun aux deux empreintes (à n'importe quel décalage).
// Sur chaque décalage, une image compte « dans le passage » quand au moins la moitié des images à ±1 s
// se ressemblent ; le passage est ensuite recoupé à la première et la dernière image vraiment pareilles.
func passageCommun(A, B []uint32) (passage, bool) {
	min := int(genMin * empParSeconde)
	max := int(genMax * empParSeconde)
	const r = genTrou / 2 // ±1 s
	var meilleur passage
	trouve := false
	pareil := make([]bool, len(A))
	cumul := make([]int, len(A)+1)
	for dec := -(len(B) - 1); dec < len(A); dec++ { // j = i - dec
		i0, i1 := 0, len(A)
		if dec > 0 {
			i0 = dec
		}
		if len(B)+dec < i1 {
			i1 = len(B) + dec
		}
		if i1-i0 < min {
			continue
		}
		n := 0
		for i := i0; i < i1; i++ {
			x, y := A[i], B[i-dec]
			pareil[i] = x != 0 && y != 0 && bits.OnesCount32(x^y) <= genEcartBits
			if pareil[i] {
				n++
			}
		}
		if n < min/2 {
			continue // trop peu d'images pareilles sur ce décalage
		}
		cumul[i0] = 0
		for i := i0; i < i1; i++ {
			c := 0
			if pareil[i] {
				c = 1
			}
			cumul[i+1] = cumul[i] + c
		}
		debut := -1
		clore := func(fin int) { // [debut, fin) = images « dans le passage »
			for debut < fin && !pareil[debut] {
				debut++
			}
			for fin > debut && !pareil[fin-1] {
				fin--
			}
			if l := fin - debut; l >= min && l <= max && (!trouve || l > meilleur.longueur()) {
				meilleur, trouve = passage{debut, fin - 1, debut - dec, fin - 1 - dec}, true
			}
			debut = -1
		}
		for i := i0; i < i1; i++ {
			g, d := i-r, i+r+1
			if g < i0 {
				g = i0
			}
			if d > i1 {
				d = i1
			}
			dedans := (cumul[d]-cumul[g])*2 >= d-g
			if dedans && debut < 0 {
				debut = i
			} else if !dedans && debut >= 0 {
				clore(i)
			}
		}
		if debut >= 0 {
			clore(i1)
		}
	}
	return meilleur, trouve
}

// generiquesDeLaSaison : pour chaque épisode (même ordre que emps), le générique trouvé (début, fin en secondes),
// en comparant à ses voisins (jusqu'à 3 de chaque côté) ; le candidat qui revient le plus souvent l'emporte.
func generiquesDeLaSaison(emps [][]uint32) [][2]float64 {
	n := len(emps)
	cands := make([][][2]float64, n)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n && j <= i+3; j++ {
			if len(emps[i]) == 0 || len(emps[j]) == 0 {
				continue
			}
			if p, ok := passageCommun(emps[i], emps[j]); ok {
				cands[i] = append(cands[i], [2]float64{tempsEmpreinte(p.a0), tempsEmpreinte(p.a1)})
				cands[j] = append(cands[j], [2]float64{tempsEmpreinte(p.b0), tempsEmpreinte(p.b1)})
			}
		}
	}
	sortie := make([][2]float64, n)
	for i, cs := range cands {
		meilleur, score := -1, -1
		for k, c := range cs {
			s := 0
			for _, d := range cs {
				if math.Abs(c[0]-d[0]) < 3 && math.Abs(c[1]-d[1]) < 3 {
					s++
				}
			}
			if s > score || (s == score && c[1]-c[0] > cs[meilleur][1]-cs[meilleur][0]) {
				meilleur, score = k, s
			}
		}
		if meilleur >= 0 {
			c := cs[meilleur]
			sortie[i] = [2]float64{math.Round(c[0]*10) / 10, math.Round(c[1]*10) / 10}
		}
	}
	return sortie
}

// --- tâche de fond ---

func (a *App) travailleurGeneriques(ctx context.Context) {
	select { // laisse démarrer le serveur et l'analyse
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	for {
		if !a.unPassageGeneriques(ctx) {
			select {
			case <-ctx.Done():
				return
			case <-a.reveilGeneriques:
			case <-time.After(30 * time.Minute):
			}
		}
	}
}

type episodeEmp struct {
	id, taille     int64
	racine, chemin string
	duree          float64
	analyse        bool
}

// unPassageGeneriques : traite UNE saison à revoir (épisodes ajoutés ou changés). Faux s'il n'y a rien à faire.
func (a *App) unPassageGeneriques(ctx context.Context) bool {
	type cleSaison struct {
		serie  int64
		saison int
	}
	rows, err := a.db.Query(`SELECT g.serie_id, x.saison, x.id, x.taille, x.racine, x.chemin, IFNULL(json_extract(x.analyse,'$.duree'),0), x.analyse IS NOT NULL
		FROM fichiers x JOIN groupes g ON g.cle = x.groupe
		WHERE x.genre='episode' AND g.serie_id IS NOT NULL AND x.saison IS NOT NULL
		ORDER BY g.serie_id, x.saison, x.episode, x.id`)
	if err != nil {
		return false
	}
	saisons := map[cleSaison][]episodeEmp{}
	var ordre []cleSaison
	for rows.Next() {
		var k cleSaison
		var e episodeEmp
		rows.Scan(&k.serie, &k.saison, &e.id, &e.taille, &e.racine, &e.chemin, &e.duree, &e.analyse)
		if _, ok := saisons[k]; !ok {
			ordre = append(ordre, k)
		}
		saisons[k] = append(saisons[k], e)
	}
	rows.Close()
	faites := map[cleSaison]string{}
	if r, err := a.db.Query(`SELECT serie_id, saison, signature FROM generiques_saisons`); err == nil {
		for r.Next() {
			var k cleSaison
			var s string
			r.Scan(&k.serie, &k.saison, &s)
			faites[k] = s
		}
		r.Close()
	}
	for _, k := range ordre {
		eps := saisons[k]
		if len(eps) < 2 {
			continue
		}
		sig := fmt.Sprintf("v%d", empVersion)
		pret := true
		for _, e := range eps {
			sig += fmt.Sprintf(";%d:%d", e.id, e.taille)
			pret = pret && e.analyse
		}
		if !pret || faites[k] == sig {
			continue // analyse pas finie (on repassera) ou déjà faite
		}
		a.traiterSaisonGeneriques(ctx, k.serie, k.saison, eps, sig)
		return ctx.Err() == nil
	}
	return false
}

func (a *App) traiterSaisonGeneriques(ctx context.Context, serie int64, saison int, eps []episodeEmp, sig string) {
	t0 := time.Now()
	emps := make([][]uint32, len(eps))
	for i, e := range eps {
		var blob []byte
		var taille int64
		if a.db.QueryRow(`SELECT taille, donnees FROM empreintes WHERE fichier_id=? AND version=?`, e.id, empVersion).Scan(&taille, &blob) == nil && taille == e.taille {
			emps[i] = make([]uint32, len(blob)/4)
			for j := range emps[i] {
				emps[i][j] = binary.LittleEndian.Uint32(blob[4*j:])
			}
			continue
		}
		// pendant qu'on regarde un film ou un épisode (et 2 min après), on ne lit pas le disque : pas de saccades
		for lecturesEnCours.Load() > 0 || time.Since(time.Unix(derniereLecture.Load(), 0)) < 2*time.Minute {
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
		chemin, ok := a.cheminComplet(e.racine, e.chemin)
		if !ok {
			return // disque débranché : on repassera
		}
		secondes := empMaxSecondes
		if e.duree > 0 && e.duree*0.4 < secondes {
			secondes = math.Max(e.duree*0.4, 60)
		}
		emp, err := a.prendreEmpreinte(ctx, chemin, secondes)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("générique : empreinte de %s : %v", e.chemin, err)
		}
		emps[i] = emp
		blob = make([]byte, 4*len(emp))
		for j, v := range emp {
			binary.LittleEndian.PutUint32(blob[4*j:], v)
		}
		a.db.Exec(`INSERT INTO empreintes(fichier_id, version, taille, donnees) VALUES(?,?,?,?)
			ON CONFLICT(fichier_id) DO UPDATE SET version=excluded.version, taille=excluded.taille, donnees=excluded.donnees`, e.id, empVersion, e.taille, blob)
		select { // un peu de repos entre deux fichiers : le disque et le processeur restent disponibles
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	gens := generiquesDeLaSaison(emps)
	trouves := 0
	tx, err := a.db.Begin()
	if err != nil {
		return
	}
	for i, e := range eps {
		tx.Exec(`DELETE FROM intros_auto WHERE fichier_id=?`, e.id)
		if g := gens[i]; g[1] > g[0] {
			tx.Exec(`INSERT INTO intros_auto(fichier_id, debut, fin) VALUES(?,?,?)`, e.id, g[0], g[1])
			trouves++
		}
	}
	tx.Exec(`INSERT INTO generiques_saisons(serie_id, saison, signature, trouves, episodes) VALUES(?,?,?,?,?)
		ON CONFLICT(serie_id, saison) DO UPDATE SET signature=excluded.signature, trouves=excluded.trouves, episodes=excluded.episodes`,
		serie, saison, sig, trouves, len(eps))
	if tx.Commit() != nil {
		return
	}
	var titre string
	a.db.QueryRow(`SELECT titre FROM series WHERE id=?`, serie).Scan(&titre)
	log.Printf("générique : %s saison %d : trouvé pour %d épisodes sur %d (%s)", titre, saison, trouves, len(eps), time.Since(t0).Round(time.Second))
}

func (a *App) reveillerGeneriques() {
	select {
	case a.reveilGeneriques <- struct{}{}:
	default:
	}
}

// introAuto : le générique trouvé tout seul pour ce fichier (nil sinon).
func (a *App) introAuto(fichier int64) *Intro {
	var in Intro
	if a.db.QueryRow(`SELECT debut, fin FROM intros_auto WHERE fichier_id=?`, fichier).Scan(&in.Debut, &in.Fin) != nil {
		return nil
	}
	in.Source = "auto"
	return &in
}

// etatGeneriques : pour les réglages / le journal : saisons faites et génériques trouvés.
func (a *App) etatGeneriques() (saisons, episodes, trouves int) {
	a.db.QueryRow(`SELECT COUNT(*), IFNULL(SUM(episodes),0), IFNULL(SUM(trouves),0) FROM generiques_saisons`).Scan(&saisons, &episodes, &trouves)
	return
}
