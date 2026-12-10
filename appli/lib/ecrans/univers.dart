// Un univers (ex. l'Univers Marvel) : ses parties (Saga de l'Infini, Saga du Multivers) dans l'ordre,
// films et séries mêlés, en ordre de sortie ou en ordre chronologique de l'histoire.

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
import 'fiche_serie.dart';

class EcranUnivers extends StatefulWidget {
  final String id;
  const EcranUnivers({super.key, required this.id});
  @override
  State<EcranUnivers> createState() => _EcranUniversState();
}

class _EcranUniversState extends State<EcranUnivers> {
  String _ordre = 'sortie';

  @override
  void initState() {
    super.initState();
    SharedPreferences.getInstance().then((p) {
      final o = p.getString('ordre_univers');
      if (o != null && mounted) setState(() => _ordre = o);
    });
  }

  void _changerOrdre(String o) {
    setState(() => _ordre = o);
    SharedPreferences.getInstance().then((p) => p.setString('ordre_univers', o));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Chargeur<Map<String, dynamic>>(
        key: ValueKey(_ordre),
        charger: () async {
          final u = await Api.i.get('/api/univers/${widget.id}', {'ordre': _ordre}) as Map<String, dynamic>;
          // Où en sont les demandes de ce qui manque (Jellyseerr).
          Demandes.i.charger([
            for (final p in (u['parties'] as List))
              for (final e in (p['elements'] as List))
                if (e['present'] != true) ((e['type'] == 'serie' ? 'serie' : 'film'), (e['tmdb'] as num).toInt()),
          ]);
          return u;
        },
        construire: (context, u, recharger) {
          final parties = (u['parties'] as List).cast<Map<String, dynamic>>();
          final chronoPossible = parties.any((p) => p['chrono_possible'] == true);
          return Stack(children: [
            Positioned.fill(child: FondFlou(u['fond'])),
            CustomScrollView(controller: ScrollController(initialScrollOffset: (essaiNombre('defiler') ?? 0).toDouble()), slivers: [
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(30),
                    child: SizedBox(
                      height: 300,
                      child: Stack(fit: StackFit.expand, children: [
                        FondEntier(u['fond']),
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
                              if (await personnaliserGroupe(context, route: 'univers', id: widget.id) == true) recharger();
                            },
                          ),
                        ),
                        Positioned(
                          left: 28,
                          bottom: 28,
                          right: 28,
                          child: Align(
                            alignment: Alignment.bottomLeft,
                            child: Verre(
                              padding: const EdgeInsets.all(24),
                              child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                                const Text('UNIVERS',
                                    style: TextStyle(color: Couleurs.ambre, fontWeight: FontWeight.w800, letterSpacing: 3, fontSize: 12)),
                                const SizedBox(height: 6),
                                Text(u['nom'], style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800, height: 1.05)),
                                if ((u['description'] ?? '') != '') ...[
                                  const SizedBox(height: 8),
                                  ConstrainedBox(
                                    constraints: const BoxConstraints(maxWidth: 620),
                                    child: Text(u['description'], style: const TextStyle(color: Colors.white70, height: 1.4)),
                                  ),
                                ],
                                if (chronoPossible) ...[
                                  const SizedBox(height: 16),
                                  SegmentedButton<String>(
                                    segments: const [
                                      ButtonSegment(value: 'sortie', label: Text('Ordre de sortie'), icon: Icon(Icons.event_rounded)),
                                      ButtonSegment(value: 'chrono', label: Text("Ordre de l'histoire"), icon: Icon(Icons.timeline_rounded)),
                                    ],
                                    selected: {_ordre},
                                    showSelectedIcon: false,
                                    onSelectionChanged: (s) => _changerOrdre(s.first),
                                  ),
                                ],
                              ]),
                            ),
                          ),
                        ),
                      ]),
                    ),
                  ),
                ),
              ),
              for (final p in parties) ...[
                SliverToBoxAdapter(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(40, 30, 40, 14),
                    child: Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
                      Flexible(child: Text(p['nom'], style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w800))),
                      const SizedBox(width: 14),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 4),
                        child: Text(
                          [if ((p['sous_titre'] ?? '') != '') p['sous_titre'], '${p['presents']} sur ${p['total']} sur le NAS'].join('  ·  '),
                          style: const TextStyle(color: Couleurs.texteDoux),
                        ),
                      ),
                      const Spacer(),
                      _toutDemander(context, p),
                    ]),
                  ),
                ),
                SliverPadding(
                  padding: const EdgeInsets.symmetric(horizontal: 37),
                  sliver: SliverGrid.builder(
                    gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                      maxCrossAxisExtent: 200,
                      mainAxisSpacing: 22,
                      crossAxisSpacing: 20,
                      childAspectRatio: 0.565,
                    ),
                    itemCount: (p['elements'] as List).length,
                    itemBuilder: (_, i) => _carte(context, (p['elements'] as List)[i] as Map<String, dynamic>, i + 1, recharger),
                  ),
                ),
              ],
              const SliverToBoxAdapter(child: SizedBox(height: 48)),
            ]),
          ]);
        },
      ),
    );
  }

  /// « Demander les N manquants » d'une partie (seulement s'il en reste à demander).
  Widget _toutDemander(BuildContext context, Map<String, dynamic> p) {
    if (!Demandes.i.actif) return const SizedBox.shrink();
    return ValueListenableBuilder(
      valueListenable: Demandes.i.etats,
      builder: (context, _, __) {
        final manquants = <(String, int, String)>[
          for (final e in (p['elements'] as List).cast<Map<String, dynamic>>())
            if (e['present'] != true && Demandes.i.etat(e['type'] == 'serie' ? 'serie' : 'film', (e['tmdb'] as num).toInt()) == null)
              (e['type'] == 'serie' ? 'serie' : 'film', (e['tmdb'] as num).toInt(), '${e['titre']}'),
        ];
        if (manquants.isEmpty) return const SizedBox.shrink();
        return TextButton.icon(
          onPressed: () => Demandes.i.demanderTous(context, p['nom'], manquants),
          icon: const Icon(Icons.download_rounded),
          label: Text('Demander les ${manquants.length} manquant${manquants.length > 1 ? 's' : ''}'),
        );
      },
    );
  }

  Widget _carte(BuildContext context, Map<String, dynamic> e, int rang, VoidCallback recharger) {
    if (e['present'] != true) {
      // Pas sur le NAS : l'affiche dit où en est la demande, et un clic propose de demander.
      final genre = e['type'] == 'serie' ? 'serie' : 'film';
      final tmdb = (e['tmdb'] as num).toInt();
      return ValueListenableBuilder(
        valueListenable: Demandes.i.etats,
        builder: (context, _, __) => _affiche(context, e, rang, recharger,
            etatDemande: Demandes.texte(Demandes.i.etat(genre, tmdb)),
            demander: () => Demandes.i.proposer(context, genre: genre, tmdb: tmdb, titre: '${e['titre']}', annee: e['annee'] as int?)),
      );
    }
    return _affiche(context, e, rang, recharger);
  }

  Widget _affiche(BuildContext context, Map<String, dynamic> e, int rang, VoidCallback recharger, {String? etatDemande, VoidCallback? demander}) {
    final present = e['present'] == true;
    final serie = e['type'] == 'serie';
    final aVenir = e['a_venir'] == true;
    final aVoir = (e['a_voir'] ?? 0) as int;
    return Affiche(
      titre: '$rang. ${e['titre']}',
      sousTitre: [
        if ((e['annee'] ?? 0) > 0) '${e['annee']}',
        if (serie) 'Série',
        if (aVenir) 'À venir',
      ].join(' · '),
      image: e['affiche'],
      fond: e['fond'],
      badges: present ? e['badges'] as Map<String, dynamic>? : null,
      vu: present && e['vu'] == true,
      avance: ((e['avance'] ?? 0) as num).toDouble(),
      pastille: present && serie && aVoir > 0 && aVoir < (e['episodes'] ?? 0) ? '$aVoir à voir' : null,
      grise: !present,
      texteGrise: etatDemande ?? (aVenir ? 'Pas encore sorti' : 'Pas sur le NAS'),
      largeur: double.infinity,
      onTap: present ? () => ouvrir(context, serie ? FicheSerie(id: e['id']) : FicheFilm(id: e['id']), recharger) : demander,
    );
  }
}
