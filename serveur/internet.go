package main

// Accès par internet (ex. https://kino.la-veillee.fr, en 4G/5G) : une deuxième porte, à part de celle de la maison.
//
//   - Elle écoute seulement sur la machine elle-même (127.0.0.1:<port_internet>) : c'est la porte d'entrée HTTPS
//     (Caddy, Nginx…) qui reçoit les visiteurs d'internet et les lui passe. Personne n'y arrive autrement.
//   - Tout y demande une connexion : un compte (nom + mot de passe, créés dans les réglages), qui donne un jeton
//     à l'appli (gardé 180 jours, révocable depuis les réglages). La clé des applis de la maison n'y sert pas.
//   - La page des réglages, le tri et la gestion des profils n'y sont jamais ouverts.
//   - Mots de passe : 5 essais ratés en 15 minutes bloquent ce compte et cette adresse 15 minutes ; au plus
//     30 essais par minute pour tout le monde (au-delà : « réessaie dans une minute »).
//   - Un compte peut être limité à certains profils (ex. un compte « Romy » qui n'ouvre que son profil enfant).
//
// À la maison, l'appli peut aussi se connecter (POST /api/connexion) : elle garde le jeton pour quand on sort.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const schemaInternet = `
CREATE TABLE IF NOT EXISTS comptes(
	id INTEGER PRIMARY KEY,
	nom TEXT NOT NULL UNIQUE COLLATE NOCASE,
	mdp TEXT NOT NULL,              -- haché (pbkdf2)
	profils TEXT NOT NULL DEFAULT '', -- identifiants des profils permis, séparés par des virgules ('' = tous)
	cree_le INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS jetons(
	empreinte TEXT PRIMARY KEY,     -- sha256 du jeton (le jeton lui-même n'est gardé que par l'appli)
	compte_id INTEGER NOT NULL,
	appareil TEXT NOT NULL DEFAULT '',
	cree_le INTEGER NOT NULL,
	vu_le INTEGER NOT NULL,
	ip TEXT NOT NULL DEFAULT ''
);
`

const dureeJeton = 180 * 24 * time.Hour

// ---------- comptes et jetons ----------

type compteVu struct {
	ID      int64   `json:"id"`
	Nom     string  `json:"nom"`
	Profils []int64 `json:"profils"` // vide = tous
}

func lireProfilsPermis(s string) []int64 {
	l := []int64{}
	for _, m := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(m), 10, 64); err == nil && n > 0 {
			l = append(l, n)
		}
	}
	return l
}

func ecrireProfilsPermis(l []int64) string {
	m := make([]string, 0, len(l))
	for _, n := range l {
		m = append(m, strconv.FormatInt(n, 10))
	}
	return strings.Join(m, ",")
}

func empreinteJeton(j string) string {
	h := sha256.Sum256([]byte(j))
	return hex.EncodeToString(h[:])
}

// compteDuJeton : le compte d'un jeton encore valable (nil sinon) ; « vu le » est mis à jour au plus une fois par heure.
func (a *App) compteDuJeton(jeton, ip string) *compteVu {
	if len(jeton) < 32 {
		return nil
	}
	e := empreinteJeton(jeton)
	var c compteVu
	var profils string
	var vu int64
	err := a.db.QueryRow(`SELECT c.id, c.nom, c.profils, j.vu_le FROM jetons j JOIN comptes c ON c.id = j.compte_id WHERE j.empreinte = ?`, e).
		Scan(&c.ID, &c.Nom, &profils, &vu)
	if err != nil || time.Since(time.Unix(vu, 0)) > dureeJeton {
		return nil
	}
	if time.Since(time.Unix(vu, 0)) > time.Hour {
		a.db.Exec(`UPDATE jetons SET vu_le = ?, ip = ? WHERE empreinte = ?`, time.Now().Unix(), ip, e)
	}
	c.Profils = lireProfilsPermis(profils)
	return &c
}

func jetonDe(r *http.Request) string {
	if j := r.Header.Get("X-Jeton"); j != "" {
		return j
	}
	return r.URL.Query().Get("jeton")
}

// ---------- essais de mot de passe ----------

type essais struct {
	sync.Mutex
	rates   map[string][]time.Time // par compte et par adresse : les échecs récents
	minute  []time.Time            // tous les essais de la dernière minute
	verrous map[string]time.Time   // bloqué jusqu'à
}

var limiteurConnexion = essais{rates: map[string][]time.Time{}, verrous: map[string]time.Time{}}

// autoriser : peut-on vérifier un mot de passe maintenant ? Sinon, combien attendre (message pour l'appli).
func (e *essais) autoriser(cles ...string) (bool, string) {
	e.Lock()
	defer e.Unlock()
	now := time.Now()
	for _, c := range cles {
		if fin, ok := e.verrous[c]; ok && now.Before(fin) {
			return false, fmt.Sprintf("Trop d'essais ratés : réessaie dans %d minutes.", int(time.Until(fin).Minutes())+1)
		}
	}
	e.minute = slices.DeleteFunc(e.minute, func(t time.Time) bool { return now.Sub(t) > time.Minute })
	if len(e.minute) >= 30 {
		return false, "Trop de connexions en ce moment : réessaie dans une minute."
	}
	e.minute = append(e.minute, now)
	return true, ""
}

func (e *essais) rate(cles ...string) {
	e.Lock()
	defer e.Unlock()
	now := time.Now()
	for _, c := range cles {
		l := slices.DeleteFunc(e.rates[c], func(t time.Time) bool { return now.Sub(t) > 15*time.Minute })
		l = append(l, now)
		e.rates[c] = l
		if len(l) >= 5 {
			e.verrous[c] = now.Add(15 * time.Minute)
			delete(e.rates, c)
		}
	}
}

func (e *essais) reussi(cles ...string) {
	e.Lock()
	defer e.Unlock()
	for _, c := range cles {
		delete(e.rates, c)
	}
}

// journal des connexions refusées (pour la page des réglages), en mémoire
var journalRefus struct {
	sync.Mutex
	l []map[string]any
}

func noterRefus(nom, ip, raison string) {
	journalRefus.Lock()
	defer journalRefus.Unlock()
	journalRefus.l = append(journalRefus.l, map[string]any{"quand": time.Now().Unix(), "nom": nom, "ip": ip, "raison": raison})
	if len(journalRefus.l) > 50 {
		journalRefus.l = journalRefus.l[len(journalRefus.l)-50:]
	}
}

// ---------- adresse du visiteur ----------

// ipVisiteur : sur la porte internet, l'adresse vient de la porte d'entrée HTTPS (dernière adresse de X-Forwarded-For,
// celle qu'elle a vue elle-même) ; ailleurs, l'adresse de la connexion.
func ipVisiteur(r *http.Request) string {
	if dePorteInternet(r) {
		if x := r.Header.Get("X-Forwarded-For"); x != "" {
			l := strings.Split(x, ",")
			return strings.TrimSpace(l[len(l)-1])
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

type cleContexte int

const (
	ctxInternet cleContexte = iota // requête arrivée par la porte internet
	ctxCompte                      // compte connecté (porte internet)
)

func dePorteInternet(r *http.Request) bool { v, _ := r.Context().Value(ctxInternet).(bool); return v }

func compteDe(r *http.Request) *compteVu { c, _ := r.Context().Value(ctxCompte).(*compteVu); return c }

// ---------- API ----------

// POST /api/connexion {nom, mdp, appareil} → {jeton, compte, adresse_internet}
func (a *App) apiConnexion(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Nom      string `json:"nom"`
		Mdp      string `json:"mdp"`
		Appareil string `json:"appareil"`
	}
	if lireCorps(r, &c) != nil || strings.TrimSpace(c.Nom) == "" || c.Mdp == "" {
		erreur(w, 400, "Il faut un nom et un mot de passe.")
		return
	}
	nom, ip := strings.TrimSpace(c.Nom), ipVisiteur(r)
	cles := []string{"compte:" + strings.ToLower(nom), "ip:" + ip}
	if ok, msg := limiteurConnexion.autoriser(cles...); !ok {
		noterRefus(nom, ip, "bloqué (trop d'essais)")
		erreur(w, 429, msg)
		return
	}
	var id int64
	var mdp string
	err := a.db.QueryRow(`SELECT id, mdp FROM comptes WHERE nom = ?`, nom).Scan(&id, &mdp)
	if err != nil {
		mdp = "pbkdf2$210000$00$00" // même temps de réponse qu'un vrai compte (pas d'indice sur les noms qui existent)
	}
	if !verifierMdp(c.Mdp, mdp) || err != nil {
		limiteurConnexion.rate(cles...)
		noterRefus(nom, ip, "mot de passe ou nom faux")
		time.Sleep(400 * time.Millisecond)
		erreur(w, 401, "Nom ou mot de passe incorrect.")
		return
	}
	limiteurConnexion.reussi(cles...)
	b := make([]byte, 32)
	rand.Read(b)
	jeton := hex.EncodeToString(b)
	appareil := []rune(strings.TrimSpace(c.Appareil))
	if len(appareil) > 60 {
		appareil = appareil[:60]
	}
	now := time.Now().Unix()
	a.db.Exec(`INSERT INTO jetons(empreinte, compte_id, appareil, cree_le, vu_le, ip) VALUES(?,?,?,?,?,?)`, empreinteJeton(jeton), id, string(appareil), now, now, ip)
	log.Printf("connexion du compte %s (%s, %s)", nom, string(appareil), ip)
	repondre(w, 200, map[string]any{"jeton": jeton, "compte": nom, "adresse_internet": a.cfg.AdresseInternet})
}

// POST /api/deconnexion : oublie le jeton de cet appareil.
func (a *App) apiDeconnexion(w http.ResponseWriter, r *http.Request) {
	if j := jetonDe(r); j != "" {
		a.db.Exec(`DELETE FROM jetons WHERE empreinte = ?`, empreinteJeton(j))
	}
	repondre(w, 200, map[string]string{"message": "déconnecté"})
}

// ---------- la porte internet ----------

// fermesAInternet : jamais ouverts par la porte internet (réglages, tri, gestion des profils).
func fermeAInternet(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case !strings.HasPrefix(p, "/api/"), strings.HasPrefix(p, "/api/reglages"), p == "/api/scan" && r.Method != "GET":
		return true
	case strings.HasPrefix(p, "/api/ecrans"):
		return true // les télés de la maison
	case strings.HasPrefix(p, "/api/profils") && r.Method != "GET" && !strings.HasSuffix(p, "/verifier"):
		return true // créer, modifier, supprimer un profil : à la maison
	}
	return false
}

// ouvertsSansCompte : ce que l'appli peut demander avant d'être connectée.
func ouvertSansCompte(r *http.Request) bool {
	return r.URL.Path == "/api/connexion" || r.URL.Path == "/api/sante"
}

func (a *App) porteInternet(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), ctxInternet, true))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if fermeAInternet(r) {
			erreur(w, 404, "pas par internet")
			return
		}
		if ouvertSansCompte(r) {
			if r.URL.Path == "/api/sante" { // le strict minimum, pour savoir qu'on parle bien à Kino
				repondre(w, 200, map[string]any{"nom": "Kino", "version": version, "internet": true, "connexion": true})
				return
			}
			suivant.ServeHTTP(w, r)
			return
		}
		c := a.compteDuJeton(jetonDe(r), ipVisiteur(r))
		if c == nil {
			erreur(w, 401, "Connecte-toi (compte Kino).")
			return
		}
		// Compte limité à certains profils : le profil demandé doit en faire partie (sinon, le premier permis).
		if len(c.Profils) > 0 {
			q := r.URL.Query()
			p, _ := strconv.ParseInt(q.Get("profil"), 10, 64)
			if !slices.Contains(c.Profils, p) {
				q.Set("profil", strconv.FormatInt(c.Profils[0], 10))
				r.URL.RawQuery = q.Encode()
				p = c.Profils[0]
			}
			// Lecture d'un fichier : seulement s'il est visible pour ce profil (profil enfant).
			id, ok := fichierDuChemin(r.URL.Path)
			if s, existe := strings.CutPrefix(r.URL.Path, "/api/sous-titres/"); existe {
				id, ok = a.fichierDuSousTitre(s)
			}
			if ok && !a.fichierVisible(p, id) {
				erreur(w, 404, "introuvable")
				return
			}
		}
		suivant.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxCompte, c)))
	})
}

// fichierDuChemin : /api/fichiers/{id}/… → id
func fichierDuChemin(p string) (int64, bool) {
	if !strings.HasPrefix(p, "/api/fichiers/") {
		return 0, false
	}
	m := strings.SplitN(strings.TrimPrefix(p, "/api/fichiers/"), "/", 2)
	n, err := strconv.ParseInt(m[0], 10, 64)
	return n, err == nil
}

// fichierVisible : le film ou la série de ce fichier est-il visible pour ce profil ?
func (a *App) fichierVisible(profil, fichier int64) bool {
	var film, serie *int64
	if a.db.QueryRow(`SELECT g.film_id, g.serie_id FROM fichiers x JOIN groupes g ON g.cle = x.groupe WHERE x.id = ?`, fichier).Scan(&film, &serie) != nil {
		return false
	}
	switch {
	case film != nil:
		return a.visiblePour(profil, "films", *film)
	case serie != nil:
		return a.visiblePour(profil, "series", *serie)
	}
	return !a.estEnfant(profil) // fichier pas encore reconnu : adultes seulement
}

// ecouterInternet : la porte internet, si elle est réglée (port_internet). Sur 127.0.0.1, sauf dans un conteneur Docker :
// KINO_ECOUTE_INTERNET=0.0.0.0, et le conteneur ne publie le port que sur la machine (« 127.0.0.1:8099:8099 »).
func (a *App) ecouterInternet(ctx context.Context) {
	if a.cfg.PortInternet == "" {
		return
	}
	hote := "127.0.0.1"
	if e := os.Getenv("KINO_ECOUTE_INTERNET"); e != "" {
		hote = e
	}
	srv := &http.Server{Addr: net.JoinHostPort(hote, a.cfg.PortInternet), Handler: a.porteInternet(a.routes()), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		fin, annuler := context.WithTimeout(context.Background(), 5*time.Second)
		defer annuler()
		srv.Shutdown(fin)
	}()
	log.Printf("porte internet sur %s:%s (%s)", hote, a.cfg.PortInternet, a.cfg.AdresseInternet)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("porte internet impossible : %v", err)
	}
}

// ---------- page des réglages : accès par internet ----------

func (a *App) apiReglagesInternet(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	comptes := []compteVu{}
	if rows, err := a.db.Query(`SELECT id, nom, profils FROM comptes ORDER BY nom`); err == nil {
		for rows.Next() {
			var c compteVu
			var p string
			rows.Scan(&c.ID, &c.Nom, &p)
			c.Profils = lireProfilsPermis(p)
			comptes = append(comptes, c)
		}
		rows.Close()
	}
	appareils := []map[string]any{}
	if rows, err := a.db.Query(`SELECT j.empreinte, c.nom, j.appareil, j.cree_le, j.vu_le, j.ip FROM jetons j JOIN comptes c ON c.id = j.compte_id ORDER BY j.vu_le DESC`); err == nil {
		for rows.Next() {
			var e, nom, app, ip string
			var cree, vu int64
			rows.Scan(&e, &nom, &app, &cree, &vu, &ip)
			if time.Since(time.Unix(vu, 0)) > dureeJeton {
				continue
			}
			appareils = append(appareils, map[string]any{"id": e[:16], "compte": nom, "appareil": app, "cree_le": cree, "vu_le": vu, "ip": ip})
		}
		rows.Close()
	}
	journalRefus.Lock()
	refus := append([]map[string]any{}, journalRefus.l...)
	journalRefus.Unlock()
	slices.Reverse(refus)
	repondre(w, 200, map[string]any{"port": a.cfg.PortInternet, "adresse": a.cfg.AdresseInternet, "comptes": comptes,
		"appareils": appareils, "refus": refus})
}

// PUT /api/reglages/internet
//
//	{"port": "8099", "adresse": "https://kino.exemple.fr"} : la porte (redémarre Kino)
//	{"compte": {"nom": …, "mdp": …, "profils": [..]}} : ajoute un compte, ou change son mot de passe / ses profils (id)
//	{"supprimer_compte": id} · {"oublier_appareil": "<id>"}
func (a *App) apiReglagesInternetChanger(w http.ResponseWriter, r *http.Request) {
	if !a.connecteReglages(r) {
		erreur(w, 401, "Connecte-toi d'abord.")
		return
	}
	var c struct {
		Port    *string `json:"port"`
		Adresse *string `json:"adresse"`
		Compte  *struct {
			ID      int64   `json:"id"`
			Nom     string  `json:"nom"`
			Mdp     string  `json:"mdp"`
			Profils []int64 `json:"profils"`
		} `json:"compte"`
		SupprimerCompte int64  `json:"supprimer_compte"`
		OublierAppareil string `json:"oublier_appareil"`
	}
	if lireCorps(r, &c) != nil {
		erreur(w, 400, "demande illisible")
		return
	}
	switch {
	case c.Port != nil:
		port, adresse := strings.TrimSpace(*c.Port), ""
		if c.Adresse != nil {
			adresse = strings.TrimRight(strings.TrimSpace(*c.Adresse), "/")
		}
		if port != "" {
			if n, err := strconv.Atoi(port); err != nil || n < 1024 || n > 65535 || port == a.cfg.Port {
				erreur(w, 400, "Le port internet doit être un nombre entre 1024 et 65535, différent du port de la maison.")
				return
			}
			if !strings.HasPrefix(adresse, "https://") {
				erreur(w, 400, "L'adresse internet doit commencer par https:// (le mot de passe ne doit jamais passer en clair).")
				return
			}
		}
		a.reglagesVerrou.Lock()
		a.cfg.PortInternet, a.cfg.AdresseInternet = port, adresse
		err := a.cfg.enregistrer()
		a.reglagesVerrou.Unlock()
		if err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, map[string]string{"message": "Enregistré : Kino redémarre."})
		go func() {
			time.Sleep(500 * time.Millisecond)
			a.relancer.Store(true)
			a.arreter()
		}()
		return
	case c.Compte != nil:
		nom := strings.TrimSpace(c.Compte.Nom)
		if c.Compte.Mdp != "" && len([]rune(c.Compte.Mdp)) < 8 {
			erreur(w, 400, "Le mot de passe doit faire au moins 8 caractères.")
			return
		}
		profils := ecrireProfilsPermis(c.Compte.Profils)
		if c.Compte.ID == 0 {
			if nom == "" || len([]rune(nom)) > 40 || c.Compte.Mdp == "" {
				erreur(w, 400, "Il faut un nom (40 caractères au plus) et un mot de passe.")
				return
			}
			if _, err := a.db.Exec(`INSERT INTO comptes(nom, mdp, profils, cree_le) VALUES(?,?,?,?)`, nom, hacherMdp(c.Compte.Mdp), profils, time.Now().Unix()); err != nil {
				erreur(w, 409, "Ce nom de compte existe déjà.")
				return
			}
		} else {
			a.db.Exec(`UPDATE comptes SET profils = ? WHERE id = ?`, profils, c.Compte.ID)
			if c.Compte.Mdp != "" { // nouveau mot de passe : les appareils déjà connectés doivent se reconnecter
				a.db.Exec(`UPDATE comptes SET mdp = ? WHERE id = ?`, hacherMdp(c.Compte.Mdp), c.Compte.ID)
				a.db.Exec(`DELETE FROM jetons WHERE compte_id = ?`, c.Compte.ID)
			}
		}
	case c.SupprimerCompte > 0:
		a.db.Exec(`DELETE FROM jetons WHERE compte_id = ?`, c.SupprimerCompte)
		a.db.Exec(`DELETE FROM comptes WHERE id = ?`, c.SupprimerCompte)
	case len(c.OublierAppareil) == 16:
		a.db.Exec(`DELETE FROM jetons WHERE substr(empreinte, 1, 16) = ?`, c.OublierAppareil)
	default:
		erreur(w, 400, "demande illisible")
		return
	}
	a.apiReglagesInternet(w, r)
}

// adresseInternet : l'adresse publique, seulement si la porte internet est réglée.
func (a *App) adresseInternet() string {
	if a.cfg.PortInternet == "" {
		return ""
	}
	return a.cfg.AdresseInternet
}
