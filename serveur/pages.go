package main

// Pages des BD : ouverture des archives (CBZ = zip, CBR = rar, PDF par mutool), forme de chaque page,
// miniatures et couvertures réduites (gardées dans DATA_DIR/lecture).

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nwaples/rardecode/v2"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Pages : ce qu'il faut savoir d'un livre ouvert.
type Pages struct {
	noms    []string  // pages dans l'ordre (nom dans l'archive)
	formes  []float64 // largeur / hauteur de chaque page (0 = inconnue)
	zip     bool      // pages lues directement dans le zip
	dossier string    // sinon : dossier où les pages sont extraites (CBR) ou dessinées (PDF)
	pdf     bool
}

var (
	pagesCache   = map[string]*Pages{} // par fichier + date
	pagesOrdre   []string
	pagesVerrou  sync.Mutex
	ouverture    sync.Mutex               // une seule archive ouverte (extraite) à la fois : mémoire limitée
	reductions   = make(chan struct{}, 2) // réductions d'images en même temps
	extImages    = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif", ".bmp": "image/bmp"}
	errPasDePage = errors.New("page introuvable")
)

func (b *Bibliotheque) pages(l *Livre) (*Pages, error) {
	cle := fmt.Sprint(l.fichier, "|", l.modifie)
	pagesVerrou.Lock()
	if p := pagesCache[cle]; p != nil {
		pagesVerrou.Unlock()
		return p, nil
	}
	pagesVerrou.Unlock()

	ouverture.Lock()
	defer ouverture.Unlock()
	pagesVerrou.Lock()
	if p := pagesCache[cle]; p != nil { // ouvert pendant qu'on attendait
		pagesVerrou.Unlock()
		return p, nil
	}
	pagesVerrou.Unlock()

	var p *Pages
	var err error
	switch {
	case l.Format == "PDF":
		p, err = b.ouvrirPDF(l)
	case estZip(l.fichier): // beaucoup de .cbr sont en fait des zip
		p, err = ouvrirZip(l.fichier)
	case l.Format == "CBR":
		p, err = b.ouvrirRar(l)
	default:
		err = fmt.Errorf("format %s pas encore lisible", l.Format)
	}
	if err != nil {
		return nil, err
	}
	if len(p.noms) == 0 {
		return nil, errors.New("aucune image dans ce fichier")
	}
	pagesVerrou.Lock()
	pagesCache[cle] = p
	pagesOrdre = append(pagesOrdre, cle)
	if len(pagesOrdre) > 30 {
		delete(pagesCache, pagesOrdre[0])
		pagesOrdre = pagesOrdre[1:]
	}
	pagesVerrou.Unlock()
	return p, nil
}

func estZip(chemin string) bool {
	f, err := os.Open(chemin)
	if err != nil {
		return false
	}
	defer f.Close()
	var tete [4]byte
	_, err = io.ReadFull(f, tete[:])
	return err == nil && bytes.Equal(tete[:], []byte("PK\x03\x04"))
}

func estImage(nom string) bool {
	base := path.Base(nom)
	if strings.HasPrefix(base, ".") || strings.Contains(nom, "__MACOSX") {
		return false
	}
	_, ok := extImages[strings.ToLower(path.Ext(nom))]
	return ok
}

func ouvrirZip(chemin string) (*Pages, error) {
	z, err := zip.OpenReader(chemin)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	p := &Pages{zip: true}
	fichiers := map[string]*zip.File{}
	for _, f := range z.File {
		if !f.FileInfo().IsDir() && estImage(f.Name) {
			p.noms = append(p.noms, f.Name)
			fichiers[f.Name] = f
		}
	}
	trierNaturel(p.noms)
	for _, n := range p.noms {
		forme := 0.0
		if r, err := fichiers[n].Open(); err == nil {
			if c, _, err := image.DecodeConfig(r); err == nil && c.Height > 0 {
				forme = float64(c.Width) / float64(c.Height)
			}
			r.Close()
		}
		p.formes = append(p.formes, forme)
	}
	return p, nil
}

