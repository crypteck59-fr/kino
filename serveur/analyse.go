package main

// Analyse technique des fichiers par ffprobe : durée, image (4K, HDR, Dolby Vision),
// pistes audio (Atmos, DTS-HD…), sous-titres, chapitres. Faite en tâche de fond, deux à la fois.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Analyse struct {
	Duree      float64      `json:"duree"`
	Conteneur  string       `json:"conteneur"`
	Debit      int64        `json:"debit"`
	Video      *PisteVideo  `json:"video,omitempty"`
	Audios     []PisteAudio `json:"audios"`
	SousTitres []PisteST    `json:"sous_titres"`
	Chapitres  []Chapitre   `json:"chapitres"`
}

type PisteVideo struct {
	Codec    string  `json:"codec"`
	Profil   string  `json:"profil,omitempty"`
	Largeur  int     `json:"largeur"`
	Hauteur  int     `json:"hauteur"`
	Bits     int     `json:"bits,omitempty"`
	HDR      string  `json:"hdr,omitempty"` // « HDR10 », « HLG », « Dolby Vision »…
	DVProfil int     `json:"dv_profil,omitempty"`
	Images   float64 `json:"images_s,omitempty"`
}

type PisteAudio struct {
	Index  int    `json:"index"`
	Codec  string `json:"codec"`
	Profil string `json:"profil,omitempty"`
	Langue string `json:"langue,omitempty"`
	Titre  string `json:"titre,omitempty"`
	Canaux int    `json:"canaux"`
	Atmos  bool   `json:"atmos,omitempty"`
	Defaut bool   `json:"defaut,omitempty"`
	Nom    string `json:"nom"` // libellé prêt à afficher : « Français · TrueHD Atmos 7.1 »
}

type PisteST struct {
	Index  int    `json:"index"`
	Codec  string `json:"codec"`
	Langue string `json:"langue,omitempty"`
	Titre  string `json:"titre,omitempty"`
	Force  bool   `json:"force,omitempty"`
	SDH    bool   `json:"sdh,omitempty"` // pour sourds et malentendants (bruits décrits)
	Defaut bool   `json:"defaut,omitempty"`
	Image  bool   `json:"image,omitempty"` // PGS/VobSub (images) ou texte
	Nom    string `json:"nom"`
}

type Chapitre struct {
	Debut float64 `json:"debut"`
	Fin   float64 `json:"fin"`
	Titre string  `json:"titre,omitempty"`
}

// --- sortie JSON de ffprobe ---
type sortieFFprobe struct {
	Streams []struct {
		Index       int               `json:"index"`
		Type        string            `json:"codec_type"`
		Codec       string            `json:"codec_name"`
		Profil      string            `json:"profile"`
		Largeur     int               `json:"width"`
		Hauteur     int               `json:"height"`
		PixFmt      string            `json:"pix_fmt"`
		Transfert   string            `json:"color_transfer"`
		Canaux      int               `json:"channels"`
		Images      string            `json:"avg_frame_rate"`
		BitsRaw     string            `json:"bits_per_raw_sample"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
		SideData    []map[string]any  `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Nom   string `json:"format_name"`
		Duree string `json:"duration"`
		Debit string `json:"bit_rate"`
	} `json:"format"`
	Chapitres []struct {
		Debut string            `json:"start_time"`
		Fin   string            `json:"end_time"`
		Tags  map[string]string `json:"tags"`
	} `json:"chapters"`
}

var langues = map[string]string{
	"fre": "Français", "fra": "Français", "fr": "Français", "eng": "Anglais", "en": "Anglais", "ger": "Allemand", "deu": "Allemand",
	"spa": "Espagnol", "ita": "Italien", "jpn": "Japonais", "kor": "Coréen", "por": "Portugais", "dut": "Néerlandais", "nld": "Néerlandais",
	"rus": "Russe", "chi": "Chinois", "zho": "Chinois", "ara": "Arabe", "pol": "Polonais", "swe": "Suédois", "dan": "Danois", "nor": "Norvégien",
	"fin": "Finnois", "tur": "Turc", "hin": "Hindi", "und": "",
}

// Titres de pistes qui ne disent rien de plus que la langue.
var titreBanal = map[string]bool{"french": true, "francais": true, "english": true, "anglais": true, "fr": true, "en": true, "vff": false}

func nomLangue(code string) string {
	if n, ok := langues[strings.ToLower(code)]; ok {
		return n
	}
	return code
}

