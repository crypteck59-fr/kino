package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSousTitresAjoutes(t *testing.T) {
	a, dossier := appDeTest(t)
	if _, err := a.scanner(); err != nil {
		t.Fatal(err)
	}
	var fichier int64
	var chemin string
	a.db.QueryRow(`SELECT id, chemin FROM fichiers WHERE genre='episode' ORDER BY chemin LIMIT 1`).Scan(&fichier, &chemin)
	a.db.Exec(`INSERT INTO profils(nom, enfant, age_max, cree_le) VALUES('Romy', 1, 10, 0)`)
	oublierEnfants()
	var romy int64
	a.db.QueryRow(`SELECT id FROM profils WHERE nom='Romy'`).Scan(&romy)

	// Un .srt français en Windows-1252 (« é » = 0xE9), avec fins de ligne Windows.
	srt := "1\r\n00:00:01,000 --> 00:00:03,000\r\nL\xe9a a d\xe9j\xe0 vu \x93\xe7a\x94 \x80\r\n"
	envoyer := func(profil int64, corps string) (int, string) {
		req := httptest.NewRequest("POST", fmt.Sprintf("/api/fichiers/%d/sous-titres?langue=fr&profil=%d", fichier, profil), strings.NewReader(corps))
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if c, _ := envoyer(romy, srt); c != 403 {
		t.Fatalf("un enfant ajoute des sous-titres : %d", c)
	}
	if c, b := envoyer(0, "ceci n'est pas un sous-titre"); c != 400 {
		t.Fatalf("faux fichier accepté : %d %s", c, b)
	}
	if c, b := envoyer(0, srt); c != 200 || !strings.Contains(b, `"Français (ajoutés)"`) {
		t.Fatalf("ajout : %d %s", c, b)
	}

	// Un fichier posé à côté de l'épisode, au même nom : trouvé tout seul.
	video := filepath.Join(dossier, "Séries", filepath.FromSlash(chemin))
	base := strings.TrimSuffix(video, filepath.Ext(video))
	os.WriteFile(base+".en.forced.srt", []byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"), 0o644)
	if _, err := os.Stat(video); err != nil {
		t.Fatalf("chemin de la vidéo : %v", err)
	}

	r := appeler(t, a, "GET", fmt.Sprintf("/api/fichiers/%d", fichier), "")
	l, _ := r["sous_titres_externes"].([]any)
	if len(l) != 2 {
		t.Fatalf("sous-titres de la fiche : %v", r["sous_titres_externes"])
	}
	ajout, cote := l[0].(map[string]any), l[1].(map[string]any)
	if cote["nom"] != "Anglais · Forcés (fichier à côté)" || cote["source"] != "dossier" || cote["langue"] != "en" {
		t.Fatalf("fichier à côté : %v", cote)
	}

	// Le fichier servi est en UTF-8, sans fins de ligne Windows.
	req := httptest.NewRequest("GET", ajout["url"].(string), nil)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Léa a déjà vu “ça” €") || strings.Contains(w.Body.String(), "\r") ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "application/x-subrip") {
		t.Fatalf("fichier servi : %d %q %s", w.Code, w.Body.String(), w.Header().Get("Content-Type"))
	}
	req = httptest.NewRequest("GET", cote["url"].(string), nil)
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Hello") {
		t.Fatalf("fichier à côté servi : %d %q", w.Code, w.Body.String())
	}

	// Retirer : un enfant non, un adulte oui ; le fichier à côté ne se retire pas depuis l'appli.
	if c := appeler(t, a, "DELETE", ajout["url"].(string)+fmt.Sprintf("?profil=%d", romy), "")["_code"]; c != 403.0 {
		t.Fatalf("un enfant retire des sous-titres : %v", c)
	}
	if c := appeler(t, a, "DELETE", cote["url"].(string), "")["_code"]; c != 400.0 {
		t.Fatalf("fichier à côté retiré : %v", c)
	}
	if r := appeler(t, a, "DELETE", ajout["url"].(string), ""); r["_code"] != 200.0 || len(r["_liste"].([]any)) != 1 {
		t.Fatalf("retrait : %v", r)
	}
	if e, _ := os.ReadDir(a.dossierSousTitres()); len(e) != 0 {
		t.Fatalf("fichier pas effacé : %v", e)
	}
}

func TestEncodagesSousTitres(t *testing.T) {
	// UTF-16 (Windows « Unicode ») et BOM UTF-8.
	u16 := []byte{0xFF, 0xFE}
	for _, r := range "1\n00:00:01,000 --> 00:00:02,000\nÉté\n" {
		u16 = append(u16, byte(r), byte(r>>8))
	}
	if s := string(enUTF8(u16)); !strings.Contains(s, "Été") || formatSousTitres([]byte(s)) != "srt" {
		t.Fatalf("UTF-16 : %q", s)
	}
	if s := string(enUTF8([]byte("\xEF\xBB\xBFWEBVTT\n\n00:01.000 --> 00:02.000\nÀ toi\n"))); !strings.HasPrefix(s, "WEBVTT") || formatSousTitres([]byte(s)) != "vtt" {
		t.Fatalf("BOM : %q", s)
	}
	// Décalage (lecture convertie à la télé, repartie de 90 s).
	if s := string(decalerSousTitres([]byte("1\n00:01:31,500 --> 01:00:00,000\nOui\n2\n00:00:10,000 --> 00:00:20,000\nAvant\n"), "srt", 90*time.Second)); !strings.Contains(s, "00:00:01,500 --> 00:58:30,000") || !strings.Contains(s, "00:00:00,000 --> 00:00:00,000") {
		t.Fatalf("décalage srt : %q", s)
	}
	if s := string(decalerSousTitres([]byte("WEBVTT\n\n01:35.250 --> 01:40.000\nOui\n"), "vtt", 90*time.Second)); !strings.Contains(s, "00:00:05.250 --> 00:00:10.000") {
		t.Fatalf("décalage vtt : %q", s)
	}
	if s := string(decalerSousTitres([]byte("Dialogue: 0,0:01:35.25,0:01:40.00,Default,,0,0,0,,Oui"), "ass", 90*time.Second)); !strings.Contains(s, "0:00:05.25,0:00:10.00") {
		t.Fatalf("décalage ass : %q", s)
	}
	if formatSousTitres([]byte("[Script Info]\nTitle: x\n")) != "ass" {
		t.Fatal("ASS pas reconnu")
	}
}
