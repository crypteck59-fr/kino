package main

// Les BD posées à la main dans le dossier Livres, sans passer par Calibre (ex. Livres/Dreamland/Dreamland T11.cbr).
// Les fichiers que Calibre retrouve lui sont laissés ; tout le reste est pris ici, y compris un livre de Calibre déplacé
// à la main (Calibre ne le trouve plus) : sa fiche metadata.opf donne alors titre, auteurs, couverture et identifiant.
// Sinon série et tome viennent du nom du fichier, et la progression est rattachée au chemin du fichier.

import (
	"fmt"
	"hash/fnv"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type fichierLibre struct {
	chemin, rel, format string
	taille, modifie     int64
}

var formatsLibres = map[string]int{".cbz": 0, ".cbr": 1, ".pdf": 2, ".epub": 3} // ordre de préférence quand un tome existe en plusieurs formats

// chercherLibres parcourt le dossier ; l'empreinte (noms, tailles, dates) dit si quelque chose a changé.
func (b *Bibliotheque) chercherLibres() ([]fichierLibre, string) {
	var tous []fichierLibre
	var parcourir func(dossier string, profondeur int)
	parcourir = func(dossier string, profondeur int) {
		if profondeur > 6 {
			return
		}
		entrees, err := os.ReadDir(dossier)
		if err != nil {
			return
		}
		for _, e := range entrees {
			nom := e.Name()
			if strings.HasPrefix(nom, ".") {
				continue
			}
			chemin := filepath.Join(dossier, nom)
			if e.IsDir() {
				parcourir(chemin, profondeur+1)
				continue
			}
			ext := strings.ToLower(filepath.Ext(nom))
			if _, ok := formatsLibres[ext]; !ok {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			rel, _ := filepath.Rel(b.dossier, chemin)
			tous = append(tous, fichierLibre{chemin: chemin, rel: filepath.ToSlash(rel), format: strings.ToUpper(ext[1:]), taille: info.Size(), modifie: info.ModTime().Unix()})
		}
	}
	parcourir(b.dossier, 0)
	// un même tome en CBR et en PDF : on garde le meilleur format
	meilleur := map[string]fichierLibre{}
	for _, f := range tous {
		cle := strings.ToLower(strings.TrimSuffix(f.rel, filepath.Ext(f.rel)))
		if g, ok := meilleur[cle]; !ok || formatsLibres["."+strings.ToLower(f.format)] < formatsLibres["."+strings.ToLower(g.format)] {
			meilleur[cle] = f
		}
	}
	garde := make([]fichierLibre, 0, len(meilleur))
	for _, f := range meilleur {
		garde = append(garde, f)
	}
	sort.Slice(garde, func(i, j int) bool { return garde[i].rel < garde[j].rel })
	h := fnv.New64a()
	for _, f := range garde {
		fmt.Fprint(h, f.rel, "|", f.taille, "|", f.modifie, ";")
	}
	return garde, fmt.Sprintf("%d-%x", len(garde), h.Sum64())
}

var (
	rePrefixeSite  = regexp.MustCompile(`(?i)^(?:comics|bd|manga|mangas)\s*fr\s*-\s*`)
	reNumeroMilieu = regexp.MustCompile(`\s-\s0*(\d{1,3})(?:\s-\s|$)`)
)

// nomLibre : « Comics.FR.-.Injustice … - 02 - Année Deux » → « Comics FR - Injustice … » sans le préfixe ;
// « zzInjustice 2 - 01 » → « Injustice 2 - 01 » (les « zz » servent à trier les dossiers) ; les points deviennent des espaces.
func nomLibre(base string) string {
	s := strings.ReplaceAll(base, ".", " ")
	if len(s) > 2 && strings.HasPrefix(strings.ToLower(s), "zz") {
		r := strings.TrimLeft(s, "zZ")
		if r != "" && unicode.IsUpper([]rune(r)[0]) {
			s = r
		}
	}
	s = strings.TrimSpace(reEspacesLivre.ReplaceAllString(s, " "))
	return rePrefixeSite.ReplaceAllString(s, "")
}

var (
	reOpfTitre   = regexp.MustCompile(`<dc:title[^>]*>([^<]*)</dc:title>`)
	reOpfAuteur  = regexp.MustCompile(`<dc:creator[^>]*>([^<]*)</dc:creator>`)
	reOpfUUID    = regexp.MustCompile(`<dc:identifier[^>]*scheme="uuid"[^>]*>([^<]*)</dc:identifier>`)
	reOpfSujet   = regexp.MustCompile(`<dc:subject[^>]*>([^<]*)</dc:subject>`)
	reOpfEditeur = regexp.MustCompile(`<dc:publisher[^>]*>([^<]*)</dc:publisher>`)
	reOpfSerie   = regexp.MustCompile(`<meta name="calibre:series" content="([^"]*)"`)
	reOpfIndex   = regexp.MustCompile(`<meta name="calibre:series_index" content="([^"]*)"`)
)

type ficheOpf struct {
	titre, uuid, editeur, serie string
	auteurs, sujets             []string
	index                       float64
}

// lireOpf : la fiche que Calibre laisse à côté de chaque livre (nil si absente).
func lireOpf(dossier string) *ficheOpf {
	brut, err := os.ReadFile(filepath.Join(dossier, "metadata.opf"))
	if err != nil {
		return nil
	}
	s := string(brut)
	un := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(s); m != nil {
			return strings.TrimSpace(html.UnescapeString(m[1]))
		}
		return ""
	}
	tous := func(re *regexp.Regexp) []string {
		var l []string
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			if v := strings.TrimSpace(html.UnescapeString(m[1])); v != "" {
				l = append(l, v)
			}
		}
		return l
	}
	o := &ficheOpf{titre: un(reOpfTitre), uuid: un(reOpfUUID), editeur: un(reOpfEditeur), serie: un(reOpfSerie), auteurs: tous(reOpfAuteur), sujets: tous(reOpfSujet)}
	o.index, _ = strconv.ParseFloat(un(reOpfIndex), 64)
	return o
}

