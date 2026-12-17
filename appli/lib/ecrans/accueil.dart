// Accueil : grand bandeau, « Reprendre », films ajoutés, séries mises à jour.

import 'dart:io';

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
        if (vedette != null && ambiance.value == null) {
          final f = vedette['fond'];
          WidgetsBinding.instance.addPostFrameCallback((_) => ambiance.value = f);
        }
        return ListView(padding: const EdgeInsets.only(bottom: 40), children: [
          if (vedette != null) _Bandeau(film: vedette, auRetour: recharger),
          if (vedette == null) const SizedBox(height: 30),
          Rangee(
            titre: 'Reprendre',
            hauteur: 316,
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
                  fond: f['fond'],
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
                  fond: s['fond'],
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
    final h = (MediaQuery.of(context).size.height * 0.58).clamp(380.0, 620.0);
    return Padding(
      padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
      child: SizedBox(
        height: h,
        child: ClipRRect(
          borderRadius: BorderRadius.circular(30),
          child: Stack(fit: StackFit.expand, children: [
            FondEntier(film['fond']),
            Positioned(
              left: 28,
              bottom: 28,
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 580),
                child: Verre(
                  padding: const EdgeInsets.all(30),
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                    const Text('NOUVEAU SUR LE NAS',
                        style: TextStyle(color: Couleurs.ambre, fontWeight: FontWeight.w800, letterSpacing: 3, fontSize: 12)),
                    const SizedBox(height: 10),
                    Text(film['titre'], style: const TextStyle(fontSize: 44, fontWeight: FontWeight.w800, height: 1.05)),
                    const SizedBox(height: 10),
                    Text(
                      [
                        if ((film['annee'] ?? 0) > 0) '${film['annee']}',
                        if ((film['genres'] ?? '') != '') film['genres'],
                      ].join(' · '),
                      style: const TextStyle(color: Colors.white70),
                    ),
                    const SizedBox(height: 14),
                    Badges(film['badges']),
                    const SizedBox(height: 22),
                    Wrap(spacing: 12, runSpacing: 12, children: [
                      FilledButton.icon(
                        autofocus: Platform.isAndroid, // télé : on arrive sur « Lecture »
                        onPressed: () => ouvrir(context, FicheFilm(id: film['id'], lancer: true), auRetour),
                        icon: const Icon(Icons.play_arrow_rounded),
                        label: const Text('Lecture'),
                      ),
                      FilledButton.tonalIcon(
                        style: FilledButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                        onPressed: () => ouvrir(context, FicheFilm(id: film['id']), auRetour),
                        icon: const Icon(Icons.info_outline),
                        label: const Text("Plus d'infos"),
                      ),
                    ]),
                  ]),
                ),
              ),
            ),
          ]),
        ),
      ),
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
      width: 320,
      child: Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
        _BoutonRetirer(onPressed: () => _retirer(context)),
        const SizedBox(height: 4),
        Carte(
        rayon: 20,
        onActif: () {
          if ((r['fond'] ?? '') != '') ambiance.value = r['fond'];
        },
        onTap: () => ouvrir(context, EcranLecteur(fichierId: r['fichier_id'], depuisDebut: r['suivant'] == true), auRetour),
        child: Container(
          padding: const EdgeInsets.all(8),
          decoration: BoxDecoration(
            color: Colors.white.withValues(alpha: 0.07),
            border: Border.all(color: Colors.white.withValues(alpha: 0.10)),
            borderRadius: BorderRadius.circular(20),
          ),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        ClipRRect(
          borderRadius: BorderRadius.circular(14),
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
        Padding(padding: const EdgeInsets.symmetric(horizontal: 4), child: Text(r['titre'] ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700))),
        Padding(padding: const EdgeInsets.fromLTRB(4, 1, 4, 3), child: Text(
          [
            if ((r['detail'] ?? '') != '') r['detail'],
            if (duree > 0 && pos > 0) 'encore ${horlogeCourte(duree - pos)}',
          ].join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontSize: 12, color: Couleurs.texteDoux),
        )),
      ]),
        ),
      ),
      ]),
    );
  }

  /// Retirer de « Reprendre » : la position est oubliée (remise à 0) ; rien n'est marqué vu.
  /// Pour l'épisode suivant d'une série, c'est cet épisode qui reçoit une position 0 : la série disparaît
  /// de la rangée jusqu'à la prochaine lecture.
  Future<void> _retirer(BuildContext context) async {
    final titre = [r['titre'] ?? '', if ((r['detail'] ?? '') != '') '${r['detail']}'.split(' · ').first].join(' · ');
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Retirer de « Reprendre » ?'),
        content: Text(r['suivant'] == true
            ? '« $titre » ne sera plus proposé ici. Il reviendra dès que tu relanceras la série.'
            : '« $titre » ne sera plus proposé ici, et l’endroit où tu t’étais arrêté sera oublié.'),
        actions: [
          TextButton(autofocus: true, onPressed: () => Navigator.of(c).pop(false), child: const Text('Annuler')),
          FilledButton(onPressed: () => Navigator.of(c).pop(true), child: const Text('Retirer')),
        ],
      ),
    );
    if (ok != true) return;
    await Api.i.progression(r['fichier_id'] as int, 0, (r['duree'] ?? 0).toDouble());
    auRetour();
  }
}

/// Petite croix ronde, discrète, bien visible quand elle a le focus (télécommande) ou au survol.
class _BoutonRetirer extends StatelessWidget {
  final VoidCallback onPressed;
  const _BoutonRetirer({required this.onPressed});

  @override
  Widget build(BuildContext context) => SizedBox(
        width: 30,
        height: 30,
        child: IconButton(
          tooltip: 'Retirer de « Reprendre »',
          padding: EdgeInsets.zero,
          iconSize: 18,
          style: ButtonStyle(
            backgroundColor: WidgetStateProperty.resolveWith((e) =>
                e.contains(WidgetState.focused) || e.contains(WidgetState.hovered) ? Couleurs.ambre : Colors.white.withValues(alpha: 0.10)),
            foregroundColor: WidgetStateProperty.resolveWith((e) =>
                e.contains(WidgetState.focused) || e.contains(WidgetState.hovered) ? Colors.black : Colors.white70),
          ),
          onPressed: onPressed,
          icon: const Icon(Icons.close_rounded),
        ),
      );
}

String horlogeCourte(double s) => duree(s);
