package main

import "testing"

func TestNomSousTitre(t *testing.T) {
	for _, c := range []struct {
		p PisteST
		n string
	}{
		{PisteST{Langue: "fre", Titre: "Forced", Force: true}, "Français · Forcés"},
		{PisteST{Langue: "fre", Titre: "French"}, "Français · Complets"},
		{PisteST{Langue: "fre", Titre: "VFQ Full"}, "Français · Complets · VFQ"},
		{PisteST{Langue: "eng", Titre: "English SDH"}, "Anglais · Complets SDH"},
		{PisteST{Langue: "eng", SDH: true}, "Anglais · Complets SDH"},
		{PisteST{Langue: "fre", Titre: "Français (forcés)"}, "Français · Forcés"},
	} {
		if g := nomSousTitre(c.p); g != c.n {
			t.Errorf("%+v : %q, attendu %q", c.p, g, c.n)
		}
	}
}
