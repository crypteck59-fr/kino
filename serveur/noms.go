package main

// Lecture des noms de fichiers : on devine le titre, l'année, et pour les séries
// la saison et l'épisode, à partir de noms souvent en désordre
// (« Harry.Potter.And.The.Chamber.Of.Secrets.2002.MULTI.2160p.WEBRip... »).

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// NomLu : ce qu'on a compris d'un nom de fichier.
type NomLu struct {
	Titre       string // titre principal, propre
	Alternatif  string // texte entre parenthèses, ex. « An Unexpected Journey »
	Annee       int
	Saison      int // séries seulement
	Episode     int
	EpisodeFin  int    // fichier double « S01E01E02 »
	Edition     string // « Version longue », « Director's cut »…
	Resolution  string // « 2160p », « 1080p »… (d'après le nom, l'analyse FFmpeg fait foi)
	EstEpisode  bool
}

// Étiquettes de version : dès qu'on en croise une, le titre est fini.
var etiquettes = map[string]bool{
	"multi": true, "multi2": true, "vff": true, "vf": true, "vf2": true, "vfq": true, "vfi": true, "vo": true,
	"vostfr": true, "truefrench": true, "french": true, "fastsub": true, "subfrench": true, "vost": true,
	"bluray": true, "blu-ray": true, "bdrip": true, "brrip": true, "bdremux": true, "webrip": true, "web-dl": true,
	"webdl": true, "web": true, "hdlight": true, "hdtv": true, "dvdrip": true, "remux": true, "4klight": true,
	"hdr": true, "hdr10": true, "hdr10+": true, "dv": true, "sdr": true, "uhd": true, "4k": true,
	"x264": true, "x265": true, "h264": true, "h265": true, "hevc": true, "av1": true, "avc": true, "10bit": true, "10bits": true,
	"aac": true, "ac3": true, "eac3": true, "ddp": true, "ddp5": true, "dd5": true, "dts": true, "truehd": true, "atmos": true,
	"extended": true, "proper": true, "repack": true, "internal": true, "unrated": true, "imax": true, "remastered": true,
	"nf": true, "amzn": true, "hmax": true, "dsnp": true, "aptv": true, "atvp": true, "integrale": true, "complete": true,
	"custom": true, "light": true, "mhd": true, "1080i": true,
}

