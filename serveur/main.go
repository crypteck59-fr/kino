package main

// Kino — serveur léger : scan des dossiers, fiches TMDB, profils, reprise de lecture.
// Les applis lisent les films directement sur le NAS ; ce serveur ne fait que le reste.

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "0.11.18"

type App struct {
	dejaIdentifie atomic.Bool // premier passage d'identification fait depuis le démarrage
	cfg           *Config
	db            *sql.DB
	tmdb          *TMDB
	seerr         *seerr
	biblio        *Bibliotheque // BD, mangas, comics (Calibre)
	ecrans        ecrans        // télés où Kino est ouvert (« Lancer sur la télé »)

	sessions       sessionsAdmin // connexions à la page des réglages
	reglagesVerrou sync.Mutex
	relancer       atomic.Bool // redémarrer après l'arrêt (réglages changés, nouvelle version)
	arreter        func()

	scanVerrou       sync.Mutex
	etat             sync.Mutex
	dernierBilan     *Bilan
	reveilAnalyse    chan struct{}
	reveilGeneriques chan struct{} // générique trouvé tout seul (generique_auto.go)
}

// plateau : l'icône près de l'horloge (Kino Serveur pour Windows) ; nil dans les autres versions.
// avantSortie : ce qu'elle doit faire juste avant que le processus s'arrête (retirer l'icône).
var (
	plateau     func()
	avantSortie func()
	appCourante atomic.Pointer[App]
)

func main() {
	if plateau != nil {
		plateau()
		return
	}
	servir()
}

// servir : le serveur complet ; ne revient qu'une fois arrêté (et relance Kino si besoin).
func servir() {
	log.SetFlags(log.Ldate | log.Ltime)
	cfg, err := chargerConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := ouvrirBase(cfg.dossierDonnees)
	if err != nil {
		log.Fatal(err)
	}
	a := &App{cfg: cfg, db: db, tmdb: nouveauTMDB(cfg.TMDBCle, cfg.Langue), seerr: nouveauSeerr(cfg), reveilAnalyse: make(chan struct{}, 1), reveilGeneriques: make(chan struct{}, 1), biblio: nouvelleBibliotheque(cfg)}
	if !a.tmdb.actif() {
		log.Print("pas de clé TMDB : les films auront leur nom de fichier, sans affiche (à régler sur la page /reglages)")
	}

	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()
	a.arreter = arreter
	appCourante.Store(a)

	go a.travailleurAnalyse(ctx, 2)
	go a.travailleurGeneriques(ctx)
	go a.repondreDecouverte(ctx)
	go a.ecouterInternet(ctx)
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
	if a.assistant() {
		log.Printf("premier démarrage : réglages sur %v (/reglages)", adressesLocales(cfg.Port))
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		if avantSortie != nil {
			avantSortie()
		}
		log.Fatal(err)
	}
	db.Close()
	if a.relancer.Load() {
		log.Print("redémarrage de Kino")
		relancerProcessus()
	}
}
