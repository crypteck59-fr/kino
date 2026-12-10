package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Faux TMDB : de quoi vérifier tout le chemin scan → identification → API, sans clé ni internet.
func fauxTMDB(t *testing.T) *httptest.Server {
	rep := map[string]any{
		"/search/movie": map[string]any{"results": []map[string]any{
			{"id": 671, "title": "Harry Potter à l'école des sorciers", "release_date": "2001-11-16"},
		}},
		"/movie/671": map[string]any{"id": 671, "title": "Harry Potter à l'école des sorciers", "original_title": "Harry Potter and the Philosopher's Stone",
			"overview": "Orphelin…", "poster_path": "/affiche.jpg", "backdrop_path": "/fond.jpg", "release_date": "2001-11-16", "runtime": 152,
			"genres": []map[string]any{{"name": "Fantastique"}}, "belongs_to_collection": map[string]any{"id": 1241},
			"release_dates": map[string]any{"results": []map[string]any{{"iso_3166_1": "FR", "release_dates": []map[string]any{{"certification": "U"}}}}}},
		"/collection/1241": map[string]any{"id": 1241, "name": "Harry Potter - Saga", "parts": []map[string]any{
			{"id": 671, "title": "Harry Potter à l'école des sorciers", "release_date": "2001-11-16"},
			{"id": 672, "title": "Harry Potter et la Chambre des secrets", "release_date": "2002-11-13"},
		}},
		"/search/tv": map[string]any{"results": []map[string]any{{"id": 60708, "name": "Gotham", "first_air_date": "2014-09-22"}}},
		"/tv/60708": map[string]any{"id": 60708, "name": "Gotham", "first_air_date": "2014-09-22", "seasons": []map[string]any{
			{"season_number": 1, "name": "Saison 1", "episode_count": 3}}},
		"/tv/60708/season/1": map[string]any{"episodes": []map[string]any{
			{"episode_number": 1, "name": "Pilote", "air_date": "2014-09-22"},
			{"episode_number": 2, "name": "Selina Kyle", "air_date": "2014-09-29"},
			{"episode_number": 3, "name": "Le Ballon", "air_date": "2014-10-06"},
		}},
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "cle-de-test-32-caracteres-000000" {
			w.WriteHeader(401)
			return
		}
		v, ok := rep[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(v)
	}))
}

