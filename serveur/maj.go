package main

// Mises à jour.
//
// 1. Le serveur lui-même : quand on remplace le binaire (copie puis mv), il le remarque et s'arrête
//    à un moment calme (aucun film lu par le serveur) ; Docker (« restart: unless-stopped ») le relance
//    aussitôt avec la nouvelle version. Plus besoin de « sudo docker restart ».
// 2. Les applis : DATA_DIR/maj/maj.json décrit la dernière version de chaque appli, les fichiers sont
//    à côté. GET /api/maj le donne aux applis, GET /api/maj/fichier/{nom} sert l'installateur ou l'APK.
//    {"windows": {"version": "0.4.1", "fichier": "Installer Kino 0.4.1.exe"},
//     "android": {"version": "0.4.1", "fichier": "Kino TV 0.4.1.apk"}}

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Lectures en cours par le serveur (flux, remux) : on ne redémarre pas au milieu d'un film.
// Un lecteur (la télé) lit le film par petits morceaux : on retient aussi l'heure du dernier morceau.
var (
	lecturesEnCours atomic.Int64
	derniereLecture atomic.Int64 // horodatage Unix
)

func debutLecture() func() {
	lecturesEnCours.Add(1)
	derniereLecture.Store(time.Now().Unix())
	return func() {
		lecturesEnCours.Add(-1)
		derniereLecture.Store(time.Now().Unix())
	}
}

func (a *App) surveillerBinaire() {
	chemin, err := os.Executable()
	if err != nil {
		return
	}
	depart, err := os.Stat(chemin)
	if err != nil {
		return
	}
	for range time.Tick(30 * time.Second) {
		st, err := os.Stat(chemin)
		if err != nil || (st.ModTime().Equal(depart.ModTime()) && st.Size() == depart.Size()) {
			continue
		}
		if lecturesEnCours.Load() > 0 || time.Since(time.Unix(derniereLecture.Load(), 0)) < 3*time.Minute {
			continue // on attend la fin des films en cours
		}
		log.Printf("nouvelle version du serveur déposée : redémarrage")
		a.relancer.Store(true)
		a.arreter()
		return
	}
}

func (a *App) dossierMaj() string { return filepath.Join(a.cfg.dossierDonnees, "maj") }

func (a *App) apiMaj(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile(filepath.Join(a.dossierMaj(), "maj.json"))
	if err != nil {
		repondre(w, 200, map[string]any{})
		return
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		repondre(w, 200, map[string]any{})
		return
	}
	repondre(w, 200, v)
}

func (a *App) apiMajFichier(w http.ResponseWriter, r *http.Request) {
	nom := r.PathValue("nom")
	if nom == "" || strings.ContainsAny(nom, `/\`) || strings.HasPrefix(nom, ".") || nom == "maj.json" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+nom+`"`)
	http.ServeFile(w, r, filepath.Join(a.dossierMaj(), nom))
}
