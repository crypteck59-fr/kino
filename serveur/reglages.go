package main

// Réglages par le navigateur : http://<serveur>:8097/reglages.
//
// - Premier démarrage (aucun dossier dans config.json) : un assistant guide pas à pas (mot de passe, dossiers, affiches).
// - Ensuite : la même page sert à tout changer, protégée par le mot de passe administrateur.
// Enregistrer réécrit config.json puis redémarre le serveur (Docker le relance ; ailleurs il se relance lui-même).
// Le mot de passe n'est jamais gardé en clair (PBKDF2), et la clé TMDB n'est jamais renvoyée à la page.

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed reglages.html
var pageReglages []byte

const cookieReglages = "kino_reglages"

// Connexion à la page des réglages : un jeton signé (date de fin + signature HMAC). Il survit aux redémarrages
// du serveur, et changer le mot de passe invalide tous les jetons (la signature dépend du mot de passe haché).
type sessionsAdmin struct {
	mu      sync.Mutex
	secret  []byte
	echecs  int
	dernier time.Time
}

func (a *App) secretSessions() []byte {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	if a.sessions.secret != nil {
		return a.sessions.secret
	}
	chemin := filepath.Join(a.cfg.dossierDonnees, "reglages.secret")
	if b, err := os.ReadFile(chemin); err == nil && len(b) >= 32 {
		a.sessions.secret = b
		return b
	}
	b := make([]byte, 32)
	rand.Read(b)
	_ = os.WriteFile(chemin, b, 0o600)
	a.sessions.secret = b
	return b
}

func (a *App) signer(fin int64) string {
	m := hmac.New(sha256.New, a.secretSessions())
	fmt.Fprintf(m, "%d|%s", fin, a.cfg.AdminMdp)
	return hex.EncodeToString(m.Sum(nil))
}

func (a *App) nouveauJeton() string {
	fin := time.Now().Add(7 * 24 * time.Hour).Unix()
	return strconv.FormatInt(fin, 10) + "." + a.signer(fin)
}

func (a *App) jetonValide(j string) bool {
	if a.cfg.AdminMdp == "" {
		return false
	}
	t, sig, ok := strings.Cut(j, ".")
	if !ok {
		return false
	}
	fin, err := strconv.ParseInt(t, 10, 64)
	if err != nil || time.Now().Unix() > fin {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(a.signer(fin)))
}

// ---------- mot de passe ----------

const iterationsMdp = 210000

func hacherMdp(mdp string) string {
	sel := make([]byte, 16)
	rand.Read(sel)
	k, _ := pbkdf2.Key(sha256.New, mdp, sel, iterationsMdp, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iterationsMdp, hex.EncodeToString(sel), hex.EncodeToString(k))
}

func verifierMdp(mdp, stocke string) bool {
	p := strings.Split(stocke, "$")
	if len(p) != 4 || p[0] != "pbkdf2" {
		return false
	}
	n, err1 := strconv.Atoi(p[1])
	sel, err2 := hex.DecodeString(p[2])
	attendu, err3 := hex.DecodeString(p[3])
	if err1 != nil || err2 != nil || err3 != nil || n < 1000 {
		return false
	}
	k, err := pbkdf2.Key(sha256.New, mdp, sel, n, len(attendu))
	return err == nil && subtle.ConstantTimeCompare(k, attendu) == 1
}

// ---------- état ----------

// assistant : rien n'est encore réglé (aucun dossier).
func (a *App) assistant() bool { return len(a.cfg.Racines) == 0 }

func (a *App) connecteReglages(r *http.Request) bool {
	c, err := r.Cookie(cookieReglages)
	return err == nil && a.jetonValide(c.Value)
}

func dansDocker() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// interfaceVirtuelle : cartes réseau de Docker, des VPN (Tailscale, ZeroTier, WireGuard) et des machines virtuelles,
// qu'on ne montre pas : ce ne sont pas des adresses que la télé de la maison peut joindre.
func interfaceVirtuelle(nom string) bool {
	n := strings.ToLower(nom)
	for _, p := range []string{"docker", "br-", "veth", "virbr", "cni", "flannel", "tailscale", "zt", "zerotier", "tun", "tap", "wg", "lxc", "vethernet", "vmware", "virtualbox", "hyper-v", "loopback"} {
		if strings.HasPrefix(n, p) || strings.Contains(n, p) && len(p) > 4 {
			return true
		}
	}
	return false
}

