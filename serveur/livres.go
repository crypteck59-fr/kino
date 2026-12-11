package main

// Lecture : BD, mangas, comics rangés par Calibre dans un dossier du NAS (ex. /media/DD Média/Livres).
// Le serveur lit metadata.db sur une COPIE (la bibliothèque n'est jamais modifiée), retrouve séries
// et tomes (dans Calibre, ou à défaut dans le titre), et garde la page où chaque profil s'est arrêté.

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// Livre : un livre de Calibre, tel que l'appli le voit.
type Livre struct {
	ID       int64    `json:"id"`
	Titre    string   `json:"titre"` // titre nettoyé (sans [Digital-1200], (PapriKa+)…)
	Serie    string   `json:"serie"`
	CleSerie string   `json:"cle_serie"`
	Tome     float64  `json:"tome"` // 0 = sans numéro
	Auteurs  []string `json:"auteurs"`
	Annee    int      `json:"annee,omitempty"`
	Editeur  string   `json:"editeur,omitempty"`
	Genre    string   `json:"genre"`  // manga, bd, comics, webtoon, livre
	Format   string   `json:"format"` // CBZ, CBR, PDF, EPUB…
	Resume   string   `json:"resume,omitempty"`
	Ajoute   int64    `json:"ajoute"`

	uuid       string // identifiant stable de Calibre (la progression y est rattachée)
	fichier    string // chemin complet du fichier lu
	couverture string // cover.jpg de Calibre ("" = première page)
	modifie    int64  // date du fichier (change si le fichier est remplacé)
}

// Lisible : ce que la liseuse de l'appli sait ouvrir (les livres en texte, EPUB, viendront ensuite).
func (l *Livre) lisible() bool {
	return l.Format == "CBZ" || l.Format == "CBR" || (l.Format == "PDF" && mutool() != "")
}

type Bibliotheque struct {
	mu         sync.RWMutex
	dossier    string // dossier Calibre ("" = pas de bibliothèque)
	donnees    string // DATA_DIR/lecture
	empreinte  string // taille + date de metadata.db au dernier chargement
	verifie    time.Time
	livres     map[int64]*Livre
	indices    map[string]string // indices lus dans les archives (noms des dossiers internes), par fichier+date
	charge     sync.Mutex        // un seul chargement à la fois
	prechauffe atomic.Bool       // couvertures en préparation
}

func nouvelleBibliotheque(cfg *Config) *Bibliotheque {
	b := &Bibliotheque{dossier: dossierLivres(cfg), donnees: filepath.Join(cfg.dossierDonnees, "lecture"),
		livres: map[int64]*Livre{}, indices: map[string]string{}}
	if b.dossier != "" {
		log.Printf("lecture : dossier des livres %s", b.dossier)
	}
	return b
}