// ouvrirRar : un rar ne se lit que du début à la fin ; on extrait donc ses images une fois
// dans DATA_DIR/lecture/extraits (place limitée, les plus anciens partent d'abord).
func (b *Bibliotheque) ouvrirRar(l *Livre) (*Pages, error) {
	dossier := b.dossierExtrait(l)
	if p := lireIndexExtrait(dossier); p != nil {
		return p, nil
	}
	os.RemoveAll(dossier)
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		return nil, err
	}
	r, err := rardecode.OpenReader(l.fichier)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	p := &Pages{dossier: dossier}
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		nom := strings.ReplaceAll(h.Name, "\\", "/")
		if h.IsDir || !estImage(nom) {
			continue
		}
		f, err := os.Create(filepath.Join(dossier, nomExtrait(nom)))
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(f, io.LimitReader(r, 200<<20))
		f.Close()
		if err != nil {
			return nil, err
		}
		p.noms = append(p.noms, nom)
	}
	trierNaturel(p.noms)
	for _, n := range p.noms {
		p.formes = append(p.formes, formeFichier(filepath.Join(dossier, nomExtrait(n))))
	}
	ecrireIndexExtrait(p)
	b.nettoyerExtraits()
	return p, nil
}

// ouvrirPDF : le nombre et la forme des pages viennent de « mutool pages » ; elles sont dessinées à la demande.
func (b *Bibliotheque) ouvrirPDF(l *Livre) (*Pages, error) {
	outil := mutool()
	if outil == "" {
		return nil, errors.New("lecture des PDF impossible : mutool (paquet mupdf-tools) n'est pas installé")
	}
	dossier := b.dossierExtrait(l)
	if p := lireIndexExtrait(dossier); p != nil {
		return p, nil
	}
	sortie, err := exec.Command(outil, "pages", l.fichier).Output()
	if err != nil {
		return nil, fmt.Errorf("mutool : %w", err)
	}
	os.MkdirAll(dossier, 0o755)
	p := &Pages{dossier: dossier, pdf: true}
	reBoite := regexp.MustCompile(`<page pagenum="(\d+)">\s*<MediaBox l="([-\d.]+)" b="([-\d.]+)" r="([-\d.]+)" t="([-\d.]+)"`)
	for _, m := range reBoite.FindAllStringSubmatch(string(sortie), -1) {
		var v [4]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(m[i+2], 64)
		}
		forme := 0.0
		if h := v[3] - v[1]; h > 0 {
			forme = (v[2] - v[0]) / h
		}
		p.noms = append(p.noms, m[1])
		p.formes = append(p.formes, forme)
	}
	ecrireIndexExtrait(p)
	b.nettoyerExtraits()
	return p, nil
}

var (
	mutoolChemin  string
	mutoolUneFois sync.Once
)

func mutool() string {
	mutoolUneFois.Do(func() {
		if v := os.Getenv("MUTOOL"); v != "" {
			mutoolChemin = v
		} else if p := outilFourni("mutool"); p != "" {
			mutoolChemin = p
		} else if c, err := exec.LookPath("mutool"); err == nil {
			mutoolChemin = c
		}
	})
	return mutoolChemin
}

func (b *Bibliotheque) dossierExtrait(l *Livre) string {
	h := sha1.Sum([]byte(fmt.Sprint(l.fichier, "|", l.modifie)))
	return filepath.Join(b.donnees, "extraits", strconv.FormatInt(l.ID, 10)+"-"+hex.EncodeToString(h[:6]))
}

func nomExtrait(nom string) string {
	h := sha1.Sum([]byte(nom))
	return hex.EncodeToString(h[:10]) + strings.ToLower(path.Ext(nom))
}

type indexExtrait struct {
	Noms   []string  `json:"noms"`
	Formes []float64 `json:"formes"`
	PDF    bool      `json:"pdf"`
}

func lireIndexExtrait(dossier string) *Pages {
	b, err := os.ReadFile(filepath.Join(dossier, "index.json"))
	if err != nil {
		return nil
	}
	var i indexExtrait
	if json.Unmarshal(b, &i) != nil || len(i.Noms) == 0 {
		return nil
	}
	now := time.Now()
	os.Chtimes(dossier, now, now) // servi récemment : à garder
	return &Pages{noms: i.Noms, formes: i.Formes, dossier: dossier, pdf: i.PDF}
}

func ecrireIndexExtrait(p *Pages) {
	b, _ := json.Marshal(indexExtrait{Noms: p.noms, Formes: p.formes, PDF: p.pdf})
	os.WriteFile(filepath.Join(p.dossier, "index.json"), b, 0o644)
}