// adressesLocales : les adresses du serveur sur le réseau de la maison (à taper dans les applis si besoin),
// celles en 192.168.… d'abord.
func adressesLocales(port string) []string {
	var l []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || interfaceVirtuelle(i.Name) {
			continue
		}
		adrs, _ := i.Addrs()
		for _, ad := range adrs {
			if ipn, ok := ad.(*net.IPNet); ok && ipn.IP.To4() != nil && ipn.IP.IsPrivate() {
				l = append(l, "http://"+ipn.IP.String()+":"+port)
			}
		}
	}
	sort.SliceStable(l, func(i, j int) bool {
		return strings.Contains(l[i], "//192.168.") && !strings.Contains(l[j], "//192.168.")
	})
	if l == nil {
		l = []string{}
	}
	return l
}

func nomParDefaut() string {
	h, _ := os.Hostname()
	if h == "" || dansDocker() {
		return "Kino"
	}
	return "Kino de " + h
}

func (a *App) nomServeur() string {
	if a.cfg.Nom != "" {
		return a.cfg.Nom
	}
	return nomParDefaut()
}

func (a *App) apiReglagesEtat(w http.ResponseWriter, r *http.Request) {
	repondre(w, 200, map[string]any{
		"assistant": a.assistant(), "mdp_defini": a.cfg.AdminMdp != "", "connecte": a.connecteReglages(r),
		"cle_requise": a.cfg.AdminMdp == "" && a.cfg.Cle != "" && !a.assistant(),
		"nom":         a.nomServeur(), "version": version, "systeme": runtime.GOOS, "docker": dansDocker(),
		"adresses": adressesLocales(a.cfg.Port),
	})
}

func (a *App) poserSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieReglages, Value: a.nouveauJeton(), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: 7 * 24 * 3600})
}

func (a *App) apiReglagesConnexion(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Mdp string `json:"mdp"`
	}
	if lireCorps(r, &c) != nil || a.cfg.AdminMdp == "" {
		erreur(w, 400, "demande illisible")
		return
	}
	// Ralentir les essais en série : 1 s par échec récent, jusqu'à 10 s.
	a.sessions.mu.Lock()
	if time.Since(a.sessions.dernier) > 10*time.Minute {
		a.sessions.echecs = 0
	}
	attente := time.Duration(min(a.sessions.echecs, 10)) * time.Second
	a.sessions.mu.Unlock()
	time.Sleep(attente)
	if !verifierMdp(c.Mdp, a.cfg.AdminMdp) {
		a.sessions.mu.Lock()
		a.sessions.echecs++
		a.sessions.dernier = time.Now()
		a.sessions.mu.Unlock()
		erreur(w, 401, "Mot de passe incorrect.")
		return
	}
	a.sessions.mu.Lock()
	a.sessions.echecs = 0
	a.sessions.mu.Unlock()
	a.poserSession(w)
	repondre(w, 200, map[string]bool{"ok": true})
}

func (a *App) apiReglagesDeconnexion(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieReglages, Value: "", Path: "/", MaxAge: -1})
	repondre(w, 200, map[string]bool{"ok": true})
}

// apiReglagesMdp : créer le mot de passe (premier démarrage, ou serveur déjà réglé à la main qui n'en a pas encore),
// ou le changer (connecté).
func (a *App) apiReglagesMdp(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Mdp string `json:"mdp"`
		Cle string `json:"cle"`
	}
	if lireCorps(r, &c) != nil {
		erreur(w, 400, "demande illisible")
		return
	}
	if len([]rune(c.Mdp)) < 6 {
		erreur(w, 400, "Le mot de passe doit faire au moins 6 caractères.")
		return
	}
	connecte := a.connecteReglages(r)
	if !connecte {
		if a.cfg.AdminMdp != "" {
			erreur(w, 401, "Connecte-toi d'abord.")
			return
		}
		// Serveur déjà en service avec un code pour les applis : ce code prouve qu'on est bien chez soi.
		if !a.assistant() && a.cfg.Cle != "" && subtle.ConstantTimeCompare([]byte(c.Cle), []byte(a.cfg.Cle)) != 1 {
			erreur(w, 401, "Le code des applis est faux.")
			return
		}
	}
	a.reglagesVerrou.Lock()
	a.cfg.AdminMdp = hacherMdp(c.Mdp)
	err := a.cfg.enregistrer()
	a.reglagesVerrou.Unlock()
	if err != nil {
		erreur(w, 500, "Impossible d'enregistrer : "+err.Error())
		return
	}
	a.poserSession(w)
	repondre(w, 200, map[string]bool{"ok": true})
}

