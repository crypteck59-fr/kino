package main

// Identification : chaque groupe (film ou série lu dans les noms) reçoit sa fiche,
// celle de TMDB si possible, sinon une fiche simple tirée du nom.

import (
	"database/sql"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"
)

type groupe struct {
	cle, genre, titre, alt string
	annee                  int
	filmID, serieID        sql.NullInt64
	force                  sql.NullInt64
}

func sansBarre(chemin string) string { return strings.TrimPrefix(chemin, "/") }

// identifierGroupes traite les groupes sans fiche, et ceux restés sans TMDB (une fois par jour,
// et tout de suite au premier passage après un démarrage : une nouvelle version reconnaît peut-être mieux).
func (a *App) identifierGroupes() int {
	limite := time.Now().Add(-24 * time.Hour).Unix()
	if !a.dejaIdentifie.Swap(true) {
		limite = time.Now().Unix()
	}
	rows, err := a.db.Query(`SELECT g.cle, g.genre, IFNULL(g.titre,''), IFNULL(g.alt,''), IFNULL(g.annee,0), g.film_id, g.serie_id, g.tmdb_force
		FROM groupes g
		LEFT JOIN films f ON f.id = g.film_id
		LEFT JOIN series s ON s.id = g.serie_id
		WHERE EXISTS (SELECT 1 FROM fichiers x WHERE x.groupe = g.cle) AND (
			(g.genre = 'film' AND (g.film_id IS NULL OR (f.tmdb_id IS NULL AND IFNULL(g.essaye_le,0) < ?)))
			OR (g.genre = 'serie' AND (g.serie_id IS NULL OR (s.tmdb_id IS NULL AND IFNULL(g.essaye_le,0) < ?))))`, limite, limite)
	if err != nil {
		log.Printf("identification : %v", err)
		return 0
	}
	var liste []groupe
	for rows.Next() {
		var g groupe
		if err := rows.Scan(&g.cle, &g.genre, &g.titre, &g.alt, &g.annee, &g.filmID, &g.serieID, &g.force); err == nil {
			liste = append(liste, g)
		}
	}
	rows.Close()
	n := 0
	for _, g := range liste {
		if err := a.identifier(g); err != nil {
			log.Printf("identification de %q : %v", g.cle, err)
			continue
		}
		n++
	}
	return n
}

func (a *App) identifier(g groupe) error {
	tmdbID := 0
	essaye := false
	if g.force.Valid {
		tmdbID = int(g.force.Int64)
	} else if a.tmdb.actif() {
		essaye = true
		id, err := a.tmdb.chercher(g.genre, g.titre, g.alt, g.annee)
		if err != nil && !errors.Is(err, errIntrouvable) {
			return err // réseau, clé refusée… on réessaiera au prochain scan
		}
		tmdbID = id
	}
	maintenant := time.Now().Unix()
	if g.genre == "film" {
		id := int64(0)
		if tmdbID > 0 {
			var err error
			if id, err = a.enregistrerFilm(tmdbID, g.filmID); err != nil && !errors.Is(err, errIntrouvable) {
				return err
			}
		}
		if id == 0 {
			if g.filmID.Valid {
				id = g.filmID.Int64
			} else {
				titre := g.titre
				if g.alt != "" {
					titre += " (" + g.alt + ")"
				}
				res, err := a.db.Exec(`INSERT INTO films(titre, annee, ajoute_le) VALUES(?,?,?)`, titre, g.annee, maintenant)
				if err != nil {
					return err
				}
				id, _ = res.LastInsertId()
			}
		}
		_, err := a.db.Exec(`UPDATE groupes SET film_id=?, essaye_le=CASE WHEN ? THEN ? ELSE essaye_le END WHERE cle=?`, id, essaye, maintenant, g.cle)
		return err
	}
	id := int64(0)
	if tmdbID > 0 {
		var err error
		if id, err = a.enregistrerSerie(tmdbID, g.serieID); err != nil && !errors.Is(err, errIntrouvable) {
			return err
		}
	}
	if id == 0 {
		if g.serieID.Valid {
			id = g.serieID.Int64
		} else {
			res, err := a.db.Exec(`INSERT INTO series(titre, annee, ajoute_le, maj_le) VALUES(?,?,?,?)`, g.titre, g.annee, maintenant, maintenant)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
		}
	}
	_, err := a.db.Exec(`UPDATE groupes SET serie_id=?, essaye_le=CASE WHEN ? THEN ? ELSE essaye_le END WHERE cle=?`, id, essaye, maintenant, g.cle)
	return err
}

