//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

func cacher(cmd *exec.Cmd) {}

func partagesDe(hote string) ([]string, error) {
	return nil, errors.New("seulement sous Windows")
}

func enregistrerIdentifiant(hote, utilisateur, mdp string) error {
	return errors.New("seulement sous Windows")
}
