// Grilles : tous les films (avec tri), toutes les séries, les sagas, et une saga ouverte.

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'fiche_film.dart';
import 'fiche_serie.dart';

const _delegue = SliverGridDelegateWithMaxCrossAxisExtent(
  maxCrossAxisExtent: 200,
  mainAxisSpacing: 22,
  crossAxisSpacing: 20,
  childAspectRatio: 0.565,
);

Widget _entete(String titre, [Widget? droite]) => Padding(
      padding: const EdgeInsets.fromLTRB(40, 34, 40, 18),
      child: Row(children: [
        Text(titre, style: const TextStyle(fontSize: 32, fontWeight: FontWeight.w800)),
        const Spacer(),
        if (droite != null) droite,
      ]),
    );

class GrilleFilms extends StatefulWidget {
  const GrilleFilms({super.key});
  @override
  State<GrilleFilms> createState() => _GrilleFilmsState();
}

class _GrilleFilmsState extends State<GrilleFilms> {
  String _tri = 'ajout';
  static const _tris = {'ajout': 'Ajout récent', 'titre': 'Titre', 'annee': 'Année', 'note': 'Note'};

  @override
  Widget build(BuildContext context) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _entete(
        'Films',
        SegmentedButton<String>(
          segments: [for (final e in _tris.entries) ButtonSegment(value: e.key, label: Text(e.value))],
          selected: {_tri},
          showSelectedIcon: false,
          onSelectionChanged: (s) => setState(() => _tri = s.first),
        ),
      ),
      Expanded(
        child: Chargeur<List>(
          key: ValueKey(_tri),
          charger: () async => await Api.i.get('/api/films', {'tri': _tri}) as List,
          construire: (context, films, recharger) => GridView.builder(
            padding: const EdgeInsets.fromLTRB(37, 4, 37, 40),
            gridDelegate: _delegue,
            itemCount: films.length,
            itemBuilder: (_, i) {
              final f = films[i] as Map<String, dynamic>;
              return Affiche(
                titre: f['titre'],
                sousTitre: '${f['annee'] ?? ''}${f['versions'] > 1 ? ' · ${f['versions']} versions' : ''}',
                image: f['affiche'],
                badges: f['badges'],
                vu: f['vu'] == true,
                avance: (f['avance'] ?? 0).toDouble(),
                fond: f['fond'],
                largeur: double.infinity,
                onTap: () => ouvrir(context, FicheFilm(id: f['id']), recharger),
              );
            },
          ),
        ),
      ),
    ]);
  }
}

class GrilleSeries extends StatelessWidget {
  const GrilleSeries({super.key});
  @override
  Widget build(BuildContext context) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _entete('Séries'),
      Expanded(
        child: Chargeur<List>(
          charger: () async => await Api.i.get('/api/series', {'tri': 'titre'}) as List,
          construire: (context, series, recharger) => GridView.builder(
            padding: const EdgeInsets.fromLTRB(37, 4, 37, 40),
            gridDelegate: _delegue,
            itemCount: series.length,
            itemBuilder: (_, i) {
              final s = series[i] as Map<String, dynamic>;
              final aVoir = s['a_voir'] as int, total = s['episodes'] as int;
              return Affiche(
                titre: s['titre'],
                sousTitre: '${s['saisons']} saison${s['saisons'] > 1 ? 's' : ''} · $total épisode${total > 1 ? 's' : ''}',
                image: s['affiche'],
                fond: s['fond'],
                largeur: double.infinity,
                vu: aVoir == 0,
                pastille: aVoir > 0 && aVoir < total ? '$aVoir à voir' : null,
                onTap: () => ouvrir(context, FicheSerie(id: s['id']), recharger),
              );
            },
          ),
        ),
      ),
    ]);
  }
}

class GrilleSagas extends StatelessWidget {
  const GrilleSagas({super.key});
  @override
  Widget build(BuildContext context) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _entete('Sagas'),
      Expanded(
        child: Chargeur<List>(
          charger: () async => await Api.i.get('/api/sagas') as List,
          construire: (context, sagas, recharger) => sagas.isEmpty
              ? const MessageErreur('Les sagas apparaissent quand le serveur a une clé TMDB.')
              : GridView.builder(
                  padding: const EdgeInsets.fromLTRB(37, 4, 37, 40),
                  gridDelegate: _delegue,
                  itemCount: sagas.length,
                  itemBuilder: (_, i) {
                    final s = sagas[i] as Map<String, dynamic>;
                    return Affiche(
                      titre: s['nom'],
                      sousTitre: '${s['presents']} sur ${s['total']} films',
                      image: s['affiche'],
                      fond: s['fond'],
                      largeur: double.infinity,
                      vu: s['presents'] == s['total'],
                      onTap: () => ouvrir(context, EcranSaga(id: s['id']), recharger),
                    );
                  },
                ),
        ),
      ),
    ]);
  }
}

class EcranSaga extends StatelessWidget {
  final int id;
  const EcranSaga({super.key, required this.id});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Chargeur<Map<String, dynamic>>(
        charger: () async => await Api.i.get('/api/sagas/$id') as Map<String, dynamic>,
        construire: (context, s, recharger) {
          final films = (s['films'] as List).cast<Map<String, dynamic>>();
          return Stack(children: [
            Positioned.fill(child: FondFlou(s['fond'])),
            CustomScrollView(slivers: [
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(30),
                  child: SizedBox(
                    height: 340,
                    child: Stack(fit: StackFit.expand, children: [
                      ImageReseau(s['fond']),
                      Positioned(
                        left: 18,
                        top: 18,
                        child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop()),
                      ),
                      Positioned(
                        left: 28,
                        bottom: 28,
                        child: Verre(
                          padding: const EdgeInsets.all(24),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                            Text(s['nom'], style: const TextStyle(fontSize: 36, fontWeight: FontWeight.w800)),
                            const SizedBox(height: 6),
                            Text('${s['presents']} films sur ${s['total']} sur le NAS · ordre de sortie',
                                style: const TextStyle(color: Colors.white70)),
                          ]),
                        ),
                      ),
                    ]),
                  ),
                ),
              ),
            ),
            SliverPadding(
              padding: const EdgeInsets.fromLTRB(37, 10, 37, 40),
              sliver: SliverGrid.builder(
                gridDelegate: _delegue,
                itemCount: films.length,
                itemBuilder: (_, i) {
                  final f = films[i];
                  final present = f['film'] as Map<String, dynamic>?;
                  return Affiche(
                    titre: f['titre'],
                    sousTitre: '${f['annee'] ?? ''}',
                    image: present?['affiche'] ?? f['affiche'],
                    badges: present?['badges'],
                    vu: present?['vu'] == true,
                    largeur: double.infinity,
                    grise: present == null,
                    onTap: present == null ? null : () => ouvrir(context, FicheFilm(id: present['id']), recharger),
                  );
                },
              ),
            ),
          ]),
          ]);
        },
      ),
    );
  }
}