var (
	reResolution = regexp.MustCompile(`(?i)(2160p|1080p|1080i|720p|576p|480p)`)
	reAnnee      = regexp.MustCompile(`^(19[2-9]\d|20[0-4]\d)$`)
	reCrochets   = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}`)
	reParens     = regexp.MustCompile(`\(([^)]*)\)`)
	reEspaces    = regexp.MustCompile(`\s+`)
	// S01E02, S01EP03, S01E01E02, S01E01-E02
	reSxE = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,2})\s?ep?(\d{1,3})(?:\s?-?\s?e(\d{1,3}))?(?:[^0-9]|$)`)
	// 4x01
	reNxN = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d{1,2})x(\d{2,3})(?:[^0-9]|$)`)
	// Dossier de saison : « Saison 2 », « Season 10 », « S03 »
	reDossierSaison = regexp.MustCompile(`(?i)^(saison|season|s)\s*(\d{1,2})$|^(specials?|bonus)$`)
	// « The witcher S4 », « Euphoria S3 » : la saison collée au nom du dossier
	reSaisonFin = regexp.MustCompile(`(?i)\s+(s|saison|season)\s*\d{1,2}$`)
	// « E095 », « Episode 12 » (animés sans saison)
	reEpisodeSeul = regexp.MustCompile(`(?i)(?:^|\s)(?:e|ep|episode)\s?(\d{1,4})(?:\s|$)`)
)

// nettoyer remplace les séparateurs par des espaces et enlève les [crochets].
func nettoyer(s string) string {
	s = reCrochets.ReplaceAllString(s, " ")
	s = strings.NewReplacer(".", " ", "_", " ", "´", "'", "’", "'").Replace(s)
	return strings.TrimSpace(reEspaces.ReplaceAllString(s, " "))
}

func estEtiquette(mot string) bool {
	m := strings.ToLower(strings.Trim(mot, "-+()[]"))
	if etiquettes[m] {
		return true
	}
	return reResolution.MatchString(m)
}

// sansExtension enlève l'extension connue d'un fichier vidéo.
func sansExtension(nom string) string {
	ext := path.Ext(nom)
	if len(ext) > 1 && len(ext) <= 5 {
		return strings.TrimSuffix(nom, ext)
	}
	return nom
}

// lireTitre découpe « Titre Année étiquettes… » en titre + année.
func lireTitre(brut string) NomLu {
	var n NomLu
	propre := nettoyer(brut)
	if r := reResolution.FindString(propre); r != "" {
		n.Resolution = strings.ToLower(r)
	}
	low := strings.ToLower(propre)
	switch {
	case strings.Contains(low, "extended") || strings.Contains(low, "version longue"):
		n.Edition = "Version longue"
	case strings.Contains(low, "director") && strings.Contains(low, "cut"):
		n.Edition = "Director's cut"
	case strings.Contains(low, "imax"):
		n.Edition = "IMAX"
	}

	// Années entre parenthèses : « Iron Man 2 (2010) » → on les met à plat.
	propre = reParens.ReplaceAllStringFunc(propre, func(p string) string {
		dedans := strings.TrimSpace(p[1 : len(p)-1])
		if reAnnee.MatchString(dedans) {
			return " " + dedans + " "
		}
		return p
	})
	mots := strings.Fields(propre)

	// Le titre s'arrête à la première étiquette…
	fin := len(mots)
	for i, m := range mots {
		if i > 0 && estEtiquette(m) {
			fin = i
			break
		}
	}
	// …ou à l'année (la dernière avant les étiquettes ; jamais le premier mot : « 1917 »).
	for i := fin - 1; i > 0; i-- {
		if reAnnee.MatchString(mots[i]) {
			n.Annee, _ = strconv.Atoi(mots[i])
			fin = i
			break
		}
	}
	titre := strings.Join(mots[:fin], " ")

	// Texte entre parenthèses : gardé à part (« The Hobbit 1 ( An Unexpected Journey) »).
	if m := reParens.FindStringSubmatch(titre); m != nil {
		alt := strings.TrimSpace(m[1])
		if !strings.EqualFold(alt, "fr") && !strings.EqualFold(alt, "us") && !strings.EqualFold(alt, "uk") {
			n.Alternatif = alt
		}
		titre = reParens.ReplaceAllString(titre, " ")
	}
	titre = strings.Trim(reEspaces.ReplaceAllString(titre, " "), " -–:")
	n.Titre = titre
	return n
}

// trouverEpisode cherche « S01E02 » ou « 4x01 » ; renvoie la position du repère dans le nom.
func trouverEpisode(propre string) (saison, ep, epFin, pos int, ok bool) {
	if m := reSxE.FindStringSubmatchIndex(propre); m != nil {
		saison, _ = strconv.Atoi(propre[m[2]:m[3]])
		ep, _ = strconv.Atoi(propre[m[4]:m[5]])
		if m[6] >= 0 {
			epFin, _ = strconv.Atoi(propre[m[6]:m[7]])
		}
		return saison, ep, epFin, m[0], true
	}
	if m := reNxN.FindStringSubmatchIndex(propre); m != nil {
		saison, _ = strconv.Atoi(propre[m[2]:m[3]])
		ep, _ = strconv.Atoi(propre[m[4]:m[5]])
		return saison, ep, 0, m[0], true
	}
	return 0, 0, 0, 0, false
}

// LireFilm : nom d'un fichier de film (avec le dossier parent en secours).
func LireFilm(fichier, dossierParent string) NomLu {
	n := lireTitre(sansExtension(fichier))
	if dossierParent != "" && (n.Titre == "" || n.Annee == 0) {
		d := lireTitre(dossierParent)
		// Le dossier ne sert que s'il ressemble à un seul film (avec une année).
		if d.Annee != 0 && (n.Titre == "" || cle(d.Titre) == cle(n.Titre) || n.Annee == 0 && strings.HasPrefix(cle(d.Titre), cle(n.Titre))) {
			if n.Titre == "" {
				n.Titre = d.Titre
			}
			n.Annee = d.Annee
		}
	}
	return n
}

// LireEpisode : fichier d'une série. dossiers = les dossiers entre la racine des séries et le fichier.
func LireEpisode(fichier string, dossiers []string) NomLu {
	propre := nettoyer(sansExtension(fichier))
	saison, ep, epFin, pos, ok := trouverEpisode(propre)
	var n NomLu
	if ok {
		n = lireTitre(propre[:pos])
		n.Saison, n.Episode, n.EpisodeFin, n.EstEpisode = saison, ep, epFin, true
	} else {
		n = lireTitre(propre)
	}
	if r := reResolution.FindString(propre); r != "" {
		n.Resolution = strings.ToLower(r)
	}

	// Le nom de la série vient des dossiers (plus propres que les fichiers).
	var morceaux []string
	anneeDossier := 0
	for _, d := range dossiers {
		dd := nettoyer(d)
		if reDossierSaison.MatchString(dd) {
			if m := reDossierSaison.FindStringSubmatch(dd); m[2] != "" && !ok {
				n.Saison, _ = strconv.Atoi(m[2])
			}
			continue
		}
		if _, _, _, _, rep := trouverEpisode(dd); rep {
			continue // dossier de « release »
		}
		lu := lireTitre(dd)
		if lu.Titre == "" {
			continue
		}
		// Un dossier plein d'étiquettes (« Naruto.Shippuden.Ep.080-289.MULTi… ») : on garde juste son titre.
		t := reSaisonFin.ReplaceAllString(lu.Titre, "")
		if lu.Annee != 0 {
			anneeDossier = lu.Annee
		}
		morceaux = append(morceaux, t)
	}
	if len(morceaux) > 0 {
		n.Titre = strings.Join(morceaux, " ")
		n.Alternatif = ""
		if anneeDossier != 0 {
			n.Annee = anneeDossier
		}
	}
	if !ok {
		// Pas de SxxExx : on tente « E095 » / « Episode 12 » (animés), saison 1.
		if m := reEpisodeSeul.FindStringSubmatch(propre); m != nil {
			n.Episode, _ = strconv.Atoi(m[1])
			if n.Saison == 0 {
				n.Saison = 1
			}
			n.EstEpisode = true
		}
	}
	return n
}

// cle : forme simplifiée d'un titre pour comparer (minuscules, lettres et chiffres seulement, sans accents).
func cle(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if a, ok := accents[r]; ok {
			r = a
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var accents = map[rune]rune{
	'à': 'a', 'â': 'a', 'ä': 'a', 'á': 'a', 'ã': 'a', 'å': 'a', 'ç': 'c', 'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'î': 'i', 'ï': 'i', 'í': 'i', 'ì': 'i', 'ô': 'o', 'ö': 'o', 'ó': 'o', 'ò': 'o', 'õ': 'o', 'ø': 'o',
	'ù': 'u', 'û': 'u', 'ü': 'u', 'ú': 'u', 'ÿ': 'y', 'ñ': 'n', 'œ': 'o', 'æ': 'a',
}
