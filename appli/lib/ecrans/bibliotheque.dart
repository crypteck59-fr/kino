// Grilles : tous les films (avec tri), toutes les séries, les sagas, et une saga ouverte.

import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api.dart';
import '../demandes.dart';
import '../essai.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'perso.dart';
import 'fiche_film.dart';
import 'univers.dart';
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
  bool _regrouper = true; // les films d'une même saga (007, Harry Potter…) dans une seule carte
  static const _tris = {'ajout': 'Ajout récent', 'titre': 'Titre', 'annee': 'Année', 'note': 'Note'};

  @override
  void initState() {
    super.initState();
    _tri = essai['tri'] ?? _tri; // essais : ouvrir la grille avec un tri donné
    SharedPreferences.getInstance().then((p) {
      final v = p.getBool('regrouper_sagas');
      if (v != null && mounted) setState(() => _regrouper = v);
    });
  }

  void _changerRegroupement(bool v) {
    setState(() => _regrouper = v);
    SharedPreferences.getInstance().then((p) => p.setBool('regrouper_sagas', v));
  }

  /// Remplace les films d'une saga (au moins 2 sur le NAS) par une seule carte,
  /// placée là où arrive le premier de ses films dans le tri choisi.
  static List<Map<String, dynamic>> _grouper(List films, List sagas, List univers) {
    // Un film d'un univers (Marvel…) va dans la carte de l'univers, avant même sa saga.
    final dansUnivers = <int, Map<String, dynamic>>{};
    for (final u in univers.cast<Map<String, dynamic>>()) {
      for (final id in (u['films'] as List? ?? [])) {
        dansUnivers[id as int] = u;
      }
    }
    final universMis = <String>{};
    final parSaga = <int, List<Map<String, dynamic>>>{};
    for (final f in films.cast<Map<String, dynamic>>()) {
      final id = f['saga_id'];
      if (dansUnivers.containsKey(f['id'])) continue;
      if (id is int && id > 0) parSaga.putIfAbsent(id, () => []).add(f);
    }
    final infos = {for (final s in sagas.cast<Map<String, dynamic>>()) s['id'] as int: s};
    final dejaMise = <int>{};
    final sortie = <Map<String, dynamic>>[];
    for (final f in films.cast<Map<String, dynamic>>()) {
      final u = dansUnivers[f['id']];
      if (u != null && (u['films'] as List).length >= 2) {
        if (universMis.add(u['id'])) {
          sortie.add({
            'univers': true,
            'id': u['id'],
            'titre': u['nom'],
            'affiche': u['affiche'],
            'fond': u['fond'],
            'nombre': u['presents'],
          });
        }
        continue;
      }
      final id = f['saga_id'];
      final groupe = id is int ? parSaga[id] : null;
      if (groupe == null || groupe.length < 2 || infos[id] == null) {
        sortie.add(f);
        continue;
      }
      if (!dejaMise.add(id)) continue;
      final s = infos[id]!;
      sortie.add({
        'saga': true,
        'id': id,
        'titre': s['nom'],
        'affiche': (s['affiche'] ?? '') != '' ? s['affiche'] : groupe.first['affiche'],
        'fond': (s['fond'] ?? '') != '' ? s['fond'] : groupe.first['fond'],
        'nombre': groupe.length,
        'vu': groupe.every((g) => g['vu'] == true),
      });
    }
    return sortie;
  }

  @override
  Widget build(BuildContext context) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _entete(
        'Films',
        Row(mainAxisSize: MainAxisSize.min, children: [
          Tooltip(
            message: "Les films d'une même saga (007, Harry Potter…) dans une seule carte",
            child: FilterChip(
              label: const Text('Regrouper les sagas'),
              selected: _regrouper,
              onSelected: _changerRegroupement,
              backgroundColor: Colors.white.withValues(alpha: 0.08),
              selectedColor: Couleurs.ambre.withValues(alpha: 0.30),
              side: BorderSide(color: Colors.white.withValues(alpha: 0.14)),
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
            ),
          ),
          const SizedBox(width: 14),
          SegmentedButton<String>(
            segments: [for (final e in _tris.entries) ButtonSegment(value: e.key, label: Text(e.value))],
            selected: {_tri},
            showSelectedIcon: false,
            onSelectionChanged: (s) => setState(() => _tri = s.first),
          ),
        ]),
      ),
      Expanded(
        child: Chargeur<List<Map<String, dynamic>>>(
          key: ValueKey('$_tri$_regrouper'),
          charger: () async {
            final films = await Api.i.get('/api/films', {'tri': _tri}) as List;
            if (!_regrouper) return films.cast<Map<String, dynamic>>();
            final sagas = await Api.i.get('/api/sagas') as List;
            final univers = await Api.i.get('/api/univers') as List;
            return _grouper(films, sagas, univers);
          },
          construire: (context, films, recharger) => GridView.builder(
            controller: ScrollController(initialScrollOffset: (essaiNombre('defiler') ?? 0).toDouble()),
            padding: const EdgeInsets.fromLTRB(37, 4, 37, 40),
            gridDelegate: _delegue,
            itemCount: films.length,
            itemBuilder: (_, i) {
              final f = films[i];
              if (f['univers'] == true) {
                return Affiche(
                  titre: f['titre'],
                  sousTitre: 'Univers · ${f['nombre']} titres',
                  image: f['affiche'],
                  fond: f['fond'],
                  largeur: double.infinity,
                  pastille: 'Univers',
                  onTap: () => ouvrir(context, EcranUnivers(id: f['id']), recharger),
                );
              }
              if (f['saga'] == true) {
                return Affiche(
                  titre: f['titre'],
                  sousTitre: 'Saga · ${f['nombre']} films',
                  image: f['affiche'],
                  fond: f['fond'],
                  largeur: double.infinity,
                  vu: f['vu'] == true,
                  pastille: f['vu'] == true ? null : '${f['nombre']} films',
                  onTap: () => ouvrir(context, EcranSaga(id: f['id']), recharger),
                );
              }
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
  final String? categorie; // ex. « mangas » : une catégorie à part du serveur
  final String titre;
  const GrilleSeries({super.key, this.categorie, this.titre = 'Séries'});
  @override
  Widget build(BuildContext context) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _entete(titre),
      Expanded(
        child: Chargeur<List>(
          charger: () async => await Api.i.get('/api/series', {'tri': 'titre', if (categorie != null) 'categorie': categorie!}) as List,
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
        child: Chargeur<List<Map<String, dynamic>>>(
          // Les univers (Marvel…) d'abord, puis les sagas de TMDB.
          charger: () async => [
            for (final u in (await Api.i.get('/api/univers') as List).cast<Map<String, dynamic>>()) {...u, 'univers': true},
            ...(await Api.i.get('/api/sagas') as List).cast<Map<String, dynamic>>(),
          ],
          construire: (context, sagas, recharger) => sagas.isEmpty
              ? const MessageErreur('Les sagas apparaissent quand le serveur a une clé TMDB.')
              : GridView.builder(
                  padding: const EdgeInsets.fromLTRB(37, 4, 37, 40),
                  gridDelegate: _delegue,
                  itemCount: sagas.length,
                  itemBuilder: (_, i) {
                    final s = sagas[i];
                    final univers = s['univers'] == true;
                    return Affiche(
                      titre: s['nom'],
                      sousTitre: univers ? 'Univers · ${s['presents']} sur ${s['total']} titres' : '${s['presents']} sur ${s['total']} films',
                      image: s['affiche'],
                      fond: s['fond'],
                      largeur: double.infinity,
                      pastille: univers ? 'Univers' : null,
                      onTap: () => ouvrir(context, univers ? EcranUnivers(id: s['id']) : EcranSaga(id: s['id']), recharger),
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

  /// « Demander les N manquants » (films absents pas encore demandés).
  Widget _toutDemander(BuildContext context, Map<String, dynamic> s) {
    if (!Demandes.i.actif) return const SizedBox.shrink();
    return ValueListenableBuilder(
      valueListenable: Demandes.i.etats,
      builder: (context, _, __) {
        final manquants = <(String, int, String)>[
          for (final f in (s['films'] as List).cast<Map<String, dynamic>>())
            if (f['film'] == null && ((f['tmdb_id'] ?? 0) as num) > 0 && Demandes.i.etat('film', (f['tmdb_id'] as num).toInt()) == null)
              ('film', (f['tmdb_id'] as num).toInt(), '${f['titre']}'),
        ];
        if (manquants.isEmpty) return const SizedBox.shrink();
        return Padding(
          padding: const EdgeInsets.only(top: 14),
          child: FilledButton.icon(
            onPressed: () => Demandes.i.demanderTous(context, s['nom'], manquants),
            icon: const Icon(Icons.download_rounded),
            label: Text(manquants.length == 1 ? 'Demander le film manquant' : 'Demander les ${manquants.length} manquants'),
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Chargeur<Map<String, dynamic>>(
        charger: () async {
          final s = await Api.i.get('/api/sagas/$id') as Map<String, dynamic>;
          // Où en sont les demandes des films absents (Jellyseerr).
          Demandes.i.charger([
            for (final f in (s['films'] as List))
              if (f['film'] == null && (f['tmdb_id'] ?? 0) > 0) ('film', (f['tmdb_id'] as num).toInt()),
          ]);
          return s;
        },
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
                      FondEntier(s['fond']),
                      Positioned(
                        left: 18,
                        top: 18,
                        child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop()),
                      ),
                        Positioned(
                          right: 18,
                          top: 18,
                          child: BoutonVerre(
                            icone: Icons.tune_rounded,
                            infobulle: 'Personnaliser (images)',
                            onPressed: () async {
                              if (await personnaliserGroupe(context, route: 'sagas', id: id) == true) recharger();
                            },
                          ),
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
                            _toutDemander(context, s),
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
                  final tmdb = ((f['tmdb_id'] ?? 0) as num).toInt();
                  // Absent du NAS : l'affiche dit où en est la demande, un clic propose de demander.
                  return ValueListenableBuilder(
                    valueListenable: Demandes.i.etats,
                    builder: (context, _, __) => Affiche(
                      titre: f['titre'],
                      sousTitre: '${f['annee'] ?? ''}',
                      image: present?['affiche'] ?? f['affiche'],
                      badges: present?['badges'],
                      vu: present?['vu'] == true,
                      largeur: double.infinity,
                      grise: present == null,
                      texteGrise: Demandes.texte(Demandes.i.etat('film', tmdb)) ?? 'Pas sur le NAS',
                      onTap: present != null
                          ? () => ouvrir(context, FicheFilm(id: present['id']), recharger)
                          : tmdb > 0
                              ? () => Demandes.i.proposer(context, genre: 'film', tmdb: tmdb, titre: '${f['titre']}', annee: f['annee'] as int?)
                              : null,
                    ),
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