// preparerLibres : connus = les fichiers que Calibre retrouve (ceux-là ne sont pas repris ici).
func (b *Bibliotheque) preparerLibres(fichiers []fichierLibre, connus map[string]bool) []*Livre {
	var livres []*Livre
	for _, f := range fichiers {
		if connus[filepath.Clean(f.chemin)] {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(f.rel))
		id := int64(h.Sum64()%(1<<50)) + (1 << 50) // loin des numéros de Calibre
		base := strings.TrimSuffix(filepath.Base(f.rel), filepath.Ext(f.rel))
		opf := lireOpf(filepath.Dir(f.chemin))
		if opf != nil && opf.titre != "" {
			base = opf.titre
		}
		nom := nomLibre(base)
		lu := lireTitreLivre(nom)
		if lu.serie == "" {
			propre := strings.TrimSpace(reEspacesLivre.ReplaceAllString(reParenthLivre.ReplaceAllString(reCrochetsLivre.ReplaceAllString(nom, " "), " "), " "))
			if m := reNumeroMilieu.FindStringSubmatchIndex(propre); m != nil && m[0] > 0 {
				lu.tome, _ = strconv.ParseFloat(propre[m[2]:m[3]], 64)
				lu.serie = strings.Trim(propre[:m[0]], " -:.")
			}
		}
		l := &Livre{ID: id, uuid: "fichier:" + f.rel, fichier: f.chemin, Format: f.format, modifie: f.modifie, Ajoute: f.modifie,
			Titre: lu.titre, Serie: lu.serie, Tome: lu.tome, Annee: lu.annee, Auteurs: lu.auteurs}
		var sujets []string
		editeur := f.rel
		if opf != nil {
			if opf.uuid != "" {
				l.uuid = opf.uuid // même identifiant que dans Calibre : la page où l'on s'était arrêté est gardée
			}
			if opf.serie != "" {
				l.Serie, l.Tome = opf.serie, opf.index
			}
			var auteurs []string
			for _, a := range opf.auteurs {
				if !auteurInconnu(a) {
					auteurs = append(auteurs, a)
				}
			}
			if len(auteurs) > 0 {
				l.Auteurs = auteurs
			}
			if c := filepath.Join(filepath.Dir(f.chemin), "cover.jpg"); fichierExiste(c) {
				l.couverture = c
			}
			l.Editeur, sujets = opf.editeur, opf.sujets
			editeur += " " + opf.editeur
		}
		if l.Serie == "" {
			l.Serie = l.Titre
		}
		if l.Auteurs == nil {
			l.Auteurs = []string{}
		}
		l.Genre = genreLivre(sujets, f.rel+" "+b.indice(l), editeur, l.Format)
		l.CleSerie = cleSerie(l.Serie)
		livres = append(livres, l)
	}
	// une série garde un seul genre : si un de ses tomes se dit manga (ou webtoon, comics), toute la série l'est
	rang := map[string]int{"livre": 0, "bd": 1, "comics": 2, "webtoon": 3, "manga": 4}
	genre := map[string]string{}
	for _, l := range livres {
		if g, ok := genre[l.CleSerie]; !ok || rang[l.Genre] > rang[g] {
			genre[l.CleSerie] = l.Genre
		}
	}
	for _, l := range livres {
		l.Genre = genre[l.CleSerie]
	}
	return livres
}

func fichierExiste(c string) bool {
	st, err := os.Stat(c)
	return err == nil && !st.IsDir()
}