// ---------- lire et enregistrer les réglages ----------

type reglagesVus struct {
	Nom      string   `json:"nom"`
	Racines  []Racine `json:"racines"`
	Livres   string   `json:"livres"`
	Langue   string   `json:"langue"`
	ScanAuto int      `json:"scan_auto"`
	Port     string   `json:"port"`
	SeerrURL string   `json:"seerr_url"`
	// Les secrets ne repartent jamais vers la page : seulement s'ils sont remplis.
	TMDBDefinie  bool `json:"tmdb_definie"`
	SeerrDefinie bool `json:"seerr_definie"`
	CleDefinie   bool `json:"cle_definie"`
	// Lus pour l'enregistrement : nil = ne pas toucher, "" = effacer.
	TMDBCle  *string `json:"tmdb_cle,omitempty"`
	SeerrCle *string `json:"seerr_cle,omitempty"`
	Cle      *string `json:"cle,omitempty"`
	// Pour l'affichage.
	LivresAuto string `json:"livres_auto"`
	TMDBActif  bool   `json:"tmdb_actif"`
}

func (a *App) apiReglagesLire(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	c := a.cfg
	racines := slices.Clone(c.Racines)
	if racines == nil {
		racines = []Racine{}
	}
	repondre(w, 200, reglagesVus{Nom: a.nomServeur(), Racines: racines, Livres: c.Livres, Langue: c.Langue, ScanAuto: c.ScanAuto,
		Port: c.Port, SeerrURL: c.SeerrURL, TMDBDefinie: c.TMDBCle != "", SeerrDefinie: c.SeerrCle != "", CleDefinie: c.Cle != "",
		LivresAuto: a.biblio.dossier, TMDBActif: a.tmdb.actif()})
}

