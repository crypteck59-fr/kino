package main

// Images choisies à la main pour une saga ou un univers (affiche de la carte, grande image de la page).
// Sagas : images de la collection TMDB ; univers : images des films et séries qu'il contient.

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// imagesChoisies : « saga:10 » / « univers:mcu » → [affiche, fond] (vide = pas de choix).
func (a *App) imagesChoisies() map[string][2]string {
	m := map[string][2]string{}
	rows, err := a.db.Query(`SELECT cle, IFNULL(affiche,''), IFNULL(fond,'') FROM images_choisies`)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var c, af, fo string
		rows.Scan(&c, &af, &fo)
		m[c] = [2]string{af, fo}
	}
	return m
}

// appliquerChoix remplace affiche / fond (chemins TMDB nus) par le choix de la main, s'il y en a un.
func appliquerChoix(choix map[string][2]string, cle string, affiche, fond *string) {
	c, ok := choix[cle]
	if !ok {
		return
	}
	if c[0] != "" {
		*affiche = c[0]
	}
	if c[1] != "" {
		*fond = c[1]
	}
}

type imageProposee struct {
	Chemin string `json:"chemin"`
	URL    string `json:"url"`
	Langue string `json:"langue,omitempty"`
}

func (a *App) apiImagesGroupe(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		cle := genre + ":" + id
		affiches, fonds := []imageProposee{}, []imageProposee{}
		vus := map[string]bool{}
		ajouter := func(l *[]imageProposee, chemin, taille, langue string, max int) {
			chemin = sansBarre(chemin)
			if chemin == "" || vus[chemin] || len(*l) >= max {
				return
			}
			vus[chemin] = true
			*l = append(*l, imageProposee{chemin, urlImage(taille, chemin), langue})
		}
		var affActuelle, fondActuel string
		if genre == "saga" {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				erreur(w, 400, "identifiant invalide")
				return
			}
			a.db.QueryRow(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM sagas WHERE id=?`, n).Scan(&affActuelle, &fondActuel)
			if a.tmdb.actif() {
				var rep struct {
					Affiches []imageTMDB `json:"posters"`
					Fonds    []imageTMDB `json:"backdrops"`
				}
				a.tmdb.get("/collection/"+id+"/images", url.Values{"include_image_language": {"fr,en,null"}}, &rep)
				trier := func(l []imageTMDB, sansTexteDabord bool) {
					rang := func(x imageTMDB) int {
						switch x.Langue {
						case "fr":
							if sansTexteDabord {
								return 1
							}
							return 0
						case "":
							if sansTexteDabord {
								return 0
							}
							return 2
						case "en":
							return 1 + boolInt(!sansTexteDabord)
						}
						return 3
					}
					sort.SliceStable(l, func(i, j int) bool {
						if rang(l[i]) != rang(l[j]) {
							return rang(l[i]) < rang(l[j])
						}
						return l[i].Note > l[j].Note
					})
				}
				trier(rep.Affiches, false)
				trier(rep.Fonds, true)
				for _, x := range rep.Affiches {
					ajouter(&affiches, x.Chemin, "w342", x.Langue, 40)
				}
				for _, x := range rep.Fonds {
					ajouter(&fonds, x.Chemin, "w780", x.Langue, 30)
				}
			}
			// puis les images des films de la saga présents sur le NAS
			rows, err := a.db.Query(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM films WHERE saga_id=? ORDER BY IFNULL(sortie,'')`, n)
			if err == nil {
				for rows.Next() {
					var af, fo string
					rows.Scan(&af, &fo)
					ajouter(&affiches, af, "w342", "", 80)
					ajouter(&fonds, fo, "w780", "", 60)
				}
				rows.Close()
			}
		} else {
			var u *Univers
			for _, x := range a.chargerUnivers() {
				if x.ID == id {
					x := x
					u = &x
				}
			}
			if u == nil {
				erreur(w, 404, "univers inconnu")
				return
			}
			films, series := a.presents(*u)
			for _, p := range u.Parties {
				for _, e := range p.Elements {
					var af, fo string
					if fid, ok := films[e.TMDB]; ok && e.Type == "film" {
						a.db.QueryRow(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM films WHERE id=?`, fid).Scan(&af, &fo)
					} else if sid, ok := series[e.TMDB]; ok && e.Type != "film" {
						a.db.QueryRow(`SELECT IFNULL(affiche,''), IFNULL(fond,'') FROM series WHERE id=?`, sid).Scan(&af, &fo)
					} else {
						continue
					}
					if affActuelle == "" {
						affActuelle = af
					}
					if fondActuel == "" {
						fondActuel = fo
					}
					ajouter(&affiches, af, "w342", "", 80)
					ajouter(&fonds, fo, "w780", "", 60)
				}
			}
		}
		appliquerChoix(a.imagesChoisies(), cle, &affActuelle, &fondActuel)
		perso := func(typ string) []imageProposee {
			l := []imageProposee{}
			for _, n := range a.imagesPerso(genre, id, typ) {
				l = append(l, imageProposee{Chemin: n, URL: urlImage("w342", n), Langue: "moi"})
			}
			return l
		}
		affiches, fonds = append(perso("affiche"), affiches...), append(perso("fond"), fonds...)
		repondre(w, 200, map[string]any{"affiches": affiches, "fonds": fonds,
			"affiche_actuelle": sansBarre(affActuelle), "fond_actuel": sansBarre(fondActuel)})
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// {"type":"affiche"|"fond","chemin":"abc.jpg"} ; chemin vide = revenir à l'image automatique.
func (a *App) apiChoisirImageGroupe(genre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var corps struct {
			Type   string `json:"type"`
			Chemin string `json:"chemin"`
		}
		if id == "" || lireCorps(r, &corps) != nil || (corps.Type != "affiche" && corps.Type != "fond") {
			erreur(w, 400, `il faut {"type":"affiche"|"fond","chemin":…}`)
			return
		}
		corps.Chemin = sansBarre(strings.TrimSpace(corps.Chemin))
		if corps.Chemin != "" && !reImage.MatchString(corps.Chemin) {
			erreur(w, 400, "image invalide")
			return
		}
		cle := genre + ":" + id
		a.db.Exec(`INSERT OR IGNORE INTO images_choisies(cle) VALUES(?)`, cle)
		if _, err := a.db.Exec(`UPDATE images_choisies SET `+corps.Type+`=NULLIF(?, '') WHERE cle=?`, corps.Chemin, cle); err != nil {
			erreur(w, 500, err.Error())
			return
		}
		repondre(w, 200, map[string]string{"message": "image enregistrée"})
	}
}
