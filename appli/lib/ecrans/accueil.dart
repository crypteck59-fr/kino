// Accueil : grand bandeau, « Reprendre », films ajoutés, séries mises à jour.

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'fiche_film.dart';
import 'fiche_serie.dart';
import 'lecteur.dart';

class EcranAccueil extends StatelessWidget {
  const EcranAccueil({super.key});

  @override
  Widget build(BuildContext context) {
    return Chargeur<Map<String, dynamic>>(
      charger: () async => await Api.i.get('/api/accueil') as Map<String, dynamic>,
      construire: (context, d, recharger) {
        final reprendre = (d['reprendre'] as List).cast<Map<String, dynamic>>();
        final films = (d['films_recents'] as List).cast<Map<String, dynamic>>();
        final series = (d['series_recentes'] as List).cast<Map<String, dynamic>>();
        // Bandeau : ce qu'on regardait, sinon le dernier film arrivé avec une belle image.
        Map<String, dynamic>? vedette;
        for (final f in films) {
          if ((f['fond'] ?? '') != '') {
            vedette = f;
            break;
          }
        }
        return ListView(padding: const EdgeInsets.only(bottom: 40), children: [
          if (vedette != null) _Bandeau(film: vedette, auRetour: recharger),
          if (vedette == null) const SizedBox(height: 30),
          Rangee(
            titre: 'Reprendre',
            hauteur: 230,
            enfants: [for (final r in reprendre) _CarteReprise(r, auRetour: recharger)],
          ),
          Rangee(
            titre: 'Films ajoutés récemment',
            enfants: [
              for (final f in films)
                Affiche(
                  titre: f['titre'],
                  sousTitre: '${f['annee'] ?? ''}',
                  image: f['affiche'],
                  badges: f['badges'],
                  vu: f['vu'] == true,
                  avance: (f['avance'] ?? 0).toDouble(),
                  onTap: () => ouvrir(context, FicheFilm(id: f['id']), recharger),
                ),
            ],
          ),
          Rangee(
            titre: 'Séries mises à jour',
            enfants: [
              for (final s in series)
                Affiche(
                  titre: s['titre'],
                  sousTitre: '${s['saisons']} saison${s['saisons'] > 1 ? 's' : ''}',
                  image: s['affiche'],
                  pastille: s['a_voir'] > 0 && s['a_voir'] < s['episodes'] ? '${s['a_voir']} à voir' : null,
                  onTap: () => ouvrir(context, FicheSerie(id: s['id']), recharger),
                ),
            ],
          ),
        ]);
      },
    );
  }
}

class _Bandeau extends StatelessWidget {
  final Map<String, dynamic> film;
  final VoidCallback auRetour;
  const _Bandeau({required this.film, required this.auRetour});

  @override
  Widget build(BuildContext context) {
    final h = MediaQuery.of(context).size.height * 0.55;
    return SizedBox(
      height: h.clamp(360, 640),
      child: Stack(fit: StackFit.expand, children: [
        ImageReseau(film['fond']),
        const DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.bottomCenter,
              end: Alignment.topCenter,
              colors: [Couleurs.fond, Color(0x990D0E12), Colors.transparent],
              stops: [0, 0.45, 1],
            ),
          ),
        ),
        const DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(colors: [Color(0xCC0D0E12), Colors.transparent], stops: [0, 0.6]),
          ),
        ),
        Positioned(
          left: 40,
          bottom: 30,
          right: 40,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('NOUVEAU SUR LE NAS', style: TextStyle(color: Couleurs.ambre, fontWeight: FontWeight.w800, letterSpacing: 2, fontSize: 12)),
            const SizedBox(height: 8),
            Text(film['titre'], style: const TextStyle(fontSize: 46, fontWeight: FontWeight.w800, height: 1.05)),
            const SizedBox(height: 12),
            Badges(film['badges']),
            const SizedBox(height: 20),
            Row(children: [
              FilledButton.icon(
                onPressed: () => ouvrir(context, FicheFilm(id: film['id'], lancer: true), auRetour),
                icon: const Icon(Icons.play_arrow_rounded),
                label: const Text('Lecture'),
              ),
              const SizedBox(width: 12),
              OutlinedButton.icon(
                onPressed: () => ouvrir(context, FicheFilm(id: film['id']), auRetour),
                icon: const Icon(Icons.info_outline),
                label: const Text('Plus d\'infos'),
              ),
            ]),
          ]),
        ),
      ]),
    );
  }
}

class _CarteReprise extends StatelessWidget {
  final Map<String, dynamic> r;
  final VoidCallback auRetour;
  const _CarteReprise(this.r, {required this.auRetour});

  @override
  Widget build(BuildContext context) {
    final duree = (r['duree'] ?? 0).toDouble();
    final pos = (r['position'] ?? 0).toDouble();
    return SizedBox(
      width: 300,
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Carte(
          onTap: () => ouvrir(context, EcranLecteur(fichierId: r['fichier_id'], depuisDebut: r['suivant'] == true), auRetour),
          child: AspectRatio(
            aspectRatio: 16 / 9,
            child: Stack(fit: StackFit.expand, children: [
              ImageReseau(r['image']),
              const DecoratedBox(
                decoration: BoxDecoration(gradient: LinearGradient(begin: Alignment.bottomCenter, end: Alignment.center, colors: [Colors.black87, Colors.transparent])),
              ),
              const Center(child: Icon(Icons.play_circle_fill_rounded, size: 52, color: Colors.white70)),
              if (r['suivant'] == true)
                Positioned(
                  left: 8,
                  top: 8,
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                    decoration: BoxDecoration(color: Couleurs.ambre, borderRadius: BorderRadius.circular(4)),
                    child: const Text('ÉPISODE SUIVANT', style: TextStyle(color: Colors.black, fontSize: 10, fontWeight: FontWeight.w800)),
                  ),
                ),
              if (duree > 0 && pos > 0) Positioned(left: 0, right: 0, bottom: 0, child: BarreAvance(pos / duree)),
            ]),
          ),
        ),
        const SizedBox(height: 8),
        Text(r['titre'] ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600)),
        Text(
          [
            if ((r['detail'] ?? '') != '') r['detail'],
            if (duree > 0 && pos > 0) 'encore ${horlogeCourte(duree - pos)}',
          ].join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontSize: 12, color: Couleurs.texteDoux),
        ),
      ]),
    );
  }
}

String horlogeCourte(double s) => duree(s);