// partageDe : l'adresse réseau d'un dossier pour les applis, quand le serveur le voit par le réseau
// (\\nas\partage\Films → smb://nas/partage/Films). Un dossier du disque du serveur reste lu par le serveur.
func partageDe(dossier string) string {
	d := strings.ReplaceAll(dossier, "/", `\`)
	if !strings.HasPrefix(d, `\\`) || strings.HasPrefix(d, `\\?\`) {
		return ""
	}
	return "smb://" + strings.Trim(strings.ReplaceAll(d[2:], `\`, "/"), "/")
}

func (a *App) apiReglagesEnregistrer(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	var v reglagesVus
	if lireCorps(r, &v) != nil {
		erreur(w, 400, "demande illisible")
		return
	}
	// Vérifications, avec des messages compréhensibles.
	vus := map[string]bool{}
	racines := []Racine{}
	for _, rc := range v.Racines {
		rc.Nom, rc.Dossier, rc.Partage, rc.Categorie = strings.TrimSpace(rc.Nom), strings.TrimSpace(rc.Dossier), strings.TrimSpace(rc.Partage), strings.TrimSpace(rc.Categorie)
		if rc.Dossier == "" {
			continue
		}
		if rc.Nom == "" {
			rc.Nom = filepath.Base(rc.Dossier)
		}
		if rc.Type != "films" && rc.Type != "series" {
			erreur(w, 400, fmt.Sprintf("« %s » : choisis Films ou Séries.", rc.Nom))
			return
		}
		if vus[strings.ToLower(rc.Nom)] {
			erreur(w, 400, fmt.Sprintf("Deux dossiers s'appellent « %s » : donne-leur des noms différents.", rc.Nom))
			return
		}
		vus[strings.ToLower(rc.Nom)] = true
		if st, err := os.Stat(rc.Dossier); err != nil || !st.IsDir() {
			erreur(w, 400, fmt.Sprintf("Le dossier « %s » est introuvable ou illisible depuis le serveur.", rc.Dossier))
			return
		}
		if rc.Partage == "" {
			rc.Partage = partageDe(rc.Dossier)
		}
		rc.Partage = strings.TrimRight(rc.Partage, `/\`)
		racines = append(racines, rc)
	}
	if len(racines) == 0 {
		erreur(w, 400, "Choisis au moins un dossier de films ou de séries.")
		return
	}
	livres := strings.TrimSpace(v.Livres)
	if livres != "" {
		if st, err := os.Stat(livres); err != nil || !st.IsDir() {
			erreur(w, 400, fmt.Sprintf("Le dossier des livres « %s » est introuvable.", livres))
			return
		}
	}
	port := strings.TrimSpace(v.Port)
	if port == "" {
		port = "8097"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1024 || n > 65535 {
		erreur(w, 400, "Le port doit être un nombre entre 1024 et 65535.")
		return
	}
	if v.ScanAuto < 0 || v.ScanAuto > 24*60 {
		erreur(w, 400, "Le tri automatique se règle entre 0 (jamais) et 1440 minutes.")
		return
	}

	a.reglagesVerrou.Lock()
	c := a.cfg
	ancienPort := c.Port
	c.Nom = strings.TrimSpace(v.Nom)
	if c.Nom == nomParDefaut() {
		c.Nom = ""
	}
	c.Racines, c.Livres, c.Port, c.ScanAuto = racines, livres, port, v.ScanAuto
	if l := strings.TrimSpace(v.Langue); l != "" {
		c.Langue = l
	}
	c.SeerrURL = strings.TrimRight(strings.TrimSpace(v.SeerrURL), "/")
	if v.TMDBCle != nil {
		c.TMDBCle = strings.TrimSpace(*v.TMDBCle)
	}
	if v.SeerrCle != nil {
		c.SeerrCle = strings.TrimSpace(*v.SeerrCle)
	}
	if v.Cle != nil {
		c.Cle = strings.TrimSpace(*v.Cle)
	}
	err := c.enregistrer()
	a.reglagesVerrou.Unlock()
	if err != nil {
		erreur(w, 500, "Impossible d'enregistrer : "+err.Error())
		return
	}
	repondre(w, 200, map[string]any{"ok": true, "port": port, "port_change": port != ancienPort})
	go a.redemarrer("réglages enregistrés")
}

// enregistrer réécrit config.json (fichier temporaire puis renommage : jamais de fichier à moitié écrit).
// Une valeur venue d'une variable d'environnement (Docker) n'y est pas recopiée : le fichier garde la sienne.
func (c *Config) enregistrer() error {
	copie := *c
	for cle, f := range c.depuisFichier {
		switch cle {
		case "port":
			if copie.Port == c.depuisEnv["port"] {
				copie.Port = f
			}
		case "tmdb":
			if copie.TMDBCle == c.depuisEnv["tmdb"] {
				copie.TMDBCle = f
			}
		case "cle":
			if copie.Cle == c.depuisEnv["cle"] {
				copie.Cle = f
			}
		case "seerr_url":
			if copie.SeerrURL == c.depuisEnv["seerr_url"] {
				copie.SeerrURL = f
			}
		case "seerr_cle":
			if copie.SeerrCle == c.depuisEnv["seerr_cle"] {
				copie.SeerrCle = f
			}
		}
	}
	b, err := json.MarshalIndent(&copie, "", "  ")
	if err != nil {
		return err
	}
	chemin := filepath.Join(c.dossierDonnees, "config.json")
	tmp := chemin + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, chemin)
}

// redemarrer : arrêt propre puis relance (par Docker, ou par le serveur lui-même ailleurs).
func (a *App) redemarrer(pourquoi string) {
	time.Sleep(800 * time.Millisecond) // que la page reçoive sa réponse
	a.relancer.Store(true)
	if a.arreter != nil {
		a.arreter()
	}
	_ = pourquoi
}

// relancerProcessus : appelé par main une fois le serveur arrêté.
func relancerProcessus() {
	if avantSortie != nil {
		avantSortie()
	}
	if dansDocker() || os.Getenv("KINO_SUPERVISE") != "" {
		os.Exit(0) // Docker (restart: always) ou le programme qui nous surveille relance Kino
	}
	exe, err := os.Executable()
	if err == nil {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdout, os.Stderr, os.Environ()
		cacher(cmd)
		if cmd.Start() == nil {
			os.Exit(0)
		}
	}
	os.Exit(1)
}

// ---------- explorer les dossiers ----------

type dossierVu struct {
	Nom    string `json:"nom"`
	Chemin string `json:"chemin"`
	Type   string `json:"type,omitempty"` // disque, reseau, partage
}

// racinesExplorateur : par où commencer. Windows : les disques ; Linux / NAS : les dossiers habituels des disques montés.
func racinesExplorateur() []dossierVu {
	l := []dossierVu{}
	if runtime.GOOS == "windows" {
		for c := 'C'; c <= 'Z'; c++ {
			d := string(c) + `:\`
			if _, err := os.Stat(d); err == nil {
				l = append(l, dossierVu{Nom: string(c) + ":", Chemin: d, Type: "disque"})
			}
		}
		return l
	}
	for _, d := range []string{"/media", "/mnt", "/volume1", "/volume2", "/share", "/DATA", "/srv", "/data", "/home"} {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			l = append(l, dossierVu{Nom: d, Chemin: d, Type: "disque"})
		}
	}
	return append(l, dossierVu{Nom: "/ (tout le système)", Chemin: "/", Type: "disque"})
}

func (a *App) apiReglagesDossiers(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	chemin := strings.TrimSpace(r.URL.Query().Get("chemin"))
	if chemin == "" {
		repondre(w, 200, map[string]any{"chemin": "", "parent": nil, "dossiers": racinesExplorateur()})
		return
	}
	// \\nas : les partages de cette machine (Windows).
	if runtime.GOOS == "windows" {
		d := strings.ReplaceAll(chemin, "/", `\`)
		if strings.HasPrefix(d, `\\`) && !strings.Contains(strings.Trim(d[2:], `\`), `\`) {
			hote := strings.Trim(d[2:], `\`)
			parts, err := partagesDe(hote)
			if err != nil {
				repondre(w, 200, map[string]any{"chemin": `\\` + hote, "parent": "", "dossiers": []dossierVu{}, "erreur": err.Error(), "identifiant": true})
				return
			}
			l := []dossierVu{}
			for _, p := range parts {
				l = append(l, dossierVu{Nom: p, Chemin: `\\` + hote + `\` + p, Type: "partage"})
			}
			repondre(w, 200, map[string]any{"chemin": `\\` + hote, "parent": "", "dossiers": l})
			return
		}
	}
	entrees, err := os.ReadDir(chemin)
	if err != nil {
		msg := "Impossible d'ouvrir ce dossier."
		if os.IsPermission(err) {
			msg = "Accès refusé à ce dossier."
		}
		repondre(w, 200, map[string]any{"chemin": chemin, "parent": parentDe(chemin), "dossiers": []dossierVu{}, "erreur": msg,
			"identifiant": runtime.GOOS == "windows" && strings.HasPrefix(chemin, `\\`)})
		return
	}
	l := []dossierVu{}
	for _, e := range entrees {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || strings.EqualFold(n, "System Volume Information") || strings.HasPrefix(n, "@") {
			continue
		}
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			p := filepath.Join(chemin, n)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				l = append(l, dossierVu{Nom: n, Chemin: p})
			}
		}
	}
	sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i].Nom) < strings.ToLower(l[j].Nom) })
	repondre(w, 200, map[string]any{"chemin": chemin, "parent": parentDe(chemin), "dossiers": l})
}

func parentDe(chemin string) any {
	if runtime.GOOS == "windows" {
		d := strings.TrimRight(strings.ReplaceAll(chemin, "/", `\`), `\`)
		if strings.HasPrefix(d, `\\`) {
			morceaux := strings.Split(d[2:], `\`)
			if len(morceaux) <= 2 { // \\nas\partage → la liste des partages de \\nas
				return `\\` + morceaux[0]
			}
			return `\\` + strings.Join(morceaux[:len(morceaux)-1], `\`)
		}
		if len(d) <= 2 { // C:
			return ""
		}
	}
	p := filepath.Dir(filepath.Clean(chemin))
	if p == filepath.Clean(chemin) {
		return ""
	}
	return p
}

// ---------- le réseau (Windows) : trouver les NAS, donner un identifiant ----------

// apiReglagesReseau : les appareils de la maison qui partagent des dossiers (port 445 ouvert).
func (a *App) apiReglagesReseau(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	if runtime.GOOS != "windows" {
		repondre(w, 200, map[string]any{"appareils": []any{}})
		return
	}
	repondre(w, 200, map[string]any{"appareils": chercherPartagesReseau()})
}

type appareilReseau struct {
	Adresse string `json:"adresse"`
	Nom     string `json:"nom"`
}

func chercherPartagesReseau() []appareilReseau {
	var cibles []net.IP
	moi := map[string]bool{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || interfaceVirtuelle(i.Name) {
			continue
		}
		adrs, _ := i.Addrs()
		for _, ad := range adrs {
			ipn, ok := ad.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || !ipn.IP.IsPrivate() {
				continue
			}
			ip := ipn.IP.To4()
			moi[ip.String()] = true
			for h := 1; h < 255; h++ { // le /24 de cette carte réseau
				cibles = append(cibles, net.IPv4(ip[0], ip[1], ip[2], byte(h)))
			}
		}
	}
	var mu sync.Mutex
	trouves := []appareilReseau{}
	jetons := make(chan struct{}, 64)
	var wg sync.WaitGroup
	for _, ip := range cibles {
		s := ip.String()
		if moi[s] {
			continue
		}
		wg.Add(1)
		jetons <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-jetons }()
			c, err := net.DialTimeout("tcp", s+":445", 400*time.Millisecond)
			if err != nil {
				return
			}
			c.Close()
			nom := nomNetBIOS(s)
			if nom == "" {
				if n, err := net.LookupAddr(s); err == nil && len(n) > 0 {
					nom = strings.TrimSuffix(n[0], ".")
				}
			}
			mu.Lock()
			trouves = append(trouves, appareilReseau{Adresse: s, Nom: nom})
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(trouves, func(i, j int) bool {
		return net.ParseIP(trouves[i].Adresse).To4()[3] < net.ParseIP(trouves[j].Adresse).To4()[3]
	})
	return trouves
}

// apiReglagesIdentifiant : nom d'utilisateur et mot de passe d'un NAS, gardés par Windows (gestionnaire d'identification).
func (a *App) apiReglagesIdentifiant(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	if runtime.GOOS != "windows" {
		erreur(w, 400, "Sur un NAS, les dossiers se donnent au conteneur : pas d'identifiant à saisir ici.")
		return
	}
	var c struct {
		Hote, Utilisateur, Mdp string
	}
	if lireCorps(r, &c) != nil || c.Hote == "" || c.Utilisateur == "" {
		erreur(w, 400, "Indique l'adresse du NAS et le nom d'utilisateur.")
		return
	}
	hote := strings.Trim(strings.ReplaceAll(c.Hote, "/", `\`), `\`)
	if i := strings.Index(hote, `\`); i >= 0 {
		hote = hote[:i]
	}
	if strings.ContainsAny(hote, ` "&|<>^`) || strings.ContainsAny(c.Utilisateur, `"`) || strings.ContainsAny(c.Mdp, `"`) {
		erreur(w, 400, "Caractère non accepté dans l'adresse, l'utilisateur ou le mot de passe.")
		return
	}
	if err := enregistrerIdentifiant(hote, c.Utilisateur, c.Mdp); err != nil {
		erreur(w, 500, "Windows n'a pas accepté l'identifiant : "+err.Error())
		return
	}
	if _, err := partagesDe(hote); err != nil {
		erreur(w, 400, "Identifiant enregistré, mais le NAS refuse toujours l'accès : vérifie le nom d'utilisateur et le mot de passe.")
		return
	}
	repondre(w, 200, map[string]bool{"ok": true})
}

