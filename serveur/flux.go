package main

// Lecture par le serveur : le fichier tel quel (avec reprise à n'importe quel endroit),
// ou, pour un ISO Blu-ray, le film recopié à la volée sans conversion (« remux ») pour les
// lecteurs qui ne savent pas ouvrir un ISO (la télé).

import (
	"context"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

func (a *App) apiFlux(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		http.Error(w, "identifiant invalide", 400)
		return
	}
	chemin, err := a.fichierLocal(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(chemin)
	if err != nil {
		http.Error(w, "fichier illisible", 500)
		return
	}
	defer f.Close()
	defer debutLecture()()
	st, err := f.Stat()
	if err != nil {
		http.Error(w, "fichier illisible", 500)
		return
	}
	// ServeContent gère les « Range » : la lecture peut sauter n'importe où dans le film.
	http.ServeContent(w, r, filepath.Base(chemin), st.ModTime(), f)
}

// Nombre de remux en même temps (chacun lit le disque, sans charger le processeur).
var placesRemux = make(chan struct{}, 4)

func (a *App) apiRemux(w http.ResponseWriter, r *http.Request) {
	id, ok := idDe(r, "id")
	if !ok {
		http.Error(w, "identifiant invalide", 400)
		return
	}
	chemin, err := a.fichierLocal(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	select {
	case placesRemux <- struct{}{}:
		defer func() { <-placesRemux }()
		defer debutLecture()()
	default:
		http.Error(w, "trop de lectures en même temps", 503)
		return
	}
	q := r.URL.Query()
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if debut, err := strconv.ParseFloat(q.Get("debut"), 64); err == nil && debut > 0 {
		args = append(args, "-ss", strconv.FormatFloat(debut, 'f', 3, 64))
	}
	if estISO(chemin) {
		// Sans « playlist », libbluray choisit le titre le plus long : le film principal.
		if p, err := strconv.Atoi(q.Get("playlist")); err == nil && p >= 0 {
			args = append(args, "-playlist", strconv.Itoa(p))
		}
	}
	args = append(args, "-i", entreeFFmpeg(chemin),
		"-map", "0:v:0", "-map", "0:a?", "-map", "0:s?", "-c", "copy")
	// ?son=ac3 (télé reliée en optique) : le son devient du Dolby Digital 5.1, que le câble optique
	// transporte ; l'image reste recopiée telle quelle (peu de calcul : seulement le son).
	if q.Get("son") == "ac3" {
		args = append(args, "-c:a", "ac3", "-b:a", "640k")
		// les pistes déjà en Dolby Digital sont gardées telles quelles
		var brut sql.NullString
		a.db.QueryRow(`SELECT analyse FROM fichiers WHERE id=?`, id).Scan(&brut)
		if an := analyseDe(brut); an != nil {
			for i, p := range an.Audios {
				if p.Codec == "ac3" {
					args = append(args, "-c:a:"+strconv.Itoa(i), "copy")
				}
			}
		}
	}
	args = append(args, "-f", "matroska", "-live", "1", "pipe:1")
	ctx, fin := context.WithCancel(r.Context())
	defer fin()
	cmd := exec.CommandContext(ctx, a.cfg.FFmpeg, args...)
	cacher(cmd)
	sortie, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var erreurs tampon
	cmd.Stderr = &erreurs
	if err := cmd.Start(); err != nil {
		http.Error(w, "FFmpeg introuvable", 500)
		return
	}
	w.Header().Set("Content-Type", "video/x-matroska")
	w.Header().Set("Cache-Control", "no-store")
	n, _ := io.Copy(w, sortie)
	fin()
	cmd.Wait()
	if n == 0 && erreurs.String() != "" {
		log.Printf("remux de %s : %s", chemin, erreurs.String())
	}
}

// tampon : garde les 4 derniers Ko d'erreurs de FFmpeg.
type tampon struct {
	mu sync.Mutex
	b  []byte
}

func (t *tampon) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}

func (t *tampon) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}
