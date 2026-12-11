package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMotDePasse(t *testing.T) {
	h := hacherMdp("secret123")
	if !verifierMdp("secret123", h) || verifierMdp("Secret123", h) || verifierMdp("", h) {
		t.Fatal("vérification du mot de passe fausse")
	}
}

func TestJetonReglages(t *testing.T) {
	a := &App{cfg: &Config{dossierDonnees: t.TempDir(), AdminMdp: hacherMdp("abcdef")}}
	j := a.nouveauJeton()
	if !a.jetonValide(j) {
		t.Fatal("jeton neuf refusé")
	}
	// un autre serveur (après redémarrage) relit le même secret : le jeton reste bon
	b := &App{cfg: a.cfg}
	if !b.jetonValide(j) {
		t.Fatal("jeton refusé après redémarrage")
	}
	a.cfg.AdminMdp = hacherMdp("nouveau")
	if b.jetonValide(j) {
		t.Fatal("jeton encore valable après changement du mot de passe")
	}
	if b.jetonValide("123.abc") || b.jetonValide("") {
		t.Fatal("faux jeton accepté")
	}
}

func TestPartageDe(t *testing.T) {
	cas := map[string]string{
		`\\192.168.1.23\DD Média\Films`: "smb://192.168.1.23/DD Média/Films",
		`\\nas\films\`:                  "smb://nas/films",
		`D:\Films`:                      "",
		`/media/Films`:                  "",
	}
	for d, attendu := range cas {
		if p := partageDe(d); p != attendu {
			t.Errorf("partageDe(%q) = %q, attendu %q", d, p, attendu)
		}
	}
}

// Une valeur venue de l'environnement (PORT, TMDB_CLE…) n'est pas recopiée dans config.json.
func TestEnregistrerSansEnvironnement(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "config.json"), []byte(`{"port":"8097","tmdb_cle":"fichier","racines":[]}`), 0o600)
	t.Setenv("DATA_DIR", d)
	t.Setenv("PORT", "9999")
	t.Setenv("TMDB_CLE", "env")
	c, err := chargerConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "9999" || c.TMDBCle != "env" {
		t.Fatal("l'environnement doit l'emporter au chargement")
	}
	c.Nom = "Salon"
	if err := c.enregistrer(); err != nil {
		t.Fatal(err)
	}
	var lu map[string]any
	b, _ := os.ReadFile(filepath.Join(d, "config.json"))
	json.Unmarshal(b, &lu)
	if lu["port"] != "8097" || lu["tmdb_cle"] != "fichier" || lu["nom"] != "Salon" {
		t.Fatalf("config.json mal réécrit : %s", b)
	}
}

func TestInterfacesVirtuelles(t *testing.T) {
	for _, n := range []string{"docker0", "br-1a2b", "veth12", "virbr0", "tailscale0", "ZeroTier One [abc]", "vEthernet (WSL)", "Tailscale", "wg0"} {
		if !interfaceVirtuelle(n) {
			t.Errorf("%q devrait être ignorée", n)
		}
	}
	for _, n := range []string{"eth0", "eth1", "Ethernet", "Wi-Fi", "enp3s0", "wlan0", "bond0", "ovs_eth0"} {
		if interfaceVirtuelle(n) {
			t.Errorf("%q est une vraie carte réseau", n)
		}
	}
}