func appDeTest(t *testing.T) (*App, string) {
	t.Helper()
	dossier := t.TempDir()
	films := filepath.Join(dossier, "Films")
	series := filepath.Join(dossier, "Séries", "Gotham", "Saison 1")
	os.MkdirAll(films, 0o755)
	os.MkdirAll(series, 0o755)
	for _, f := range []string{
		filepath.Join(films, "Harry.Potter.And.The.Philosophers.Stone.2001.MULTI.2160p.WEBRip.DV.HDR.x265-Amen.mkv"),
		filepath.Join(films, "Harry.Potter.And.The.Philosophers.Stone.2001.1080p.BluRay.x264.mkv"),
		filepath.Join(series, "Gotham.S01E01.MULTi.1080p.WEB.H264-FW.mkv"),
		filepath.Join(series, "Gotham.S01E03.MULTi.1080p.WEB.H264-FW.mkv"),
	} {
		os.WriteFile(f, []byte("vidéo"), 0o644)
	}
	srv := fauxTMDB(t)
	t.Cleanup(srv.Close)
	t.Setenv("TMDB_BASE", srv.URL)
	cfg := &Config{Racines: []Racine{
		{Nom: "Films", Type: "films", Dossier: films, Partage: "smb://nas/Films"},
		{Nom: "Séries", Type: "series", Dossier: filepath.Join(dossier, "Séries")},
	}, FFprobe: "ffprobe-absent", Langue: "fr-FR", dossierDonnees: dossier}
	db, err := ouvrirBase(dossier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &App{cfg: cfg, db: db, tmdb: nouveauTMDB("cle-de-test-32-caracteres-000000", "fr-FR"), reveilAnalyse: make(chan struct{}, 1)}, dossier
}

func appeler(t *testing.T, a *App, methode, url, corps string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(methode, url, strings.NewReader(corps))
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	var v any
	json.Unmarshal(w.Body.Bytes(), &v)
	if m, ok := v.(map[string]any); ok {
		m["_code"] = float64(w.Code)
		return m
	}
	return map[string]any{"_code": float64(w.Code), "_liste": v}
}

func TestScanEtIdentification(t *testing.T) {
	a, dossier := appDeTest(t)
	b, err := a.scanner()
	if err != nil {
		t.Fatal(err)
	}
	if b.Fichiers != 4 || b.Nouveaux != 4 {
		t.Fatalf("bilan inattendu : %+v", b)
	}
	// Les deux versions de Harry Potter → une seule fiche, dans la saga, avec le film manquant.
	l := appeler(t, a, "GET", "/api/films", "")["_liste"].([]any)
	if len(l) != 1 {
		t.Fatalf("1 film attendu, %d obtenus", len(l))
	}
	film := l[0].(map[string]any)
	if film["titre"] != "Harry Potter à l'école des sorciers" || film["versions"].(float64) != 2 || film["affiche"] != "/api/image/w342/affiche.jpg" {
		t.Fatalf("fiche inattendue : %v", film)
	}
	fiche := appeler(t, a, "GET", "/api/films/1", "")
	saga := fiche["saga"].(map[string]any)
	if saga["nom"] != "Harry Potter - Saga" || saga["presents"].(float64) != 1 || saga["total"].(float64) != 2 {
		t.Fatalf("saga inattendue : %v", saga)
	}
	v := fiche["versions"].([]any)[0].(map[string]any)
	if !strings.HasPrefix(v["partage"].(string), "smb://nas/Films/Harry") {
		t.Fatalf("partage inattendu : %v", v["partage"])
	}
	// Série : épisode 2 manquant.
	s := appeler(t, a, "GET", "/api/series/1", "")
	eps := s["saisons"].([]any)[0].(map[string]any)["episodes"].([]any)
	etats := []string{}
	for _, e := range eps {
		etats = append(etats, e.(map[string]any)["etat"].(string))
	}
	if strings.Join(etats, ",") != "present,manquant,present" {
		t.Fatalf("épisodes : %v", etats)
	}

	// Profil, progression, reprise, épisode suivant.
	p := appeler(t, a, "POST", "/api/profils", `{"nom":"Benjamin","pin":"1234"}`)
	if p["_code"].(float64) != 201 {
		t.Fatalf("profil : %v", p)
	}
	if r := appeler(t, a, "POST", "/api/profils/1/verifier", `{"pin":"0000"}`); r["_code"].(float64) != 403 {
		t.Fatalf("mauvais code accepté")
	}
	if r := appeler(t, a, "POST", "/api/profils/1/verifier", `{"pin":"1234"}`); r["_code"].(float64) != 200 {
		t.Fatalf("bon code refusé")
	}
	var idEp1 float64
	for _, e := range eps {
		m := e.(map[string]any)
		if m["episode"].(float64) == 1 {
			idEp1 = m["versions"].([]any)[0].(map[string]any)["id"].(float64)
		}
	}
	appeler(t, a, "POST", "/api/progression", `{"profil_id":1,"fichier_id":`+jsonNombre(idEp1)+`,"position":2500,"duree":2600}`)
	acc := appeler(t, a, "GET", "/api/accueil?profil=1", "")
	rep := acc["reprendre"].([]any)
	if len(rep) != 1 || rep[0].(map[string]any)["suivant"] != true || !strings.HasPrefix(rep[0].(map[string]any)["detail"].(string), "S01E03") {
		t.Fatalf("reprise inattendue : %v", rep)
	}

	// Un fichier disparu est retiré ; une racine illisible ne retire rien.
	os.Remove(filepath.Join(dossier, "Films", "Harry.Potter.And.The.Philosophers.Stone.2001.1080p.BluRay.x264.mkv"))
	b, _ = a.scanner()
	if b.Retires != 1 {
		t.Fatalf("1 retrait attendu : %+v", b)
	}
	a.cfg.Racines[1].Dossier = filepath.Join(dossier, "débranché")
	b, _ = a.scanner()
	if b.Retires != 0 || len(b.Erreurs) != 1 {
		t.Fatalf("une racine illisible ne doit rien retirer : %+v", b)
	}
	if n := a.compter(`SELECT COUNT(*) FROM fichiers WHERE racine='Séries'`); n != 2 {
		t.Fatalf("épisodes perdus : %d", n)
	}
}

func jsonNombre(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}
