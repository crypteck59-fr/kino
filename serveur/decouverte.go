package main

// Découverte : les applis Kino Player cherchent les serveurs de la maison sans qu'on tape d'adresse.
// L'appli envoie « KINO? » en diffusion (UDP, port 8097) ; chaque serveur répond par son nom et son port.
// Le port de découverte reste 8097 même si le serveur web est sur un autre port.

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"strings"
)

const portDecouverte = 8097

func (a *App) repondreDecouverte(ctx context.Context) {
	c, err := net.ListenPacket("udp4", ":8097")
	if err != nil {
		log.Printf("découverte : port UDP %d occupé (%v) ; les applis devront taper l'adresse", portDecouverte, err)
		return
	}
	go func() {
		<-ctx.Done()
		c.Close()
	}()
	tampon := make([]byte, 64)
	for {
		n, de, err := c.ReadFrom(tampon)
		if err != nil {
			return
		}
		if !strings.HasPrefix(string(tampon[:n]), "KINO?") {
			continue
		}
		rep, _ := json.Marshal(map[string]any{"kino": 1, "nom": a.nomServeur(), "port": a.cfg.Port, "version": version,
			"cle": a.cfg.Cle != "", "assistant": a.assistant()})
		c.WriteTo(rep, de)
	}
}