func nomCodecAudio(codec, profil string) string {
	p := strings.ToLower(profil)
	switch codec {
	case "truehd":
		return "TrueHD"
	case "eac3":
		return "Dolby Digital+"
	case "ac3":
		return "Dolby Digital"
	case "dts":
		switch {
		case strings.Contains(p, "ma"):
			return "DTS-HD MA"
		case strings.Contains(p, "x"):
			return "DTS:X"
		case strings.Contains(p, "hra") || strings.Contains(p, "hi"):
			return "DTS-HD"
		}
		return "DTS"
	case "aac":
		return "AAC"
	case "flac":
		return "FLAC"
	case "opus":
		return "Opus"
	case "mp3":
		return "MP3"
	}
	if strings.HasPrefix(codec, "pcm") {
		return "PCM"
	}
	return strings.ToUpper(codec)
}

func dispositionCanaux(n int) string {
	switch n {
	case 1:
		return "mono"
	case 2:
		return "stéréo"
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	case 0:
		return ""
	}
	return strconv.Itoa(n) + " canaux"
}

func lireAnalyse(brut []byte) (*Analyse, error) {
	var s sortieFFprobe
	if err := json.Unmarshal(brut, &s); err != nil {
		return nil, err
	}
	a := &Analyse{Conteneur: s.Format.Nom, Audios: []PisteAudio{}, SousTitres: []PisteST{}, Chapitres: []Chapitre{}}
	a.Duree, _ = strconv.ParseFloat(s.Format.Duree, 64)
	a.Debit, _ = strconv.ParseInt(s.Format.Debit, 10, 64)
	for _, st := range s.Streams {
		langue := st.Tags["language"]
		titre := st.Tags["title"]
		switch st.Type {
		case "video":
			if a.Video != nil || st.Disposition["attached_pic"] == 1 {
				continue
			}
			v := &PisteVideo{Codec: st.Codec, Profil: st.Profil, Largeur: st.Largeur, Hauteur: st.Hauteur}
			v.Bits, _ = strconv.Atoi(st.BitsRaw)
			if v.Bits == 0 && strings.Contains(st.PixFmt, "10") {
				v.Bits = 10
			}
			if p := strings.SplitN(st.Images, "/", 2); len(p) == 2 {
				n, _ := strconv.ParseFloat(p[0], 64)
				d, _ := strconv.ParseFloat(p[1], 64)
				if d > 0 {
					v.Images = float64(int(n/d*1000+0.5)) / 1000
				}
			}
			switch st.Transfert {
			case "smpte2084":
				v.HDR = "HDR10"
			case "arib-std-b67":
				v.HDR = "HLG"
			}
			for _, sd := range st.SideData {
				if t, _ := sd["side_data_type"].(string); strings.Contains(t, "DOVI") {
					v.HDR = "Dolby Vision"
					if p, ok := sd["dv_profile"].(float64); ok {
						v.DVProfil = int(p)
					}
				}
			}
			a.Video = v
		case "audio":
			p := PisteAudio{Index: st.Index, Codec: st.Codec, Profil: st.Profil, Langue: langue, Titre: titre, Canaux: st.Canaux,
				Defaut: st.Disposition["default"] == 1}
			p.Atmos = strings.Contains(strings.ToLower(st.Profil+" "+titre), "atmos")
			nom := nomCodecAudio(st.Codec, st.Profil)
			if p.Atmos {
				nom += " Atmos"
			}
			morceaux := []string{}
			if l := nomLangue(langue); l != "" {
				morceaux = append(morceaux, l)
			}
			morceaux = append(morceaux, strings.TrimSpace(nom+" "+dispositionCanaux(st.Canaux)))
			p.Nom = strings.Join(morceaux, " · ")
			a.Audios = append(a.Audios, p)
		case "subtitle":
			p := PisteST{Index: st.Index, Codec: st.Codec, Langue: langue, Titre: titre,
				Force:  st.Disposition["forced"] == 1 || strings.Contains(strings.ToLower(titre), "forc"),
				Defaut: st.Disposition["default"] == 1}
			p.Image = st.Codec == "hdmv_pgs_subtitle" || st.Codec == "dvd_subtitle" || st.Codec == "dvb_subtitle"
			p.SDH = st.Disposition["hearing_impaired"] == 1
			p.Nom = nomSousTitre(p)
			a.SousTitres = append(a.SousTitres, p)
		}
	}
	for _, c := range s.Chapitres {
		d, _ := strconv.ParseFloat(c.Debut, 64)
		f, _ := strconv.ParseFloat(c.Fin, 64)
		a.Chapitres = append(a.Chapitres, Chapitre{Debut: d, Fin: f, Titre: c.Tags["title"]})
	}
	return a, nil
}

