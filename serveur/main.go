package main

// Kino — serveur léger : scan des dossiers, fiches TMDB, profils, reprise de lecture.
// Les applis lisent les films directement sur le NAS ; ce serveur ne fait que le reste.

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "0.7.0"

type App struct {
	dejaIdentifie atomic.Bool // premier passage d'identification fait depuis le démarrage
	cfg           *Config
	db            *sql.DB
	tmdb          *TMDB
	seerr         *seerr
	biblio        *Bibliotheque // BD, mangas, comics (Calibre)

	scanVerrou    sync.Mutex
	etat          sync.Mutex
	dernierBilan  *Bilan
	reveilAnalyse chan struct{}
}

// cacher : rien à faire de spécial pour lancer FFmpeg (gardé pour plus tard : priorité basse…).
func cacher(cmd *exec.Cmd) {}

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	cfg, err := chargerConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := ouvrirBase(cfg.dossierDonnees)
	if err != nil {
		log.Fatal(err)
	}
	a := &App{cfg: cfg, db: db, tmdb: nouveauTMDB(cfg.TMDBCle, cfg.Langue), seerr: nouveauSeerr(cfg), reveilAnalyse: make(chan struct{}, 1), biblio: nouvelleBibliotheque(cfg)}
	if !a.tmdb.actif() {
		log.Print("pas de clé TMDB : les films auront leur nom de fichier, sans affiche (ajoutez tmdb_cle dans config.json)")
	}

	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()

	go a.travailleurAnalyse(ctx, 2)
	go a.surveillerBinaire()
	go func() {
		a.refaireFonds()
		for range time.Tick(30 * time.Minute) { // les titres identifiés depuis
			a.refaireFonds()
		}
	}()
	// Scan au démarrage, puis régulièrement.
	go func() {
		for {
			a.scanner()
			a.biblio.actualiser(true)
			if cfg.ScanAuto <= 0 {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(cfg.ScanAuto) * time.Minute):
			}
		}
	}()

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		fin, annuler := context.WithTimeout(context.Background(), 5*time.Second)
		defer annuler()
		srv.Shutdown(fin)
	}()
	log.Printf("Kino %s écoute sur le port %s (données : %s)", version, cfg.Port, cfg.dossierDonnees)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	db.Close()
}