// nettoyerExtraits : au-delà de 3 Go d'extraits, les livres ouverts le moins récemment partent.
func (b *Bibliotheque) nettoyerExtraits() {
	racine := filepath.Join(b.donnees, "extraits")
	entrees, _ := os.ReadDir(racine)
	type dossier struct {
		chemin string
		taille int64
		date   time.Time
	}
	var l []dossier
	var total int64
	for _, e := range entrees {
		d := dossier{chemin: filepath.Join(racine, e.Name())}
		if st, err := e.Info(); err == nil {
			d.date = st.ModTime()
		}
		filepath.WalkDir(d.chemin, func(_ string, f os.DirEntry, _ error) error {
			if f != nil && !f.IsDir() {
				if st, err := f.Info(); err == nil {
					d.taille += st.Size()
				}
			}
			return nil
		})
		total += d.taille
		l = append(l, d)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].date.Before(l[j].date) })
	for _, d := range l {
		if total <= 3<<30 {
			break
		}
		os.RemoveAll(d.chemin)
		total -= d.taille
	}
}

func formeFichier(chemin string) float64 {
	f, err := os.Open(chemin)
	if err != nil {
		return 0
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil || c.Height == 0 {
		return 0
	}
	return float64(c.Width) / float64(c.Height)
}

// ---------- lire une page ----------

// ouvrirPage : le contenu de la page n (à partir de 0), son type et sa taille (-1 = inconnue).
func (b *Bibliotheque) ouvrirPage(l *Livre, p *Pages, n int) (io.ReadCloser, string, int64, error) {
	if n < 0 || n >= len(p.noms) {
		return nil, "", 0, errPasDePage
	}
	nom := p.noms[n]
	switch {
	case p.zip:
		z, err := zip.OpenReader(l.fichier)
		if err != nil {
			return nil, "", 0, err
		}
		for _, f := range z.File {
			if f.Name == nom {
				r, err := f.Open()
				if err != nil {
					z.Close()
					return nil, "", 0, err
				}
				return lecteurEtFermeture{r, func() { r.Close(); z.Close() }}, extImages[strings.ToLower(path.Ext(nom))], int64(f.UncompressedSize64), nil
			}
		}
		z.Close()
		return nil, "", 0, errPasDePage
	case p.pdf:
		chemin, err := b.dessinerPagePDF(l, p, n)
		if err != nil {
			return nil, "", 0, err
		}
		return ouvrirFichierLocal(chemin, "image/jpeg")
	default:
		return ouvrirFichierLocal(filepath.Join(p.dossier, nomExtrait(nom)), extImages[strings.ToLower(path.Ext(nom))])
	}
}

type lecteurEtFermeture struct {
	io.Reader
	fermer func()
}

func (l lecteurEtFermeture) Close() error { l.fermer(); return nil }

func ouvrirFichierLocal(chemin, typ string) (io.ReadCloser, string, int64, error) {
	f, err := os.Open(chemin)
	if err != nil {
		return nil, "", 0, err
	}
	st, _ := f.Stat()
	return f, typ, st.Size(), nil
}

var dessinPDF sync.Mutex

// dessinerPagePDF : la page n en JPEG de 1600 px de large (gardée pour la fois suivante).
func (b *Bibliotheque) dessinerPagePDF(l *Livre, p *Pages, n int) (string, error) {
	sortie := filepath.Join(p.dossier, fmt.Sprintf("%04d.jpg", n+1))
	if _, err := os.Stat(sortie); err == nil {
		return sortie, nil
	}
	dessinPDF.Lock()
	defer dessinPDF.Unlock()
	if _, err := os.Stat(sortie); err == nil {
		return sortie, nil
	}
	png := sortie + ".png"
	defer os.Remove(png)
	if err := exec.Command(mutool(), "draw", "-q", "-w", "1600", "-o", png, l.fichier, strconv.Itoa(n+1)).Run(); err != nil {
		return "", fmt.Errorf("mutool draw : %w", err)
	}
	f, err := os.Open(png)
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return "", err
	}
	return sortie, enregistrerJPEG(sortie, img, 88)
}

// ---------- couvertures ----------

// couvertureReduite : cover.jpg de Calibre, sinon la première page, réduite à la largeur demandée (gardée sur le disque).
func (b *Bibliotheque) couvertureReduite(l *Livre, largeur int) (string, error) {
	return b.reduite(fmt.Sprint("couverture|", l.couverture, "|", l.fichier, "|", l.modifie), largeur, func() (io.ReadCloser, error) {
		if l.couverture != "" {
			if rc, _, _, err := ouvrirFichierLocal(l.couverture, ""); err == nil {
				return rc, nil
			}
		}
		// un CBR pas encore extrait : on ne lit que sa première image (extraire tout le tome prendrait des minutes)
		if l.Format == "CBR" && lireIndexExtrait(b.dossierExtrait(l)) == nil {
			if img, err := premiereImageRar(l.fichier); err == nil {
				return io.NopCloser(bytes.NewReader(img)), nil
			}
		}
		p, err := b.pages(l)
		if err != nil {
			return nil, err
		}
		rc, _, _, err := b.ouvrirPage(l, p, 0)
		return rc, err
	})
}

