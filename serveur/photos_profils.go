package main

// Photos des profils : une image envoyée depuis l'appli (ou la page des réglages) devient l'avatar du profil.
// Rangées dans <données>/photos/<profil>-<horodatage>.<ext> ; l'avatar vaut alors « /api/photos/<fichier> ».
// Un avatar peut aussi être une affiche de la bibliothèque (« /api/image/w342/… »), un émoji, ou vide (initiale).

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const tailleMaxPhoto = 8 << 20

var nomPhoto = regexp.MustCompile(`^\d+-\d+\.(jpg|png|webp|gif)$`)

func (a *App) dossierPhotos() string { return filepath.Join(a.cfg.dossierDonnees, "photos") }

// avatarValide : ce qu'on accepte comme avatar par l'API (pas d'adresse vers un autre site).
func avatarValide(v string) bool {
	if strings.HasPrefix(v, "/api/image/") || strings.HasPrefix(v, "/api/photos/") {
		return !strings.Contains(v, "..") && len(v) < 200
	}
	return !strings.HasPrefix(v, "/") && !strings.Contains(v, "://") && len([]rune(v)) <= 8
}

// enregistrerPhoto : lit l'image envoyée, la range et la met en avatar (l'ancienne photo est effacée).
func (a *App) enregistrerPhoto(id int64, r *http.Request) (string, error) {
	donnees, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, tailleMaxPhoto))
	if err != nil {
		return "", fmt.Errorf("image trop lourde (8 Mo au plus)")
	}
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif"}[http.DetectContentType(donnees)]
	if ext == "" {
		return "", fmt.Errorf("ce n'est pas une image (JPEG, PNG, WebP ou GIF)")
	}
	if err := os.MkdirAll(a.dossierPhotos(), 0o755); err != nil {
		return "", err
	}
	nom := fmt.Sprintf("%d-%d.%s", id, time.Now().UnixMilli(), ext)
	if err := os.WriteFile(filepath.Join(a.dossierPhotos(), nom), donnees, 0o644); err != nil {
		return "", err
	}
	a.oublierPhotos(id, nom)
	avatar := "/api/photos/" + nom
	a.db.Exec(`UPDATE profils SET avatar=? WHERE id=?`, avatar, id)
	return avatar, nil
}

// oublierPhotos : efface les photos du profil, sauf « garder ».
func (a *App) oublierPhotos(id int64, garder string) {
	l, _ := filepath.Glob(filepath.Join(a.dossierPhotos(), fmt.Sprintf("%d-*", id)))
	for _, f := range l {
		if filepath.Base(f) != garder {
			os.Remove(f)
		}
	}
}

// POST /api/profils/{id}/photo?pin=… : l'image dans le corps (depuis l'appli).
func (a *App) apiPhotoProfil(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		erreur(w, 400, "identifiant invalide")
		return
	}
	bon, err := a.verifierProfil(id, r.URL.Query().Get("pin"))
	if err != nil {
		erreur(w, 404, "profil inconnu")
		return
	}
	if !bon {
		erreur(w, 403, "code incorrect")
		return
	}
	avatar, err := a.enregistrerPhoto(id, r)
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	repondre(w, 200, map[string]string{"avatar": avatar})
}

// PUT /api/reglages/profils/{id}/photo : la même chose depuis la page des réglages (pratique pour les profils de la télé).
func (a *App) apiReglagesPhotoProfil(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	id, ok := idDe(r, "id")
	var n int
	if a.db.QueryRow(`SELECT COUNT(*) FROM profils WHERE id=?`, id).Scan(&n); !ok || n == 0 {
		erreur(w, 404, "profil inconnu")
		return
	}
	avatar, err := a.enregistrerPhoto(id, r)
	if err != nil {
		erreur(w, 400, err.Error())
		return
	}
	repondre(w, 200, map[string]string{"avatar": avatar})
}

// GET /api/photos/{nom}
func (a *App) apiPhoto(w http.ResponseWriter, r *http.Request) {
	nom := r.PathValue("nom")
	if !nomPhoto.MatchString(nom) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(a.dossierPhotos(), nom))
}
