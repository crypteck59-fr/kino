package main

// Profil enfant : seuls les films et séries « tous publics » sont montrés (et ouverts) ; les BD sont cachées.
// La classification vient de TMDB (France d'abord, sinon États-Unis) : colonne age = « FR:TP », « US:PG »…
// Sans classification connue, un titre n'est montré que s'il est en Animation ou Familial. Jamais d'horreur, de thriller,
// de crime ni de guerre (la France classe « tous publics » des films comme Austin Powers ou Les Évadés).

import (
	"strings"
	"sync"
	"time"
)

// genresInterdits : jamais montrés à un enfant, quelle que soit la classification.
var genresInterdits = []string{"Horreur", "Thriller", "Crime", "Guerre"}

// agesEnfant : les classifications montrées à un enfant (tous publics, et leurs équivalents américains).
var agesEnfant = []string{"FR:TP", "FR:U", "US:G", "US:PG", "US:TV-Y", "US:TV-Y7", "US:TV-Y7-FV", "US:TV-G", "US:TV-PG"}

// filtreEnfant : la condition SQL sur la table d'alias t (films f ou séries s).
func filtreEnfant(t string) string {
	l := make([]string, len(agesEnfant))
	for i, a := range agesEnfant {
		l[i] = "'" + a + "'"
	}
	age, genres := "IFNULL("+t+".age,'')", "IFNULL("+t+".genres,'')"
	cond := "((" + age + " IN (" + strings.Join(l, ",") + ") OR (" + age + " = '' AND (" + genres + " LIKE '%Animation%' OR " + genres + " LIKE '%Familial%')))"
	for _, g := range genresInterdits {
		cond += " AND " + genres + " NOT LIKE '%" + g + "%'"
	}
	return cond + ")"
}

// ageEnfantOK : la même règle, pour une fiche déjà lue.
func ageEnfantOK(age, genres string) bool {
	for _, g := range genresInterdits {
		if strings.Contains(genres, g) {
			return false
		}
	}
	if age == "" {
		return strings.Contains(genres, "Animation") || strings.Contains(genres, "Familial")
	}
	for _, a := range agesEnfant {
		if age == a {
			return true
		}
	}
	return false
}

// estEnfant : le profil est-il un profil enfant ? (lu en base, gardé 30 s : appelé à chaque demande)
var cacheEnfant struct {
	sync.Mutex
	m   map[int64]bool
	fin time.Time
}

func (a *App) estEnfant(profil int64) bool {
	if profil <= 0 {
		return false
	}
	cacheEnfant.Lock()
	defer cacheEnfant.Unlock()
	if cacheEnfant.m == nil || time.Now().After(cacheEnfant.fin) {
		cacheEnfant.m = map[int64]bool{}
		cacheEnfant.fin = time.Now().Add(30 * time.Second)
		if rows, err := a.db.Query(`SELECT id, enfant FROM profils`); err == nil {
			for rows.Next() {
				var id int64
				var e bool
				if rows.Scan(&id, &e) == nil {
					cacheEnfant.m[id] = e
				}
			}
			rows.Close()
		}
	}
	return cacheEnfant.m[profil]
}

// oublierEnfants : après la création ou la modification d'un profil.
func oublierEnfants() {
	cacheEnfant.Lock()
	cacheEnfant.m = nil
	cacheEnfant.Unlock()
}

// garderPourEnfant : dans un univers, ne garde que les titres qu'un enfant peut voir.
func (a *App) garderPourEnfant(profil int64, films, series map[int64]int64) {
	if !a.estEnfant(profil) {
		return
	}
	for _, t := range []struct {
		table, alias string
		m            map[int64]int64
	}{{"films", "f", films}, {"series", "s", series}} {
		for tmdb, id := range t.m {
			var n int
			a.db.QueryRow(`SELECT COUNT(*) FROM `+t.table+` `+t.alias+` WHERE `+t.alias+`.id = ? AND `+filtreEnfant(t.alias), id).Scan(&n)
			if n == 0 {
				delete(t.m, tmdb)
			}
		}
	}
}