// enregistrerFilm : crée ou met à jour la fiche du film TMDB. ancien = fiche simple à remplacer.
func (a *App) enregistrerFilm(tmdbID int, ancien sql.NullInt64) (int64, error) {
	var f ficheFilm
	if err := a.tmdb.get("/movie/"+strconv.Itoa(tmdbID), map[string][]string{"append_to_response": {"release_dates"}}, &f); err != nil {
		return 0, err
	}
	sagaID := sql.NullInt64{}
	if f.Collection != nil && f.Collection.ID > 0 {
		if err := a.enregistrerSaga(f.Collection.ID); err == nil {
			sagaID = sql.NullInt64{Int64: int64(f.Collection.ID), Valid: true}
		} else {
			log.Printf("saga %d : %v", f.Collection.ID, err)
		}
	}
	// Déjà une fiche pour ce film ?
	var id int64
	err := a.db.QueryRow(`SELECT id FROM films WHERE tmdb_id=?`, tmdbID).Scan(&id)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows) && ancien.Valid:
		// La fiche simple devient la fiche TMDB.
		id = ancien.Int64
	case errors.Is(err, sql.ErrNoRows):
		res, err := a.db.Exec(`INSERT INTO films(tmdb_id, titre, ajoute_le) VALUES(?,?,?)`, tmdbID, f.Titre, time.Now().Unix())
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	default:
		return 0, err
	}
	_, err = a.db.Exec(`UPDATE films SET tmdb_id=?, titre=?, titre_original=?, annee=?, resume=?, slogan=?,
		affiche=COALESCE(affiche_choisie, ?), fond=COALESCE(fond_choisi, ?), fond_auto=0,
		saga_id=?, note=?, duree=?, genres=?, age=?, sortie=? WHERE id=?`,
		tmdbID, f.Titre, f.TitreOrig, anneeDe(f.Sortie), f.Resume, f.Slogan, sansBarre(f.Affiche), sansBarre(f.Fond),
		sagaID, f.Note, f.Duree, nomsGenres(f.Genres), f.age(), f.Sortie, id)
	if err != nil {
		return 0, err
	}
	// L'ancienne fiche simple n'a plus de raison d'être si une autre fiche existait déjà.
	if ancien.Valid && ancien.Int64 != id {
		a.db.Exec(`UPDATE groupes SET film_id=? WHERE film_id=?`, id, ancien.Int64)
		a.db.Exec(`DELETE FROM films WHERE id=?`, ancien.Int64)
	}
	return id, nil
}