// ---------- la page ----------

func (a *App) pageReglagesHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Write(pageReglages)
}

func (a *App) routesReglages(m *http.ServeMux) {
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/reglages", http.StatusFound) })
	m.HandleFunc("GET /reglages", a.pageReglagesHTML)
	m.HandleFunc("GET /api/reglages/etat", a.apiReglagesEtat)
	m.HandleFunc("POST /api/reglages/connexion", a.apiReglagesConnexion)
	m.HandleFunc("POST /api/reglages/deconnexion", a.apiReglagesDeconnexion)
	m.HandleFunc("POST /api/reglages/mdp", a.apiReglagesMdp)
	m.HandleFunc("GET /api/reglages", a.apiReglagesLire)
	m.HandleFunc("PUT /api/reglages", a.apiReglagesEnregistrer)
	m.HandleFunc("GET /api/reglages/dossiers", a.apiReglagesDossiers)
	m.HandleFunc("GET /api/reglages/reseau", a.apiReglagesReseau)
	m.HandleFunc("POST /api/reglages/identifiant", a.apiReglagesIdentifiant)
	m.HandleFunc("GET /api/reglages/enfants", a.apiReglagesEnfants)
	m.HandleFunc("PUT /api/reglages/enfants", a.apiReglagesEnfantsChanger)
	m.HandleFunc("PUT /api/reglages/profils/{id}/photo", a.apiReglagesPhotoProfil)
	m.HandleFunc("GET /api/reglages/internet", a.apiReglagesInternet)
	m.HandleFunc("PUT /api/reglages/internet", a.apiReglagesInternetChanger)
}
