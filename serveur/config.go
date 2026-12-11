package main

// Réglages : DATA_DIR/config.json (créé au premier lancement), quelques variables d'environnement par-dessus.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Racine : un dossier de la médiathèque.
type Racine struct {
	Nom     string `json:"nom"`     // nom court et unique, ex. « Films »
	Type    string `json:"type"`    // « films » ou « series »
	Dossier string `json:"dossier"` // chemin vu par le serveur, ex. /media/DD Média/Films
	// Adresse du même dossier pour les applis (lecture directe), ex. smb://192.168.1.23/DD Média/Films.
	Partage string `json:"partage"`
	// Catégorie à part dans l'appli (ex. « mangas ») ; vide = Films ou Séries selon le type.
	Categorie string `json:"categorie,omitempty"`
}

type Config struct {
	Port     string   `json:"port"`
	Racines  []Racine `json:"racines"`
	TMDBCle  string   `json:"tmdb_cle"` // clé API v3 ou jeton v4 de themoviedb.org
	Cle      string   `json:"cle"`      // clé partagée demandée aux applis (vide = aucune)
	FFprobe  string   `json:"ffprobe"`
	FFmpeg   string   `json:"ffmpeg"`
	Langue   string   `json:"langue"`    // langue des fiches TMDB
	ScanAuto int      `json:"scan_auto"` // minutes entre deux scans (0 = jamais)
	// Jellyseerr / Overseerr : bouton « Demander » pour ce qui n'est pas sur le NAS (vide = pas de bouton).
	SeerrURL string `json:"seerr_url,omitempty"` // ex. http://192.168.1.23:5055
	SeerrCle string `json:"seerr_cle,omitempty"` // clé API (Réglages → Général de Jellyseerr)
	// Bibliothèque Calibre des BD et mangas (vide = un dossier « Livres » à côté des films, s'il existe).
	Livres string `json:"livres,omitempty"`

	dossierDonnees string
}

func chargerConfig() (*Config, error) {
	dossier := os.Getenv("DATA_DIR")
	if dossier == "" {
		dossier = "donnees"
	}
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		return nil, err
	}
	c := &Config{Port: "8097", FFprobe: "ffprobe", FFmpeg: "ffmpeg", Langue: "fr-FR", ScanAuto: 60}
	chemin := filepath.Join(dossier, "config.json")
	b, err := os.ReadFile(chemin)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, c); err != nil {
			return nil, fmt.Errorf("%s illisible : %w", chemin, err)
		}
	case os.IsNotExist(err):
		c.Racines = []Racine{
			{Nom: "Films", Type: "films", Dossier: "/media/Films", Partage: ""},
			{Nom: "Séries", Type: "series", Dossier: "/media/Séries", Partage: ""},
		}
		b, _ := json.MarshalIndent(c, "", "  ")
		_ = os.WriteFile(chemin, b, 0o600)
		fmt.Println("config.json créé dans", dossier, ": indiquez-y les dossiers des films et des séries.")
	default:
		return nil, err
	}
	// Les variables d'environnement l'emportent (pratique pour Docker).
	if v := os.Getenv("TMDB_CLE"); v != "" {
		c.TMDBCle = v
	}
	if v := os.Getenv("LECTEUR_CLE"); v != "" {
		c.Cle = v
	}
	if v := os.Getenv("SEERR_URL"); v != "" {
		c.SeerrURL = v
	}
	if v := os.Getenv("SEERR_CLE"); v != "" {
		c.SeerrCle = v
	}
	if v := os.Getenv("PORT"); v != "" {
		c.Port = v
	}
	c.dossierDonnees = dossier
	vus := map[string]bool{}
	for i := range c.Racines {
		r := &c.Racines[i]
		if r.Type != "films" && r.Type != "series" {
			return nil, fmt.Errorf("racine %q : type %q inconnu (films ou series)", r.Nom, r.Type)
		}
		if vus[r.Nom] {
			return nil, fmt.Errorf("deux racines s'appellent %q", r.Nom)
		}
		vus[r.Nom] = true
		r.Partage = strings.TrimRight(r.Partage, "/\\")
	}
	return c, nil
}

func (c *Config) racine(nom string) *Racine {
	for i := range c.Racines {
		if c.Racines[i].Nom == nom {
			return &c.Racines[i]
		}
	}
	return nil
}