// dossierLivres : le réglage « livres », sinon un dossier « Livres » à côté des films (avec ou sans Calibre).
func dossierLivres(cfg *Config) string {
	if v := os.Getenv("LIVRES"); v != "" {
		return v
	}
	if cfg.Livres != "" {
		return cfg.Livres
	}
	for _, r := range cfg.Racines {
		d := filepath.Join(filepath.Dir(filepath.Clean(r.Dossier)), "Livres")
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return ""
}

// actualiser relit le dossier des livres si quelque chose a changé (au plus toutes les 30 s, sauf si force) :
// la base de Calibre (metadata.db) s'il y en a une, et toujours les fichiers posés à la main.
func (b *Bibliotheque) actualiser(force bool) {
	if b.dossier == "" {
		return
	}
	b.charge.Lock()
	defer b.charge.Unlock()
	b.mu.RLock()
	recent := time.Since(b.verifie) < 30*time.Second
	b.mu.RUnlock()
	if recent && !force {
		return
	}
	if _, err := os.Stat(b.dossier); err != nil {
		// Disque débranché : on garde ce qu'on connaissait.
		b.mu.Lock()
		b.verifie = time.Now()
		b.mu.Unlock()
		return
	}
	// les fichiers posés à la main dans le dossier (sans passer par Calibre)
	libres, empLibres := b.chercherLibres()
	source := filepath.Join(b.dossier, "metadata.db")
	emp := "sans Calibre|" + empLibres
	st, err := os.Stat(source)
	avecCalibre := err == nil
	if avecCalibre {
		emp = fmt.Sprint(st.Size(), "-", st.ModTime().UnixNano(), "|", empLibres)
	}
	b.mu.RLock()
	pareil := emp == b.empreinte
	b.mu.RUnlock()
	if pareil {
		b.mu.Lock()
		b.verifie = time.Now()
		b.mu.Unlock()
		return
	}
	livres := map[int64]*Livre{}
	if avecCalibre {
		if lus, err := b.lireCalibre(source); err != nil {
			log.Printf("lecture : Calibre illisible : %v", err)
		} else {
			livres = lus
		}
	}
	connus := map[string]bool{}
	for _, l := range livres {
		if l.Format != "" && l.fichier != "" {
			connus[filepath.Clean(l.fichier)] = true
		}
	}
	for _, l := range b.preparerLibres(libres, connus) {
		livres[l.ID] = l
	}
	b.mu.Lock()
	b.livres, b.empreinte, b.verifie = livres, emp, time.Now()
	b.mu.Unlock()
	if avecCalibre {
		log.Printf("lecture : %d livres (Calibre + %d fichiers posés à la main)", len(livres), len(libres))
	} else {
		log.Printf("lecture : %d livres (fichiers du dossier, sans Calibre)", len(livres))
	}
	liste := make([]*Livre, 0, len(livres))
	for _, l := range livres {
		liste = append(liste, l)
	}
	sort.Slice(liste, func(i, j int) bool { return liste[i].Ajoute > liste[j].Ajoute }) // les derniers arrivés d'abord
	go b.prechaufferCouvertures(liste)
}

// lireCalibre copie metadata.db (Calibre peut l'écrire pendant ce temps, et le disque est en lecture seule)
// puis en lit les livres.
func (b *Bibliotheque) lireCalibre(source string) (map[int64]*Livre, error) {
	if err := os.MkdirAll(b.donnees, 0o755); err != nil {
		return nil, err
	}
	copie := filepath.Join(b.donnees, "calibre.db")
	if err := copierFichier(source, copie); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(copie)+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT b.id, COALESCE(b.uuid,''), b.title, b.path, b.has_cover, COALESCE(b.pubdate,''), COALESCE(b.timestamp,''),
		COALESCE(b.series_index, 1),
		COALESCE((SELECT s.name FROM books_series_link l JOIN series s ON s.id = l.series WHERE l.book = b.id), ''),
		COALESCE((SELECT group_concat(a.name, '|') FROM books_authors_link l JOIN authors a ON a.id = l.author WHERE l.book = b.id), ''),
		COALESCE((SELECT group_concat(t.name, '|') FROM books_tags_link l JOIN tags t ON t.id = l.tag WHERE l.book = b.id), ''),
		COALESCE((SELECT p.name FROM books_publishers_link l JOIN publishers p ON p.id = l.publisher WHERE l.book = b.id), ''),
		COALESCE((SELECT c.text FROM comments c WHERE c.book = b.id), ''),
		COALESCE((SELECT group_concat(d.format || ':' || d.name, '|') FROM data d WHERE d.book = b.id), '')
		FROM books b`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	livres := map[int64]*Livre{}
	for rows.Next() {
		var (
			id                                                          int64
			uuid, titre, chemin, pub, ajout, serie, auteurs, tags, edit string
			resume, formats                                             string
			couv                                                        bool
			index                                                       float64
		)
		if err := rows.Scan(&id, &uuid, &titre, &chemin, &couv, &pub, &ajout, &index, &serie, &auteurs, &tags, &edit, &resume, &formats); err != nil {
			return nil, err
		}
		l := &Livre{ID: id, uuid: uuid, Editeur: edit, Resume: texteSansHTML(resume)}
		if l.uuid == "" {
			l.uuid = "calibre-" + strconv.FormatInt(id, 10)
		}
		dossier := filepath.Join(b.dossier, filepath.FromSlash(chemin))
		if couv {
			l.couverture = filepath.Join(dossier, "cover.jpg")
		}
		l.Format, l.fichier = choisirFormat(dossier, formats)
		if st, err := os.Stat(l.fichier); err == nil {
			l.modifie = st.ModTime().Unix()
		} else if l.fichier != "" {
			l.Format = "" // annoncé par Calibre mais absent du disque
		}
		if t, err := time.Parse("2006-01-02 15:04:05.999999-07:00", ajout); err == nil {
			l.Ajoute = t.Unix()
		}
		lu := lireTitreLivre(titre)
		l.Titre, l.Serie, l.Tome, l.Annee = lu.titre, lu.serie, lu.tome, lu.annee
		if serie != "" { // Calibre a la série : elle l'emporte sur ce qu'on lit dans le titre
			l.Serie, l.Tome = serie, index
		}
		if l.Serie == "" {
			l.Serie = l.Titre
		}
		if len(pub) >= 4 {
			if a, err := strconv.Atoi(pub[:4]); err == nil && a > 1800 {
				l.Annee = a
			}
		}
		for _, a := range strings.Split(auteurs, "|") {
			if a = strings.TrimSpace(a); a != "" && !auteurInconnu(a) {
				l.Auteurs = append(l.Auteurs, a)
			}
		}
		if len(l.Auteurs) == 0 {
			l.Auteurs = lu.auteurs
		}
		if l.Auteurs == nil {
			l.Auteurs = []string{}
		}
		l.Genre = genreLivre(splitNonVide(tags), titre+" "+l.fichier+" "+b.indice(l), edit, l.Format)
		l.CleSerie = cleSerie(l.Serie)
		livres[id] = l
	}
	return livres, rows.Err()
}

// choisirFormat : le fichier à lire parmi les formats du livre (les BD d'abord).
func choisirFormat(dossier, formats string) (string, string) {
	dispo := map[string]string{}
	for _, f := range strings.Split(formats, "|") {
		if i := strings.IndexByte(f, ':'); i > 0 {
			dispo[strings.ToUpper(f[:i])] = f[i+1:]
		}
	}
	for _, f := range []string{"CBZ", "CBR", "PDF", "EPUB"} {
		if nom, ok := dispo[f]; ok {
			return f, filepath.Join(dossier, nom+"."+strings.ToLower(f))
		}
	}
	for f, nom := range dispo { // MOBI, AZW3… : connus mais pas encore lisibles
		return f, filepath.Join(dossier, nom+"."+strings.ToLower(f))
	}
	return "", ""
}

// indice : noms des dossiers rangés dans une archive CBZ (souvent « … [Manga FR] »), gardés en mémoire.
func (b *Bibliotheque) indice(l *Livre) string {
	if l.Format != "CBZ" || l.fichier == "" {
		return ""
	}
	cle := fmt.Sprint(l.fichier, "|", l.modifie)
	b.mu.RLock()
	v, ok := b.indices[cle]
	b.mu.RUnlock()
	if ok {
		return v
	}
	z, err := zip.OpenReader(l.fichier)
	if err == nil {
		vus := map[string]bool{}
		var morceaux []string
		for _, f := range z.File {
			if d := filepath.Dir(f.Name); d != "." && !vus[d] && len(morceaux) < 5 {
				vus[d] = true
				morceaux = append(morceaux, d)
			}
		}
		z.Close()
		v = strings.Join(morceaux, " ")
	}
	b.mu.Lock()
	b.indices[cle] = v
	b.mu.Unlock()
	return v
}

// ---------- lecture des titres ----------

type titreLu struct {
	titre, serie string
	tome         float64
	annee        int
	auteurs      []string
}

var (
	reCrochetsLivre = regexp.MustCompile(`\[[^\]]*\]`)
	reParenthLivre  = regexp.MustCompile(`\(([^()]*)\)`)
	reTome          = regexp.MustCompile(`(?i)(?:^|[\s._-])(?:t|tome|vol\.?|volume|v|#|n°)\s?0*(\d{1,4}(?:[.,]\d)?)(?:$|[\s._:-])`)
	reNumeroFin     = regexp.MustCompile(`[\s_-]0*(\d{1,3})$`)
	reEspacesLivre  = regexp.MustCompile(`\s+`)
)

// reEditionSerie : les mots d'édition qui ne changent pas la série (« Dreamland Remaster » = « Dreamland »).
var reEditionSerie = regexp.MustCompile(`(?i)[\s:-]+(?:remaster(?:ed|isé|ise)?|deluxe|perfect edition|édition originale|edition originale|nouvelle [ée]dition|[ée]dition collector)$`)

// lireTitreLivre : « Deadpool Samurai T01 (Kasama-Uesugi) (2022) [Digital-1200] (PapriKa+) »
// → série « Deadpool Samurai », tome 1, 2022, auteurs Kasama et Uesugi.
func lireTitreLivre(brut string) titreLu {
	var r titreLu
	s := reCrochetsLivre.ReplaceAllString(brut, " ")
	// Parenthèses : l'année, et avant elle les auteurs ; après l'année = l'équipe qui a numérisé.
	groupes := reParenthLivre.FindAllStringSubmatchIndex(s, -1)
	posAnnee := -1
	for _, g := range groupes {
		contenu := strings.TrimSpace(s[g[2]:g[3]])
		if len(contenu) == 4 && estNombre(contenu) {
			if a, _ := strconv.Atoi(contenu); a > 1800 && a < 2200 {
				r.annee, posAnnee = a, g[0]
				break
			}
		}
	}
	if posAnnee >= 0 {
		for _, g := range groupes {
			if g[0] >= posAnnee {
				break
			}
			contenu := strings.TrimSpace(s[g[2]:g[3]])
			if contenu != "" && !strings.ContainsAny(contenu, "0123456789") {
				for _, a := range regexp.MustCompile(`\s*[-&,/]\s*`).Split(contenu, -1) {
					if a = strings.TrimSpace(a); a != "" {
						r.auteurs = append(r.auteurs, a)
					}
				}
			}
		}
	}
	s = reParenthLivre.ReplaceAllString(s, " ")
	s = strings.TrimSpace(reEspacesLivre.ReplaceAllString(strings.ReplaceAll(s, "_", " "), " "))
	r.titre = strings.Trim(s, " -:.")
	if m := reTome.FindStringSubmatchIndex(s); m != nil {
		r.tome, _ = strconv.ParseFloat(strings.Replace(s[m[2]:m[3]], ",", ".", 1), 64)
		r.serie = strings.Trim(s[:m[0]], " -:.")
		if r.serie == "" { // « Tome 3 - Titre » : pas de série lisible
			r.tome = 0
		}
	} else if m := reNumeroFin.FindStringSubmatchIndex(s); m != nil && m[0] > 0 {
		r.tome, _ = strconv.ParseFloat(s[m[2]:m[3]], 64)
		r.serie = strings.Trim(s[:m[0]], " -:.")
	}
	if x := reEditionSerie.ReplaceAllString(r.serie, ""); x != "" {
		r.serie = x
	}
	return r
}

func estNombre(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func auteurInconnu(a string) bool {
	switch strings.ToLower(a) {
	case "inconnu(e)", "inconnu", "unknown", "anonyme", "anonymous":
		return true
	}
	return false
}

// genreLivre : manga, webtoon, comics, bd ou livre, d'après les étiquettes de Calibre, puis le titre
// et les noms des fichiers, l'éditeur, et enfin le format.
func genreLivre(tags []string, texte, editeur, format string) string {
	for _, t := range tags {
		t = strings.ToLower(t)
		switch {
		case strings.Contains(t, "manga"):
			return "manga"
		case strings.Contains(t, "webtoon"), strings.Contains(t, "manhwa"), strings.Contains(t, "webcomic"):
			return "webtoon"
		case strings.Contains(t, "comic"):
			return "comics"
		case t == "bd", strings.Contains(t, "bande dessinée"), strings.Contains(t, "bande-dessinée"):
			return "bd"
		case strings.Contains(t, "roman"), strings.Contains(t, "novel"), t == "livre":
			return "livre"
		}
	}
	texte = strings.ToLower(texte)
	switch {
	case strings.Contains(texte, "webtoon"), strings.Contains(texte, "manhwa"):
		return "webtoon"
	case strings.Contains(texte, "manga"):
		return "manga"
	}
	e := strings.ToLower(editeur)
	for _, c := range []string{"marvel", "dc comics", "image comics", "urban comics", "panini comics", "dark horse", "comics"} {
		if strings.Contains(e, c) {
			return "comics"
		}
	}
	switch format {
	case "CBZ", "CBR", "PDF":
		return "bd"
	}
	return "livre"
}

// cleSerie : identifiant de la série pour les adresses (« deadpool-samurai »).
func cleSerie(serie string) string {
	var sb strings.Builder
	tiret := false
	for _, c := range strings.ToLower(sansAccents(serie)) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			sb.WriteRune(c)
			tiret = false
		} else if !tiret && sb.Len() > 0 {
			sb.WriteByte('-')
			tiret = true
		}
	}
	return strings.Trim(sb.String(), "-")
}

