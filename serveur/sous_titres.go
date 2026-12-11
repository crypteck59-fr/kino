package main

// Les sous-titres ajoutés à la main (0.10.0) : un fichier .srt, .vtt ou .ass envoyé depuis l'appli pour un film ou un épisode
// qui n'en a pas (ou pas dans la bonne langue).
//   - Rangés dans <données>/sous-titres/<id>.<ext>, jamais à côté des films (la médiathèque est souvent en lecture seule).
//   - Remis en UTF-8 à l'arrivée : beaucoup de .srt français sont encore en Windows-1252 (« Ã© » à la place de « é » sinon).
//   - Trouvés aussi tout seuls : les fichiers posés à côté de la vidéo, au même nom (« Film.srt », « Film.fr.srt », « Film.forced.fr.srt »).
//   - Les applis les reçoivent avec la fiche du fichier (/api/fichiers/{id} : « sous_titres_externes ») et les ajoutent au lecteur.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const schemaSousTitres = `
CREATE TABLE IF NOT EXISTS sous_titres(
	id INTEGER PRIMARY KEY,
	fichier_id INTEGER NOT NULL,
	nom TEXT NOT NULL,
	langue TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL,           -- srt, vtt ou ass
	ajoute_le INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sous_titres_fichier ON sous_titres(fichier_id);
`

const tailleMaxSousTitres = 5 << 20

// SousTitreExterne : ce que voient les applis.
type SousTitreExterne struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Langue string `json:"langue,omitempty"`
	Format string `json:"format"`
	Source string `json:"source"` // « ajout » (envoyé depuis l'appli) ou « dossier » (à côté de la vidéo)
	URL    string `json:"url"`
}

var extensionsSousTitres = map[string]string{".srt": "srt", ".vtt": "vtt", ".ass": "ass", ".ssa": "ass"}

func (a *App) dossierSousTitres() string {
	return filepath.Join(a.cfg.dossierDonnees, "sous-titres")
}

// langueDesMots : « fr », « french », « vf », « en »… dans un nom de fichier → code court.
func langueDesMots(mots []string) (langue string, force, sdh bool) {
	for _, m := range mots {
		switch m {
		case "fr", "fre", "fra", "french", "francais", "français", "vf", "vff", "vfq", "vostfr":
			langue = "fr"
		case "en", "eng", "english", "anglais", "vo":
			if langue == "" {
				langue = "en"
			}
		case "forced", "force", "forces", "forcé", "forcés":
			force = true
		case "sdh", "cc", "hi":
			sdh = true
		default:
			if n, ok := langues[m]; ok && n != "" && langue == "" {
				langue = m
			}
		}
	}
	return
}

func nomSousTitreExterne(langue string, force, sdh bool, suffixe string) string {
	nom := nomLangue(langue)
	if nom == "" {
		nom = "Sous-titres"
	}
	switch {
	case force:
		nom += " · Forcés"
	case sdh:
		nom += " · Complets SDH"
	}
	return nom + suffixe
}

// aCoteDe : les fichiers de sous-titres posés à côté de la vidéo, au même nom.
func (a *App) aCoteDe(fichier int64) []string {
	var racine, rel string
	if a.db.QueryRow(`SELECT racine, chemin FROM fichiers WHERE id=?`, fichier).Scan(&racine, &rel) != nil {
		return nil
	}
	video, ok := a.cheminComplet(racine, rel)
	if !ok || estISO(video) {
		return nil
	}
	dossier, base := filepath.Dir(video), strings.ToLower(strings.TrimSuffix(filepath.Base(video), filepath.Ext(video)))
	entrees, err := os.ReadDir(dossier)
	if err != nil {
		return nil
	}
	var l []string
	for _, e := range entrees {
		n := strings.ToLower(e.Name())
		if e.IsDir() || extensionsSousTitres[filepath.Ext(n)] == "" {
			continue
		}
		sans := strings.TrimSuffix(n, filepath.Ext(n))
		if sans == base || strings.HasPrefix(sans, base+".") || strings.HasPrefix(sans, base+"_") || strings.HasPrefix(sans, base+" ") {
			l = append(l, filepath.Join(dossier, e.Name()))
		}
	}
	sort.Strings(l)
	return l
}

// sousTitresDe : les sous-titres en plus d'un fichier (ajoutés, puis posés à côté).
func (a *App) sousTitresDe(fichier int64) []SousTitreExterne {
	l := []SousTitreExterne{}
	if rows, err := a.db.Query(`SELECT id, nom, langue, format FROM sous_titres WHERE fichier_id=? ORDER BY id`, fichier); err == nil {
		for rows.Next() {
			var s SousTitreExterne
			var id int64
			rows.Scan(&id, &s.Nom, &s.Langue, &s.Format)
			s.ID, s.Source = "a"+strconv.FormatInt(id, 10), "ajout"
			s.URL = "/api/sous-titres/" + s.ID
			l = append(l, s)
		}
		rows.Close()
	}
	for i, chemin := range a.aCoteDe(fichier) {
		ext := filepath.Ext(chemin)
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(chemin), ext))
		mots := strings.FieldsFunc(base, func(r rune) bool { return r == '.' || r == '_' || r == ' ' || r == '-' })
		langue, force, sdh := langueDesMots(mots)
		id := fmt.Sprintf("d%d-%d", fichier, i)
		l = append(l, SousTitreExterne{ID: id, Nom: nomSousTitreExterne(langue, force, sdh, " (fichier à côté)"), Langue: langue,
			Format: extensionsSousTitres[strings.ToLower(ext)], Source: "dossier", URL: "/api/sous-titres/" + id})
	}
	return l
}

// enUTF8 : remet un fichier de sous-titres en UTF-8 (sans BOM, fins de ligne Unix). Windows-1252 si ce n'est pas de l'UTF-8.
func enUTF8(b []byte) []byte {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || b[0] == 0xFE && b[1] == 0xFF) {
		b = utf16VersUTF8(b)
	} else if !utf8.Valid(b) {
		var o bytes.Buffer
		for _, c := range b {
			if c >= 0x80 && c <= 0x9F {
				o.WriteRune(cp1252[c-0x80])
			} else {
				o.WriteRune(rune(c))
			}
		}
		b = o.Bytes()
	}
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

// les caractères 0x80 à 0x9F de Windows-1252 (le reste est comme Latin-1)
var cp1252 = [32]rune{'€', '\u0081', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '\u008d', 'Ž', '\u008f',
	'\u0090', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '\u009d', 'ž', 'Ÿ'}

func utf16VersUTF8(b []byte) []byte {
	gros := b[0] == 0xFE
	b = b[2:]
	var o bytes.Buffer
	for i := 0; i+1 < len(b); i += 2 {
		u := rune(b[i]) | rune(b[i+1])<<8
		if gros {
			u = rune(b[i])<<8 | rune(b[i+1])
		}
		if u >= 0xD800 && u < 0xDC00 && i+3 < len(b) { // paire de substitution
			v := rune(b[i+2]) | rune(b[i+3])<<8
			if gros {
				v = rune(b[i+2])<<8 | rune(b[i+3])
			}
			u = 0x10000 + (u-0xD800)<<10 + (v - 0xDC00)
			i += 2
		}
		o.WriteRune(u)
	}
	return o.Bytes()
}

// formatSousTitres : srt, vtt ou ass d'après le contenu ; "" si ce n'en est pas.
func formatSousTitres(b []byte) string {
	debut := strings.TrimSpace(string(b[:min(len(b), 4000)]))
	switch {
	case strings.HasPrefix(debut, "WEBVTT"):
		return "vtt"
	case strings.Contains(debut, "[Script Info]") || strings.Contains(debut, "[V4+ Styles]") || strings.Contains(debut, "[V4 Styles]"):
		return "ass"
	case strings.Contains(debut, "-->"):
		return "srt"
	}
	return ""
}

// POST /api/fichiers/{id}/sous-titres?langue=fr&nom=… (le fichier dans le corps)
func (a *App) apiAjouterSousTitres(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	if a.estEnfant(profilDe(r)) {
		erreur(w, 403, "Demande à un adulte d’ajouter les sous-titres.")
		return
	}
	var existe int
	if a.db.QueryRow(`SELECT COUNT(*) FROM fichiers WHERE id=?`, id).Scan(&existe); existe == 0 {
		erreur(w, 404, "fichier inconnu")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, tailleMaxSousTitres+1))
	if err != nil || len(b) == 0 {
		erreur(w, 400, "fichier vide")
		return
	}
	if len(b) > tailleMaxSousTitres {
		erreur(w, 400, "Fichier trop gros pour des sous-titres (5 Mo au plus).")
		return
	}
	b = enUTF8(b)
	format := formatSousTitres(b)
	if format == "" {
		erreur(w, 400, "Ce fichier n’a pas l’air d’être des sous-titres (formats acceptés : .srt, .vtt, .ass).")
		return
	}
	langue := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("langue")))
	if len(langue) > 8 {
		langue = ""
	}
	nom := strings.TrimSpace(r.URL.Query().Get("nom"))
	if nom == "" {
		nom = nomSousTitreExterne(langue, false, false, " (ajoutés)")
	}
	if len([]rune(nom)) > 60 {
		nom = string([]rune(nom)[:60])
	}
	res, err := a.db.Exec(`INSERT INTO sous_titres(fichier_id, nom, langue, format, ajoute_le) VALUES(?,?,?,?,?)`, id, nom, langue, format, time.Now().Unix())
	if err != nil {
		erreur(w, 500, err.Error())
		return
	}
	sid, _ := res.LastInsertId()
	os.MkdirAll(a.dossierSousTitres(), 0o755)
	if err := os.WriteFile(filepath.Join(a.dossierSousTitres(), fmt.Sprintf("%d.%s", sid, format)), b, 0o644); err != nil {
		a.db.Exec(`DELETE FROM sous_titres WHERE id=?`, sid)
		erreur(w, 500, "Impossible d’enregistrer le fichier : "+err.Error())
		return
	}
	a.menageSousTitres()
	repondre(w, 200, a.sousTitresDe(id))
}

// GET /api/fichiers/{id}/sous-titres
func (a *App) apiListeSousTitres(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	repondre(w, 200, a.sousTitresDe(id))
}

// fichierDuSousTitre : le fichier vidéo d'un sous-titre (« a12 » ou « d34-0 »).
func (a *App) fichierDuSousTitre(sid string) (int64, bool) {
	switch {
	case strings.HasPrefix(sid, "a"):
		n, err := strconv.ParseInt(sid[1:], 10, 64)
		if err != nil {
			return 0, false
		}
		var f int64
		return f, a.db.QueryRow(`SELECT fichier_id FROM sous_titres WHERE id=?`, n).Scan(&f) == nil
	case strings.HasPrefix(sid, "d"):
		f, _, ok := strings.Cut(sid[1:], "-")
		n, err := strconv.ParseInt(f, 10, 64)
		return n, ok && err == nil
	}
	return 0, false
}

var typesSousTitres = map[string]string{"srt": "application/x-subrip; charset=utf-8", "vtt": "text/vtt; charset=utf-8", "ass": "text/x-ssa; charset=utf-8"}

// GET /api/sous-titres/{id} : le fichier, en UTF-8.
func (a *App) apiSousTitre(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	fichier, ok := a.fichierDuSousTitre(sid)
	if !ok || !a.fichierVisible(profilDe(r), fichier) {
		erreur(w, 404, "introuvable")
		return
	}
	var b []byte
	var format string
	if strings.HasPrefix(sid, "a") {
		a.db.QueryRow(`SELECT format FROM sous_titres WHERE id=?`, sid[1:]).Scan(&format)
		b, _ = os.ReadFile(filepath.Join(a.dossierSousTitres(), sid[1:]+"."+format))
	} else {
		_, n, _ := strings.Cut(sid[1:], "-")
		i, _ := strconv.Atoi(n)
		if l := a.aCoteDe(fichier); i >= 0 && i < len(l) {
			if st, err := os.Stat(l[i]); err == nil && st.Size() <= tailleMaxSousTitres {
				b, _ = os.ReadFile(l[i])
				format = extensionsSousTitres[strings.ToLower(filepath.Ext(l[i]))]
			}
		}
	}
	if len(b) == 0 {
		erreur(w, 404, "introuvable")
		return
	}
	b = enUTF8(b)
	// Lecture convertie à la télé : le flux repart de « debut », les temps des sous-titres aussi.
	if d, err := strconv.ParseFloat(r.URL.Query().Get("decalage"), 64); err == nil && d > 0 {
		b = decalerSousTitres(b, format, time.Duration(d*float64(time.Second)))
	}
	w.Header().Set("Content-Type", typesSousTitres[format])
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

var (
	tempsSRT = regexp.MustCompile(`(?:(\d+):)?(\d{1,2}):(\d{2})[,.](\d{3})`) // 00:01:02,345 (srt) ou 01:02.345 (vtt)
	tempsASS = regexp.MustCompile(`(\d+):(\d{2}):(\d{2})\.(\d{2})`)          // 0:01:02.34 (ass)
)

// decalerSousTitres : retire « d » à tous les temps (ceux qui tombent avant le début restent à zéro, donc invisibles).
func decalerSousTitres(b []byte, format string, d time.Duration) []byte {
	lignes := strings.Split(string(b), "\n")
	for i, l := range lignes {
		switch {
		case format == "ass" && strings.HasPrefix(l, "Dialogue:"):
			lignes[i] = tempsASS.ReplaceAllStringFunc(l, func(t string) string {
				m := tempsASS.FindStringSubmatch(t)
				v := max(0, duree(m[1], m[2], m[3], m[4]+"0")-d)
				return fmt.Sprintf("%d:%02d:%02d.%02d", int(v.Hours()), int(v.Minutes())%60, int(v.Seconds())%60, v.Milliseconds()%1000/10)
			})
		case format != "ass" && strings.Contains(l, "-->"):
			lignes[i] = tempsSRT.ReplaceAllStringFunc(l, func(t string) string {
				m := tempsSRT.FindStringSubmatch(t)
				v := max(0, duree(m[1], m[2], m[3], m[4])-d)
				sep := ","
				if format == "vtt" {
					sep = "."
				}
				return fmt.Sprintf("%02d:%02d:%02d%s%03d", int(v.Hours()), int(v.Minutes())%60, int(v.Seconds())%60, sep, v.Milliseconds()%1000)
			})
		}
	}
	return []byte(strings.Join(lignes, "\n"))
}

func duree(h, m, s, ms string) time.Duration {
	n := func(x string) time.Duration { v, _ := strconv.Atoi(x); return time.Duration(v) }
	return n(h)*time.Hour + n(m)*time.Minute + n(s)*time.Second + n(ms)*time.Millisecond
}

// DELETE /api/sous-titres/{id} (seulement ceux ajoutés depuis l'appli)
func (a *App) apiRetirerSousTitre(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	if !strings.HasPrefix(sid, "a") {
		erreur(w, 400, "Ces sous-titres sont un fichier à côté du film : retire-le du dossier.")
		return
	}
	if a.estEnfant(profilDe(r)) {
		erreur(w, 403, "Demande à un adulte.")
		return
	}
	fichier, ok := a.fichierDuSousTitre(sid)
	if !ok {
		erreur(w, 404, "introuvable")
		return
	}
	a.db.Exec(`DELETE FROM sous_titres WHERE id=?`, sid[1:])
	a.menageSousTitres()
	repondre(w, 200, a.sousTitresDe(fichier))
}

// menageSousTitres : retire les fichiers qui n'ont plus de ligne (sous-titres retirés, films partis).
func (a *App) menageSousTitres() {
	a.db.Exec(`DELETE FROM sous_titres WHERE fichier_id NOT IN (SELECT id FROM fichiers)`)
	gardes := map[string]bool{}
	if rows, err := a.db.Query(`SELECT id, format FROM sous_titres`); err == nil {
		for rows.Next() {
			var id int64
			var f string
			rows.Scan(&id, &f)
			gardes[fmt.Sprintf("%d.%s", id, f)] = true
		}
		rows.Close()
	}
	entrees, _ := os.ReadDir(a.dossierSousTitres())
	for _, e := range entrees {
		if !gardes[e.Name()] {
			os.Remove(filepath.Join(a.dossierSousTitres(), e.Name()))
		}
	}
}
