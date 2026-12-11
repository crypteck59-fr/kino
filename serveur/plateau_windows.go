//go:build windows && serveurpc

package main

// Kino Serveur pour Windows : le serveur tourne sans fenêtre, avec une icône près de l'horloge.
// Fabriqué avec : go build -tags serveurpc -ldflags "-H windowsgui -s -w"
// Données : %LOCALAPPDATA%\Kino Serveur\donnees (config.json, base, images, journal kino.log).
// Outils (FFmpeg, mutool) : dossier « outils » à côté de l'exe, posé par l'installateur.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/systray"
)

//go:embed icone.ico
var iconePlateau []byte

func init() { plateau = lancerPlateau }

func dossierKinoServeur() string {
	d, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Kino Serveur")
}

func lancerPlateau() {
	if os.Getenv("DATA_DIR") == "" {
		os.Setenv("DATA_DIR", filepath.Join(dossierKinoServeur(), "donnees"))
	}
	donnees := os.Getenv("DATA_DIR")
	os.MkdirAll(donnees, 0o755)
	// Pas de console : le journal va dans un fichier (l'ancien est gardé à côté quand il grossit).
	journal := filepath.Join(donnees, "kino.log")
	if st, err := os.Stat(journal); err == nil && st.Size() > 5<<20 {
		os.Rename(journal, journal+".ancien")
	}
	if f, err := os.OpenFile(journal, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(f)
		os.Stdout, os.Stderr = f, f
	}

	port := portConfigure(donnees)
	// Déjà lancé (double-clic sur le raccourci) : on ouvre seulement les réglages.
	if kinoRepond(port) {
		ouvrirNavigateur("http://localhost:" + port + "/reglages")
		return
	}
	if l, err := net.Listen("tcp", ":"+port); err != nil {
		boiteMessage("Kino Serveur", fmt.Sprintf("Le port %s est déjà utilisé par un autre programme.\n\nFerme-le, ou change le port de Kino dans %s (réglage « port »).", port, filepath.Join(donnees, "config.json")))
		return
	} else {
		l.Close()
	}
	avantSortie = func() {
		systray.Quit()
		time.Sleep(300 * time.Millisecond)
	}
	systray.Run(func() { plateauPret(port) }, func() {})
}

// portConfigure : le port du fichier de réglages (ou de la variable PORT), 8097 sinon.
func portConfigure(donnees string) string {
	if v := os.Getenv("PORT"); v != "" {
		return v
	}
	var c struct {
		Port string `json:"port"`
	}
	if b, err := os.ReadFile(filepath.Join(donnees, "config.json")); err == nil && json.Unmarshal(b, &c) == nil && c.Port != "" {
		return c.Port
	}
	return "8097"
}

func kinoRepond(port string) bool {
	cl := http.Client{Timeout: 800 * time.Millisecond}
	r, err := cl.Get("http://127.0.0.1:" + port + "/api/reglages/etat")
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

func ouvrirNavigateur(adresse string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", adresse)
	cacher(cmd)
	cmd.Start()
}

// cheminPlayer : l'appli Kino Player installée pour cet utilisateur (installateur « Kino »).
func cheminPlayer() string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(d, "Programs", "Kino", "kino.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func plateauPret(port string) {
	systray.SetIcon(iconePlateau)
	systray.SetTitle("Kino Serveur")
	systray.SetTooltip("Kino Serveur : démarrage…")
	reglages := "http://localhost:" + port + "/reglages"
	mReglages := systray.AddMenuItem("Ouvrir les réglages", "Dossiers, affiches, mot de passe")
	mPlayer := systray.AddMenuItem("Ouvrir Kino Player", "Regarder sur ce PC")
	if cheminPlayer() == "" {
		mPlayer.Hide()
	}
	systray.AddSeparator()
	mRedemarrer := systray.AddMenuItem("Redémarrer", "Relancer Kino Serveur")
	mQuitter := systray.AddMenuItem("Quitter Kino Serveur", "Les applis ne pourront plus rien lire")
	systray.SetOnTapped(func() { ouvrirNavigateur(reglages) })

	// Le serveur lui-même ; s'il s'arrête sans relance (Quitter), l'icône s'en va.
	go func() {
		servir()
		systray.Quit()
	}()
	// Premier démarrage : la page de l'assistant s'ouvre toute seule. Ensuite, l'info-bulle donne les chiffres.
	go func() {
		for i := 0; i < 100 && !kinoRepond(port); i++ {
			time.Sleep(200 * time.Millisecond)
		}
		if a := appCourante.Load(); a != nil && a.assistant() {
			ouvrirNavigateur(reglages)
		}
		for {
			if a := appCourante.Load(); a != nil {
				if a.assistant() {
					systray.SetTooltip("Kino Serveur : à régler (clic pour ouvrir)")
				} else {
					systray.SetTooltip(fmt.Sprintf("Kino Serveur : %d films · %d séries", a.compter(`SELECT COUNT(*) FROM films`), a.compter(`SELECT COUNT(*) FROM series`)))
				}
			}
			time.Sleep(time.Minute)
		}
	}()
	go func() {
		for {
			select {
			case <-mReglages.ClickedCh:
				ouvrirNavigateur(reglages)
			case <-mPlayer.ClickedCh:
				if p := cheminPlayer(); p != "" {
					exec.Command(p).Start()
				}
			case <-mRedemarrer.ClickedCh:
				if a := appCourante.Load(); a != nil {
					a.relancer.Store(true)
					a.arreter()
				}
			case <-mQuitter.ClickedCh:
				if a := appCourante.Load(); a != nil {
					a.arreter()
				} else {
					systray.Quit()
				}
			}
		}
	}()
}

// boiteMessage : une fenêtre d'information Windows (il n'y a pas de console pour écrire).
func boiteMessage(titre, texte string) {
	t, _ := syscall.UTF16PtrFromString(titre)
	m, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(texte, "\n", "\r\n"))
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}