func sansAccents(s string) string {
	r := strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i",
		"ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c", "œ", "oe", "æ", "ae",
		"À", "a", "Â", "a", "É", "e", "È", "e", "Ê", "e", "Î", "i", "Ô", "o", "Ù", "u", "Û", "u", "Ç", "c")
	return r.Replace(s)
}

var reBalises = regexp.MustCompile(`<[^>]*>`)

// texteSansHTML : le résumé de Calibre est en HTML ; l'appli veut du texte.
func texteSansHTML(s string) string {
	s = strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<br />", "\n", "</p>", "\n\n").Replace(s)
	s = reBalises.ReplaceAllString(s, "")
	s = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&rsquo;", "’").Replace(s)
	lignes := strings.Split(s, "\n")
	for i := range lignes {
		lignes[i] = strings.TrimSpace(reEspacesLivre.ReplaceAllString(lignes[i], " "))
	}
	return strings.TrimSpace(regexp.MustCompile(`\n{3,}`).ReplaceAllString(strings.Join(lignes, "\n"), "\n\n"))
}

func splitNonVide(s string) []string {
	var l []string
	for _, x := range strings.Split(s, "|") {
		if x = strings.TrimSpace(x); x != "" {
			l = append(l, x)
		}
	}
	return l
}

func copierFichier(source, dest string) error {
	e, err := os.Open(source)
	if err != nil {
		return err
	}
	defer e.Close()
	tmp := dest + ".tmp"
	s, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(s, e); err != nil {
		s.Close()
		os.Remove(tmp)
		return err
	}
	if err := s.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// ---------- accès ----------

// tous : les livres lisibles, triés par série puis tome.
func (b *Bibliotheque) tous() []*Livre {
	b.actualiser(false)
	b.mu.RLock()
	defer b.mu.RUnlock()
	l := make([]*Livre, 0, len(b.livres))
	for _, x := range b.livres {
		if x.lisible() {
			l = append(l, x)
		}
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].CleSerie != l[j].CleSerie {
			return l[i].CleSerie < l[j].CleSerie
		}
		if l[i].Tome != l[j].Tome {
			return l[i].Tome < l[j].Tome
		}
		return l[i].Titre < l[j].Titre
	})
	return l
}

func (b *Bibliotheque) livre(id int64) *Livre {
	b.actualiser(false)
	b.mu.RLock()
	defer b.mu.RUnlock()
	if l := b.livres[id]; l != nil && l.lisible() {
		return l
	}
	return nil
}
