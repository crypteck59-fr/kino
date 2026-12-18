package main

// Scan des dossiers : on liste les vidéos, on lit leurs noms, on range en films et séries.

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Bilan struct {
	Debut     time.Time `json:"debut"`
	Duree     string    `json:"duree"`
	Fichiers  int       `json:"fichiers"`
	Nouveaux  int       `json:"nouveaux"`
	Modifies  int       `json:"modifies"`
	Retires   int       `json:"retires"`
	Erreurs   []string  `json:"erreurs"`
	Identifie int       `json:"identifies"`
}

var errScanEnCours = errors.New("un scan est déjà en cours")

type trouve struct {
	racine, chemin  string
	taille, modifie int64
}

// lireFichier : ce qu'on comprend d'un fichier selon sa racine et son chemin.
func lireFichier(r *Racine, rel string) (genre, groupe string, n NomLu) {
	parts := strings.Split(rel, "/")
	nom := parts[len(parts)-1]
	dossiers := parts[:len(parts)-1]
	if r.Type == "series" {
		n = LireEpisode(nom, dossiers)
		if len(dossiers) > 0 {
			return "episode", "serie:" + r.Nom + "/" + dossiers[0], n
		}
		return "episode", "serie:" + cle(n.Titre), n
	}
	// Un épisode rangé avec les films (« Ted.Lasso.S02E01… ») : on le range quand même en série.
	if _, _, _, _, ok := trouverEpisode(nettoyer(sansExtension(nom))); ok {
		n = LireEpisode(nom, nil)
		return "episode", "serie:" + cle(n.Titre), n
	}
	parent := ""
	if len(dossiers) > 0 {
		parent = dossiers[len(dossiers)-1]
	}
	n = LireFilm(nom, parent)
	cleFilm := cle(n.Titre)
	if n.Alternatif != "" {
		cleFilm += "+" + cle(n.Alternatif)
	}
	return "film", fmt.Sprintf("film:%s:%d", cleFilm, n.Annee), n
}

// ignorer : dossiers système des NAS, corbeilles, fichiers d'exemple.
func ignorerDossier(nom string) bool {
	l := strings.ToLower(nom)
	return strings.HasPrefix(nom, ".") || strings.HasPrefix(nom, "@") || strings.HasPrefix(nom, "#") ||
		l == "$recycle.bin" || l == "lost+found" || l == "sample" || l == "samples"
}

func estExemple(nom string, taille int64) bool {
	l := strings.ToLower(nom)
	return taille < 300<<20 && (strings.Contains(l, "sample") || strings.Contains(l, "-proof"))
}