// premiereImageRar : l'image qui vient en premier (ordre naturel des noms) d'un rar, lue d'un seul passage,
// en ne gardant en mémoire que la meilleure trouvée jusque-là.
func premiereImageRar(fichier string) ([]byte, error) {
	r, err := rardecode.OpenReader(fichier)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var nom string
	var donnees []byte
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if donnees != nil {
				break
			}
			return nil, err
		}
		n := strings.ReplaceAll(h.Name, "\\", "/")
		if h.IsDir || !estImage(n) || (donnees != nil && !avantNaturel(n, nom)) {
			continue
		}
		d, err := io.ReadAll(io.LimitReader(r, 40<<20))
		if err != nil {
			return nil, err
		}
		nom, donnees = n, d
	}
	if donnees == nil {
		return nil, errPasDePage
	}
	return donnees, nil
}

// prechaufferCouvertures : prépare d'avance, une à une, les couvertures (largeur 400, celle de l'appli)
// des livres qui n'en ont pas encore : la bibliothèque s'affiche alors tout de suite.
func (b *Bibliotheque) prechaufferCouvertures(livres []*Livre) {
	if !b.prechauffe.CompareAndSwap(false, true) {
		return
	}
	defer b.prechauffe.Store(false)
	faites := 0
	for _, l := range livres {
		if !l.lisible() {
			continue
		}
		if _, err := b.couvertureReduite(l, 400); err == nil {
			faites++
		}
	}
	log.Printf("lecture : %d couvertures prêtes", faites)
}

// ---------- images réduites ----------

// reduite : l'image (page ou couverture) réduite à la largeur demandée, gardée sur le disque.
func (b *Bibliotheque) reduite(cle string, largeur int, ouvrir func() (io.ReadCloser, error)) (string, error) {
	h := sha1.Sum([]byte(cle))
	chemin := filepath.Join(b.donnees, "reduites", hex.EncodeToString(h[:1]), fmt.Sprintf("%s-%d.jpg", hex.EncodeToString(h[1:12]), largeur))
	if _, err := os.Stat(chemin); err == nil {
		return chemin, nil
	}
	reductions <- struct{}{}
	defer func() { <-reductions }()
	if _, err := os.Stat(chemin); err == nil {
		return chemin, nil
	}
	r, err := ouvrir()
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(io.LimitReader(r, 100<<20))
	r.Close()
	if err != nil {
		return "", err
	}
	t := img.Bounds()
	if t.Dx() > largeur {
		hauteur := t.Dy() * largeur / t.Dx()
		petite := image.NewRGBA(image.Rect(0, 0, largeur, max(1, hauteur)))
		draw.CatmullRom.Scale(petite, petite.Bounds(), img, t, draw.Src, nil)
		img = petite
	}
	os.MkdirAll(filepath.Dir(chemin), 0o755)
	return chemin, enregistrerJPEG(chemin, img, 85)
}

func enregistrerJPEG(chemin string, img image.Image, qualite int) error {
	tmp := chemin + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: qualite}); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, chemin)
}

// ---------- tri naturel : « page2 » avant « page10 » ----------

func trierNaturel(l []string) {
	sort.SliceStable(l, func(i, j int) bool { return avantNaturel(strings.ToLower(l[i]), strings.ToLower(l[j])) })
}

func avantNaturel(a, b string) bool {
	for a != "" && b != "" {
		if chiffre(a[0]) && chiffre(b[0]) {
			na, ra := couperNombre(a)
			nb, rb := couperNombre(b)
			va, _ := strconv.ParseUint(strings.TrimLeft(na, "0")+"0", 10, 64)
			vb, _ := strconv.ParseUint(strings.TrimLeft(nb, "0")+"0", 10, 64)
			if va != vb {
				return va < vb
			}
			a, b = ra, rb
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func chiffre(c byte) bool { return c >= '0' && c <= '9' }

func couperNombre(s string) (string, string) {
	i := 0
	for i < len(s) && i < 18 && chiffre(s[i]) {
		i++
	}
	return s[:i], s[i:]
}
