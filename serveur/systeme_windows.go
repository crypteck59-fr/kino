//go:build windows

package main

// Ce qui est propre à Windows : lancer FFmpeg sans fenêtre noire, lister les partages d'un NAS,
// garder l'identifiant d'un NAS dans le gestionnaire d'identification de Windows.

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

// cacher : pas de fenêtre de console quand le serveur lance FFmpeg, mutool, cmdkey…
func cacher(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

var (
	netapi32        = syscall.NewLazyDLL("netapi32.dll")
	procShareEnum   = netapi32.NewProc("NetShareEnum")
	procBufferLibre = netapi32.NewProc("NetApiBufferFree")
)

type shareInfo1 struct {
	nom      *uint16
	typ      uint32
	remarque *uint16
}

func texteUTF16(p *uint16) string {
	if p == nil {
		return ""
	}
	var l []uint16
	for i := 0; i < 4096; i++ {
		c := *(*uint16)(unsafe.Add(unsafe.Pointer(p), i*2))
		if c == 0 {
			break
		}
		l = append(l, c)
	}
	return syscall.UTF16ToString(l)
}

// partagesDe : les dossiers partagés d'une machine du réseau (\nas), sans les partages cachés (finissant par $).
func partagesDe(hote string) ([]string, error) {
	serveur, err := syscall.UTF16PtrFromString(hote) // le nom seul, sans barres devant : sinon erreur 1702 avec Samba
	if err != nil {
		return nil, err
	}
	var tampon *shareInfo1
	var lus, total, reprise uint32
	r, _, _ := procShareEnum.Call(uintptr(unsafe.Pointer(serveur)), 1, uintptr(unsafe.Pointer(&tampon)), 0xFFFFFFFF,
		uintptr(unsafe.Pointer(&lus)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&reprise)))
	if tampon != nil {
		defer procBufferLibre.Call(uintptr(unsafe.Pointer(tampon)))
	}
	switch r {
	case 0, 234: // 234 = il y en a d'autres : on garde ceux-là
	case 5, 1326, 86, 1327, 1331, 1909:
		return nil, errors.New("Ce NAS demande un nom d'utilisateur et un mot de passe.")
	case 53, 51, 1231, 64, 1222:
		return nil, errors.New("Ce NAS ne répond pas (éteint, ou adresse fausse ?).")
	default:
		return nil, fmt.Errorf("Windows ne peut pas lire ce NAS (erreur %d).", r)
	}
	l := []string{}
	if tampon == nil || lus == 0 {
		return l, nil
	}
	for _, s := range unsafe.Slice(tampon, lus) {
		nom := texteUTF16(s.nom)
		if s.typ&0xFF != 0 || s.typ&0x80000000 != 0 || strings.HasSuffix(nom, "$") { // seulement les dossiers, pas les cachés
			continue
		}
		l = append(l, nom)
	}
	return l, nil
}

// enregistrerIdentifiant : comme « mémoriser mes informations d'identification » de l'explorateur Windows.
func enregistrerIdentifiant(hote, utilisateur, mdp string) error {
	cmd := exec.Command("cmdkey", "/add:"+hote, "/user:"+utilisateur, "/pass:"+mdp)
	cacher(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
