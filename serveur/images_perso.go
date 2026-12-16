package main

// Images personnelles des sagas et univers : une image envoyée depuis l'appli devient l'affiche ou le fond du groupe.
// Rangées dans <données>/images/perso/perso-<genre>-<id>-<a|f>-<horodatage>.<ext> ; on les sert par /api/image/<taille>/<nom>,
// comme les images de TMDB (même nom pour toutes les tailles), donc le choix se range dans images_choisies comme les autres.

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const tailleMaxImagePerso = 16 << 20

var nonAlphanum = regexp.MustCompile(`[^a-z0-9]+`)

func (a *App) dossierImagesPerso() string { return filepath.Join(a.cfg.dossierDonnees, "images", "perso") }

func estImagePerso(nom string) bool { return strings.HasPrefix(nom, "perso-") }

// prefixePerso : « perso-saga-10-a- » (affiche) / « perso-univers-mcu-f- » (fond).
func prefixePerso(genre, id, typ string) string {
	id = strings.Trim(nonAlphanum.ReplaceAllString(strings.ToLower(id), "-"), "-")
	if len(id) > 30 {
		id = id[:30]
	}
	return "perso-" + genre + "-" + id + "-" + typ[:1] + "-"
}

// imagesPerso : les images déjà envoyées pour ce groupe et ce type, les plus récentes d'abord.
func (a *App) imagesPerso(genre, id, typ string) []string {
	l, _ := filepath.Glob(filepath.Join(a.dossierImagesPerso(), prefixePerso(genre, id, typ)+"*"))
	noms := []string{}
	for _, f := range l {
		if n := filepath.Base(f); reImage.MatchString(n) {
			noms = append(noms, n)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(noms)))
	return noms
}

// POST /api/{sagas|univers}/{id}/image/perso?type=affiche|fond : l'image dans le corps ; elle devient l'image choisie.
func (a *App) apiImagePersoGroupe(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, typ := r.PathValue("id"), r.URL.Query().Get("type")
		if id == "" || (typ != "affiche" && typ != "fond") {
			erreur(w, 400, "il faut ?type=affiche ou ?type=fond")
			return
		}
		donnees, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, tailleMaxImagePerso))
		if err != nil {
			erreur(w, 400, "image trop lourde (16 Mo au plus)")
			return
		}
		ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}[http.DetectContentType(donnees)]
		if ext == "" {
			erreur(w, 400, "ce n'est pas une image (JPEG, PNG ou WebP)")
			return
		}
		if err := os.MkdirAll(a.dossierImagesPerso(), 0o755); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		nom := fmt.Sprintf("%s%d.%s", prefixePerso(genre, id, typ), time.Now().UnixMilli(), ext)
		if !reImage.MatchString(nom) {
			erreur(w, 400, "identifiant invalide")
			return
		}
		if err := os.WriteFile(filepath.Join(a.dossierImagesPerso(), nom), donnees, 0o644); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		// on garde les 6 dernières de ce groupe (pour pouvoir revenir à une ancienne), on efface les plus vieilles
		if l := a.imagesPerso(genre, id, typ); len(l) > 6 {
			for _, n := range l[6:] {
				os.Remove(filepath.Join(a.dossierImagesPerso(), n))
			}
		}
		cle := genre + ":" + id
		a.db.Exec(`INSERT OR IGNORE INTO images_choisies(cle) VALUES(?)`, cle)
		if _, err := a.db.Exec(`UPDATE images_choisies SET `+typ+`=? WHERE cle=?`, nom, cle); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, map[string]string{"message": "image enregistrée", "chemin": nom})
	}
}