// cheminComplet : chemin du fichier vu par le serveur.
func (a *App) cheminComplet(racine, rel string) (string, bool) {
	r := a.cfg.racine(racine)
	if r == nil {
		return "", false
	}
	return filepath.Join(r.Dossier, filepath.FromSlash(rel)), true
}

// entreeFFmpeg : ce qu'on donne à FFmpeg (les ISO Blu-ray passent par libbluray).
func entreeFFmpeg(chemin string) string {
	if estISO(chemin) {
		return "bluray:" + chemin
	}
	return chemin
}

func (a *App) analyser(ctx context.Context, chemin string) (*Analyse, error) {
	ctx, fin := context.WithTimeout(ctx, 3*time.Minute)
	defer fin()
	cmd := exec.CommandContext(ctx, a.cfg.FFprobe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", "-show_chapters", entreeFFmpeg(chemin))
	cacher(cmd)
	sortie, err := cmd.Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			msg = strings.TrimSpace(string(ee.Stderr))
			if len(msg) > 300 {
				msg = msg[:300]
			}
		}
		return nil, fmt.Errorf("ffprobe : %s", msg)
	}
	return lireAnalyse(sortie)
}

// travailleurAnalyse : tourne en continu, réveillé après chaque scan.
func (a *App) travailleurAnalyse(ctx context.Context, n int) {
	for {
		type tache struct {
			id             int64
			racine, chemin string
		}
		rows, err := a.db.Query(`SELECT id, racine, chemin FROM fichiers WHERE analyse IS NULL AND analyse_erreur IS NULL ORDER BY ajoute_le DESC LIMIT 40`)
		var lot []tache
		if err == nil {
			for rows.Next() {
				var t tache
				rows.Scan(&t.id, &t.racine, &t.chemin)
				lot = append(lot, t)
			}
			rows.Close()
		}
		if len(lot) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-a.reveilAnalyse:
				continue
			}
		}
		var attente sync.WaitGroup
		places := make(chan struct{}, n)
		for _, t := range lot {
			if ctx.Err() != nil {
				return
			}
			places <- struct{}{}
			attente.Add(1)
			go func() {
				defer func() { <-places; attente.Done() }()
				chemin, ok := a.cheminComplet(t.racine, t.chemin)
				if !ok {
					return
				}
				an, err := a.analyser(ctx, chemin)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					log.Printf("analyse de %s : %v", t.chemin, err)
					a.db.Exec(`UPDATE fichiers SET analyse_erreur=? WHERE id=?`, err.Error(), t.id)
					return
				}
				b, _ := json.Marshal(an)
				a.db.Exec(`UPDATE fichiers SET analyse=?, analyse_erreur=NULL WHERE id=?`, string(b), t.id)
			}()
		}
		attente.Wait()
	}
}

func (a *App) reveillerAnalyse() {
	select {
	case a.reveilAnalyse <- struct{}{}:
	default:
	}
}

// nomSousTitre : « Français · Forcés », « Français · Complets », « Anglais · Complets SDH »…
// Forcés = seulement les passages dans une autre langue ; complets = tous les dialogues ;
// SDH = complets avec les bruits et la musique décrits (pour sourds et malentendants).
func nomSousTitre(p PisteST) string {
	nom := nomLangue(p.Langue)
	if nom == "" {
		nom = "Langue inconnue"
	}
	// le titre de la piste, mot à mot (« French Forced », « English SDH », « VFQ Full »…)
	mots := strings.FieldsFunc(strings.ToLower(p.Titre), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	force, sdh := p.Force, p.SDH
	reste := []string{}
	for _, m := range mots {
		switch {
		case strings.HasPrefix(m, "forc"):
			force = true
		case m == "sdh" || m == "cc" || strings.HasPrefix(m, "malentend") || m == "sourds" || m == "hearing" || m == "impaired":
			sdh = true
		case m == "full" || strings.HasPrefix(m, "complet") || m == "subs" || m == "subtitles" || m == "sous" ||
			m == "titres" || m == "pour" || m == "france" || m == "pgs" || m == "srt" || m == "ass" || m == "et" || m == "default" || m == "defaut":
		case titreBanal[cle(m)] || cle(m) == cle(nom) || cle(m) == cle(p.Langue):
		default:
			reste = append(reste, m)
		}
	}
	genre := "Complets"
	if force {
		genre = "Forcés"
	} else if sdh {
		genre = "Complets SDH"
	}
	nom += " · " + genre
	if len(reste) > 0 { // ce que le titre dit d'autre (« VFQ », « Commentaires »…)
		r := strings.Join(reste, " ")
		if len(r) <= 4 {
			r = strings.ToUpper(r)
		} else {
			r = strings.ToUpper(r[:1]) + r[1:]
		}
		nom += " · " + r
	}
	return nom
}