func (a *App) enregistrerSaga(id int) error {
	var c collectionTMDB
	if err := a.tmdb.get("/collection/"+strconv.Itoa(id), nil, &c); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT INTO sagas(id, nom, resume, affiche, fond) VALUES(?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET nom=excluded.nom, resume=excluded.resume, affiche=excluded.affiche, fond=excluded.fond`,
		id, c.Nom, c.Resume, sansBarre(c.Affiche), sansBarre(c.Fond)); err != nil {
		return err
	}
	for _, p := range c.Films {
		a.db.Exec(`INSERT INTO saga_films(saga_id, tmdb_id, titre, annee, sortie, affiche, resume) VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(saga_id, tmdb_id) DO UPDATE SET titre=excluded.titre, annee=excluded.annee, sortie=excluded.sortie,
			affiche=excluded.affiche, resume=excluded.resume`,
			id, p.ID, p.Titre, anneeDe(p.Sortie), p.Sortie, sansBarre(p.Affiche), p.Resume)
	}
	return nil
}

func (a *App) enregistrerSerie(tmdbID int, ancien sql.NullInt64) (int64, error) {
	var s ficheSerie
	if err := a.tmdb.get("/tv/"+strconv.Itoa(tmdbID), map[string][]string{"append_to_response": {"content_ratings"}}, &s); err != nil {
		return 0, err
	}
	var id int64
	maintenant := time.Now().Unix()
	err := a.db.QueryRow(`SELECT id FROM series WHERE tmdb_id=?`, tmdbID).Scan(&id)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows) && ancien.Valid:
		id = ancien.Int64
	case errors.Is(err, sql.ErrNoRows):
		res, err := a.db.Exec(`INSERT INTO series(tmdb_id, titre, ajoute_le, maj_le) VALUES(?,?,?,?)`, tmdbID, s.Nom, maintenant, maintenant)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	default:
		return 0, err
	}
	if _, err := a.db.Exec(`UPDATE series SET tmdb_id=?, titre=?, titre_original=?, annee=?, resume=?,
		affiche=COALESCE(affiche_choisie, ?), fond=COALESCE(fond_choisi, ?), fond_auto=0, note=?,
		genres=?, age=?, statut=? WHERE id=?`,
		tmdbID, s.Nom, s.NomOrig, anneeDe(s.Debut), s.Resume, sansBarre(s.Affiche), sansBarre(s.Fond), s.Note,
		nomsGenres(s.Genres), s.age(), s.Statut, id); err != nil {
		return 0, err
	}
	if ancien.Valid && ancien.Int64 != id {
		a.db.Exec(`UPDATE groupes SET serie_id=? WHERE serie_id=?`, id, ancien.Int64)
		a.db.Exec(`DELETE FROM series WHERE id=?`, ancien.Int64)
	}
	// Saisons et épisodes (pour les titres, images et épisodes manquants).
	for _, sa := range s.Saisons {
		a.db.Exec(`INSERT INTO saisons(serie_id, numero, nom, resume, affiche, nb_episodes) VALUES(?,?,?,?,?,?)
			ON CONFLICT(serie_id, numero) DO UPDATE SET nom=excluded.nom, resume=excluded.resume, affiche=excluded.affiche, nb_episodes=excluded.nb_episodes`,
			id, sa.Numero, sa.Nom, sa.Resume, sansBarre(sa.Affiche), sa.NbEp)
		var det saisonTMDB
		if err := a.tmdb.get("/tv/"+strconv.Itoa(tmdbID)+"/season/"+strconv.Itoa(sa.Numero), nil, &det); err != nil {
			log.Printf("saison %d de %q : %v", sa.Numero, s.Nom, err)
			continue
		}
		for _, e := range det.Episodes {
			a.db.Exec(`INSERT INTO episodes_tmdb(serie_id, saison, episode, titre, resume, image, diffusion, duree) VALUES(?,?,?,?,?,?,?,?)
				ON CONFLICT(serie_id, saison, episode) DO UPDATE SET titre=excluded.titre, resume=excluded.resume, image=excluded.image,
				diffusion=excluded.diffusion, duree=excluded.duree`,
				id, sa.Numero, e.Numero, e.Nom, e.Resume, sansBarre(e.Image), e.Diffusion, e.Duree)
		}
	}
	return id, nil
}

// corriger : l'utilisateur choisit lui-même la bonne fiche TMDB d'un film ou d'une série.
func (a *App) corriger(genre string, ficheID int64, tmdbID int) error {
	col := "film_id"
	if genre == "serie" {
		col = "serie_id"
	}
	rows, err := a.db.Query(`SELECT cle FROM groupes WHERE `+col+`=?`, ficheID)
	if err != nil {
		return err
	}
	var cles []string
	for rows.Next() {
		var c string
		rows.Scan(&c)
		cles = append(cles, c)
	}
	rows.Close()
	if len(cles) == 0 {
		return errIntrouvable
	}
	for _, c := range cles {
		if _, err := a.db.Exec(`UPDATE groupes SET tmdb_force=?, `+col+`=NULL WHERE cle=?`, tmdbID, c); err != nil {
			return err
		}
	}
	a.db.Exec(`DELETE FROM films WHERE id=? AND ?='film_id'`, ficheID, col)
	a.db.Exec(`DELETE FROM series WHERE id=? AND ?='serie_id'`, ficheID, col)
	a.identifierGroupes()
	return nil
}
