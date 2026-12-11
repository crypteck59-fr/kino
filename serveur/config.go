package main

// Réglages : DATA_DIR/config.json (créé au premier lancement), quelques variables d'environnement par-dessus.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
	// Nom montré aux applis quand elles cherchent les serveurs de la maison (vide = « Kino de <ordinateur> »).
	Nom      string   `json:"nom,omitempty"`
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
	// Mot de passe de la page des réglages (haché, jamais en clair).
	AdminMdp string `json:"admin_mdp,omitempty"`
	// Accès par internet (voir internet.go) : port de la porte internet (sur 127.0.0.1, vide = fermée)
	// et adresse publique HTTPS donnée aux applis (ex. https://kino.la-veillee.fr).
	PortInternet    string `json:"port_internet,omitempty"`
	AdresseInternet string `json:"adresse_internet,omitempty"`

	dossierDonnees string
	// Valeurs remplacées par une variable d'environnement : celle du fichier et celle de l'environnement.
	depuisFichier, depuisEnv map[string]string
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
		// Premier démarrage : aucun dossier, l'assistant de la page /reglages s'en charge.
		c.Racines = []Racine{}
		b, _ := json.MarshalIndent(c, "", "  ")
		_ = os.WriteFile(chemin, b, 0o600)
	default:
		return nil, err
	}
	// Les variables d'environnement l'emportent (pratique pour Docker) ; on retient d'où vient chaque valeur.
	c.depuisFichier, c.depuisEnv = map[string]string{}, map[string]string{}
	for _, e := range []struct {
		cle, variable string
		champ         *string
	}{{"tmdb", "TMDB_CLE", &c.TMDBCle}, {"cle", "LECTEUR_CLE", &c.Cle}, {"seerr_url", "SEERR_URL", &c.SeerrURL},
		{"seerr_cle", "SEERR_CLE", &c.SeerrCle}, {"port", "PORT", &c.Port}} {
		if v := os.Getenv(e.variable); v != "" {
			c.depuisFichier[e.cle], c.depuisEnv[e.cle] = *e.champ, v
			*e.champ = v
		}
	}
	c.dossierDonnees = dossier
	// Les outils livrés avec Kino (dossier « outils » à côté du serveur) passent avant ceux du système.
	if c.FFprobe == "ffprobe" {
		if p := outilFourni("ffprobe"); p != "" {
			c.FFprobe = p
		}
	}
	if c.FFmpeg == "ffmpeg" {
		if p := outilFourni("ffmpeg"); p != "" {
			c.FFmpeg = p
		}
	}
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

// outilFourni : outils/<nom>(.exe) à côté du serveur, s'il existe.
func outilFourni(nom string) string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), "outils", nom)
	if runtime.GOOS == "windows" {
		p += ".exe"
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

func (c *Config) racine(nom string) *Racine {
	for i := range c.Racines {
		if c.Racines[i].Nom == nom {
			return &c.Racines[i]
		}
	}
	return nil
}
