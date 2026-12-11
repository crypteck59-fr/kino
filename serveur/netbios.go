package main

// nomNetBIOS : le nom qu'un appareil du réseau donne de lui-même (comme dans l'explorateur Windows),
// par une question « qui es-tu ? » (NBSTAT, UDP 137). Vide s'il ne répond pas.

import (
	"encoding/binary"
	"net"
	"strings"
	"time"
)

func nomNetBIOS(ip string) string {
	c, err := net.DialTimeout("udp", ip+":137", 300*time.Millisecond)
	if err != nil {
		return ""
	}
	defer c.Close()
	q := []byte{0x13, 0x37, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0x20}
	nom := append([]byte{'*'}, make([]byte, 15)...)
	for _, b := range nom {
		q = append(q, 'A'+b>>4, 'A'+b&0x0F)
	}
	q = append(q, 0, 0, 0x21, 0, 1)
	c.SetDeadline(time.Now().Add(600 * time.Millisecond))
	if _, err := c.Write(q); err != nil {
		return ""
	}
	r := make([]byte, 1024)
	n, err := c.Read(r)
	if err != nil || n < 57 {
		return ""
	}
	r = r[:n]
	// en-tête (12) + nom (34) + type, classe (4) + durée (4) + longueur (2) = 56, puis le nombre de noms
	nb := int(r[56])
	for i := 0; i < nb; i++ {
		d := 57 + i*18
		if d+18 > len(r) {
			break
		}
		suffixe, drapeaux := r[d+15], binary.BigEndian.Uint16(r[d+16:d+18])
		if suffixe == 0 && drapeaux&0x8000 == 0 { // nom de la machine (pas un groupe)
			return strings.TrimSpace(string(r[d : d+15]))
		}
	}
	return ""
}
