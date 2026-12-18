package main

// Base SQLite : un seul fichier (DATA_DIR/lecteur.db), presque aucune mémoire.

import (
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS fichiers(
	id INTEGER PRIMARY KEY,
	racine TEXT NOT NULL,          -- nom de la racine (config.json)
	chemin TEXT NOT NULL,          -- chemin relatif à la racine, séparateur /
	taille INTEGER NOT NULL DEFAULT 0,
	modifie INTEGER NOT NULL DEFAULT 0,
	genre TEXT NOT NULL,           -- 'film' ou 'episode'
	groupe TEXT NOT NULL,          -- clé qui relie le fichier à son film ou sa série
	titre_lu TEXT, alt_lu TEXT, annee_lue INTEGER, edition TEXT, resolution_lue TEXT,
	saison INTEGER, episode INTEGER, episode_fin INTEGER,
	analyse TEXT,                  -- infos techniques (JSON), NULL = à faire
	analyse_erreur TEXT,
	ajoute_le INTEGER NOT NULL,
	scan INTEGER NOT NULL DEFAULT 0,
	UNIQUE(racine, chemin)
);
CREATE INDEX IF NOT EXISTS fichiers_groupe ON fichiers(groupe);

-- Un groupe = un film ou une série tels que lus dans les noms ; plusieurs groupes peuvent mener au même film/série.
CREATE TABLE IF NOT EXISTS groupes(
	cle TEXT PRIMARY KEY,
	genre TEXT NOT NULL,
	titre TEXT, alt TEXT, annee INTEGER,
	film_id INTEGER, serie_id INTEGER,
	tmdb_force INTEGER,            -- correction à la main
	essaye_le INTEGER              -- dernière recherche TMDB
);

CREATE TABLE IF NOT EXISTS films(
	id INTEGER PRIMARY KEY,
	tmdb_id INTEGER UNIQUE,
	titre TEXT NOT NULL, titre_original TEXT, annee INTEGER,
	resume TEXT, slogan TEXT, affiche TEXT, fond TEXT,
	saga_id INTEGER, note REAL, duree INTEGER, genres TEXT, age TEXT, sortie TEXT,
	ajoute_le INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS series(
	id INTEGER PRIMARY KEY,
	tmdb_id INTEGER UNIQUE,
	titre TEXT NOT NULL, titre_original TEXT, annee INTEGER,
	resume TEXT, affiche TEXT, fond TEXT, note REAL, genres TEXT, age TEXT, statut TEXT,
	ajoute_le INTEGER NOT NULL, maj_le INTEGER
);

CREATE TABLE IF NOT EXISTS saisons(
	serie_id INTEGER NOT NULL, numero INTEGER NOT NULL,
	nom TEXT, resume TEXT, affiche TEXT, nb_episodes INTEGER,
	PRIMARY KEY(serie_id, numero)
);

-- Épisodes connus de TMDB (pour les titres, résumés, images et les épisodes manquants).
CREATE TABLE IF NOT EXISTS episodes_tmdb(
	serie_id INTEGER NOT NULL, saison INTEGER NOT NULL, episode INTEGER NOT NULL,
	titre TEXT, resume TEXT, image TEXT, diffusion TEXT, duree INTEGER,
	PRIMARY KEY(serie_id, saison, episode)
);

CREATE TABLE IF NOT EXISTS sagas(
	id INTEGER PRIMARY KEY,        -- = identifiant TMDB de la collection
	nom TEXT NOT NULL, resume TEXT, affiche TEXT, fond TEXT
);
CREATE TABLE IF NOT EXISTS saga_films(
	saga_id INTEGER NOT NULL, tmdb_id INTEGER NOT NULL,
	titre TEXT, annee INTEGER, sortie TEXT, affiche TEXT, resume TEXT,
	PRIMARY KEY(saga_id, tmdb_id)
);

CREATE TABLE IF NOT EXISTS profils(
	id INTEGER PRIMARY KEY,
	nom TEXT NOT NULL UNIQUE,
	avatar TEXT,
	pin TEXT,                      -- empreinte du code PIN (vide = pas de code)
	enfant INTEGER NOT NULL DEFAULT 0,
	cree_le INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS progression(
	profil_id INTEGER NOT NULL, fichier_id INTEGER NOT NULL,
	position REAL NOT NULL DEFAULT 0, duree REAL NOT NULL DEFAULT 0,
	vu INTEGER NOT NULL DEFAULT 0,
	maj_le INTEGER NOT NULL,
	PRIMARY KEY(profil_id, fichier_id)
);

CREATE TABLE IF NOT EXISTS reglages(cle TEXT PRIMARY KEY, valeur TEXT);
-- images choisies à la main pour une saga ou un univers (« saga:10 », « univers:mcu »)
CREATE TABLE IF NOT EXISTS images_choisies(cle TEXT PRIMARY KEY, affiche TEXT, fond TEXT);
-- films et séries rattachés à la main à une saga ou un univers
-- générique des séries marqué à la main (fichier_id 0 = toute la saison)
CREATE TABLE IF NOT EXISTS intros(serie_id INTEGER NOT NULL, saison INTEGER NOT NULL, fichier_id INTEGER NOT NULL DEFAULT 0,
	debut REAL NOT NULL, fin REAL NOT NULL, PRIMARY KEY(serie_id, saison, fichier_id));
-- générique trouvé tout seul (generique_auto.go) : empreintes du son, résultat par épisode, saisons déjà faites
CREATE TABLE IF NOT EXISTS empreintes(fichier_id INTEGER PRIMARY KEY, version INTEGER NOT NULL, taille INTEGER NOT NULL, donnees BLOB);
CREATE TABLE IF NOT EXISTS intros_auto(fichier_id INTEGER PRIMARY KEY, debut REAL NOT NULL, fin REAL NOT NULL);
CREATE TABLE IF NOT EXISTS generiques_saisons(serie_id INTEGER NOT NULL, saison INTEGER NOT NULL, signature TEXT NOT NULL,
	trouves INTEGER NOT NULL DEFAULT 0, episodes INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(serie_id, saison));
CREATE TABLE IF NOT EXISTS ajouts_groupes(cle TEXT NOT NULL, genre TEXT NOT NULL, id INTEGER NOT NULL, PRIMARY KEY(cle, genre, id));
-- titres forcés pour tous les profils enfants : « cacher » ou « montrer » (genre = film ou serie)
CREATE TABLE IF NOT EXISTS choix_enfants(genre TEXT NOT NULL, id INTEGER NOT NULL, choix TEXT NOT NULL, PRIMARY KEY(genre, id));
`

func ouvrirBase(dossier string) (*sql.DB, error) {
	chemin := filepath.Join(dossier, "lecteur.db")
	db, err := sql.Open("sqlite", "file:"+chemin+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// Une seule connexion : simple et sans conflit d'écriture, largement assez pour une famille.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + schemaLecture + schemaInternet + schemaSousTitres); err != nil {
		return nil, fmt.Errorf("schéma : %w", err)
	}
	// Colonnes ajoutées après coup (une base plus ancienne les reçoit ; l'erreur « existe déjà » est normale).
	for _, q := range []string{
		`ALTER TABLE films ADD COLUMN affiche_choisie TEXT`, // image choisie à la main : gardée quand on actualise
		`ALTER TABLE films ADD COLUMN fond_choisi TEXT`,
		`ALTER TABLE series ADD COLUMN affiche_choisie TEXT`,
		`ALTER TABLE series ADD COLUMN fond_choisi TEXT`,
		`ALTER TABLE films ADD COLUMN fond_auto INTEGER`, // 1 = image de fond sans texte déjà cherchée
		`ALTER TABLE series ADD COLUMN fond_auto INTEGER`,
		`ALTER TABLE profils ADD COLUMN age_max INTEGER`, // âge d'un profil enfant (6, 10, 12, 16 ; vide = adulte ou ancien « enfant » = 10)
	} {
		db.Exec(q)
	}
	return db, nil
}