// parcourir liste les vidéos d'une racine. ok=false si la racine elle-même est illisible
// (disque débranché…) : dans ce cas on ne retire RIEN de la base.
func parcourir(r *Racine) (liste []trouve, ok bool, err error) {
	if st, e := os.Stat(r.Dossier); e != nil || !st.IsDir() {
		return nil, false, fmt.Errorf("dossier %q illisible : %v", r.Dossier, e)
	}
	ok = true
	err = filepath.WalkDir(r.Dossier, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			if p == r.Dossier {
				ok = false
				return e
			}
			log.Printf("scan : %s ignoré (%v)", p, e)
			if d != nil && d.IsDir() {
				// Un sous-dossier illisible : ses fichiers ne doivent pas être retirés de la base.
				ok = false
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != r.Dossier && ignorerDossier(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !extVideo(d.Name()) {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		if estExemple(d.Name(), info.Size()) {
			return nil
		}
		rel, e := filepath.Rel(r.Dossier, p)
		if e != nil {
			return nil
		}
		liste = append(liste, trouve{r.Nom, filepath.ToSlash(rel), info.Size(), info.ModTime().Unix()})
		return nil
	})
	return liste, ok, err
}

// scanner : un passage complet. Un seul à la fois.
func (a *App) scanner() (*Bilan, error) {
	if !a.scanVerrou.TryLock() {
		return nil, errScanEnCours
	}
	defer a.scanVerrou.Unlock()
	b := &Bilan{Debut: time.Now(), Erreurs: []string{}}
	numero := time.Now().UnixNano()

	type existant struct {
		id              int64
		taille, modifie int64
	}
	connus := map[string]existant{}
	rows, err := a.db.Query(`SELECT id, racine, chemin, taille, modifie FROM fichiers`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e existant
		var racine, chemin string
		if err := rows.Scan(&e.id, &racine, &chemin, &e.taille, &e.modifie); err != nil {
			rows.Close()
			return nil, err
		}
		connus[racine+"\x00"+chemin] = e
	}
	rows.Close()

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	maintenant := time.Now().Unix()
	racinesSures := []string{}
	for i := range a.cfg.Racines {
		r := &a.cfg.Racines[i]
		liste, ok, err := parcourir(r)
		if err != nil {
			b.Erreurs = append(b.Erreurs, err.Error())
		}
		if ok && err == nil {
			racinesSures = append(racinesSures, r.Nom)
		}
		for _, f := range liste {
			b.Fichiers++
			genre, groupe, n := lireFichier(r, f.chemin)
			e, deja := connus[f.racine+"\x00"+f.chemin]
			switch {
			case deja && e.taille == f.taille && e.modifie == f.modifie:
				_, err = tx.Exec(`UPDATE fichiers SET scan=?, genre=?, groupe=?, titre_lu=?, alt_lu=?, annee_lue=?, edition=?,
					resolution_lue=?, saison=?, episode=?, episode_fin=? WHERE id=?`,
					numero, genre, groupe, n.Titre, n.Alternatif, n.Annee, n.Edition, n.Resolution, n.Saison, n.Episode, n.EpisodeFin, e.id)
			case deja:
				b.Modifies++
				_, err = tx.Exec(`UPDATE fichiers SET taille=?, modifie=?, analyse=NULL, analyse_erreur=NULL, scan=?, genre=?, groupe=?,
					titre_lu=?, alt_lu=?, annee_lue=?, edition=?, resolution_lue=?, saison=?, episode=?, episode_fin=? WHERE id=?`,
					f.taille, f.modifie, numero, genre, groupe, n.Titre, n.Alternatif, n.Annee, n.Edition, n.Resolution,
					n.Saison, n.Episode, n.EpisodeFin, e.id)
			default:
				b.Nouveaux++
				_, err = tx.Exec(`INSERT INTO fichiers(racine, chemin, taille, modifie, genre, groupe, titre_lu, alt_lu, annee_lue,
					edition, resolution_lue, saison, episode, episode_fin, ajoute_le, scan) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
					f.racine, f.chemin, f.taille, f.modifie, genre, groupe, n.Titre, n.Alternatif, n.Annee,
					n.Edition, n.Resolution, n.Saison, n.Episode, n.EpisodeFin, maintenant, numero)
			}
			if err == nil {
				// Le groupe (film ou série lu dans le nom) ; une année trouvée plus tard complète celle qui manquait.
				genreGroupe := "film"
				if genre == "episode" {
					genreGroupe = "serie"
				}
				_, err = tx.Exec(`INSERT INTO groupes(cle, genre, titre, alt, annee) VALUES(?,?,?,?,?)
					ON CONFLICT(cle) DO UPDATE SET annee = CASE WHEN IFNULL(groupes.annee, 0) = 0 THEN excluded.annee ELSE groupes.annee END`,
					groupe, genreGroupe, n.Titre, n.Alternatif, n.Annee)
			}
			if err != nil {
				return nil, err
			}
		}
	}

	// Fichiers disparus : seulement dans les racines lues en entier.
	for _, nom := range racinesSures {
		res, err := tx.Exec(`DELETE FROM fichiers WHERE racine=? AND scan<>?`, nom, numero)
		if err != nil {
			return nil, err
		}
		n, _ := res.RowsAffected()
		b.Retires += int(n)
	}
	// Racines retirées de config.json.
	noms := make([]any, 0, len(a.cfg.Racines))
	marques := make([]string, 0, len(a.cfg.Racines))
	for _, r := range a.cfg.Racines {
		noms = append(noms, r.Nom)
		marques = append(marques, "?")
	}
	if len(noms) > 0 {
		res, err := tx.Exec(`DELETE FROM fichiers WHERE racine NOT IN (`+strings.Join(marques, ",")+`)`, noms...)
		if err != nil {
			return nil, err
		}
		n, _ := res.RowsAffected()
		b.Retires += int(n)
	}
	// Ménage : progression des fichiers disparus, fiches sans fichier.
	for _, q := range []string{
		`DELETE FROM progression WHERE fichier_id NOT IN (SELECT id FROM fichiers)`,
		`DELETE FROM films WHERE id NOT IN (SELECT g.film_id FROM groupes g JOIN fichiers f ON f.groupe = g.cle WHERE g.film_id IS NOT NULL)`,
		`DELETE FROM series WHERE id NOT IN (SELECT g.serie_id FROM groupes g JOIN fichiers f ON f.groupe = g.cle WHERE g.serie_id IS NOT NULL)`,
		`UPDATE groupes SET film_id = NULL WHERE film_id IS NOT NULL AND film_id NOT IN (SELECT id FROM films)`,
		`UPDATE groupes SET serie_id = NULL WHERE serie_id IS NOT NULL AND serie_id NOT IN (SELECT id FROM series)`,
		`DELETE FROM saisons WHERE serie_id NOT IN (SELECT id FROM series)`,
		`DELETE FROM episodes_tmdb WHERE serie_id NOT IN (SELECT id FROM series)`,
		`DELETE FROM sous_titres WHERE fichier_id NOT IN (SELECT id FROM fichiers)`,
		`DELETE FROM choix_enfants WHERE (genre='film' AND id NOT IN (SELECT id FROM films)) OR (genre='serie' AND id NOT IN (SELECT id FROM series))`,
		`DELETE FROM groupes WHERE tmdb_force IS NULL AND cle NOT IN (SELECT groupe FROM fichiers)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return nil, fmt.Errorf("ménage : %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	b.Identifie = a.identifierGroupes()
	if b.Nouveaux+b.Retires > 0 {
		a.db.Exec(`UPDATE series SET maj_le=? WHERE id IN (SELECT g.serie_id FROM groupes g JOIN fichiers f ON f.groupe=g.cle WHERE f.ajoute_le=?)`, maintenant, maintenant)
	}
	a.reveillerAnalyse()
	a.reveillerGeneriques()
	b.Duree = time.Since(b.Debut).Round(time.Millisecond).String()
	a.etat.Lock()
	a.dernierBilan = b
	a.etat.Unlock()
	log.Printf("scan : %d fichiers, %d nouveaux, %d modifiés, %d retirés, %d identifiés, %d erreurs (%s)",
		b.Fichiers, b.Nouveaux, b.Modifies, b.Retires, b.Identifie, len(b.Erreurs), b.Duree)
	return b, nil
}
