// Lecture : BD, mangas, comics et webtoons de la bibliothèque Calibre du NAS.
// La bibliothèque (Reprendre la lecture + séries) et la fiche d'une série (tomes, avancée).

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'liseuse.dart';

const _genres = {'manga': 'Mangas', 'bd': 'BD', 'comics': 'Comics', 'webtoon': 'Webtoons', 'livre': 'Livres'};
const _genresUn = {'manga': 'Manga', 'bd': 'BD', 'comics': 'Comics', 'webtoon': 'Webtoon', 'livre': 'Livre'};

/// « Tome 3 » (ou le titre s'il n'y a pas de numéro).
String nomTome(Map<String, dynamic> l) {
  final t = (l['tome'] ?? 0) as num;
  if (t <= 0) return '${l['titre']}';
  return 'Tome ${t == t.roundToDouble() ? t.toInt() : t}';
}

/// Où en est le profil dans un tome : « Page 47 sur 224 », « Lu », « Pas commencé ».
String avanceeTome(Map<String, dynamic> l) {
  if (l['fini'] == true) return 'Lu';
  final p = (l['page'] ?? 0) as int, n = (l['pages'] ?? 0) as int;
  if (p > 0 && n > 0) return 'Page ${p + 1} sur $n';
  return 'Pas commencé';
}

double _avance(Map<String, dynamic> l) {
  final p = (l['page'] ?? 0) as int, n = (l['pages'] ?? 0) as int;
  return n > 1 && l['fini'] != true ? (p + 1) / n : 0;
}

Future<void> lireTome(BuildContext context, int id, [VoidCallback? auRetour]) =>
    ouvrir(context, EcranLiseuse(livreId: id), auRetour);

class EcranLecture extends StatefulWidget {
  const EcranLecture({super.key});
  @override
  State<EcranLecture> createState() => _EcranLectureState();
}

class _EcranLectureState extends State<EcranLecture> {
  String _filtre = 'tout';

  @override
  Widget build(BuildContext context) {
    return Chargeur<Map<String, dynamic>>(
      charger: () async => await Api.i.get('/api/lecture') as Map<String, dynamic>,
      construire: (context, d, recharger) {
        final genres = (d['genres'] as List).cast<String>();
        final reprendre = (d['reprendre'] as List).cast<Map<String, dynamic>>();
        final series = (d['series'] as List).cast<Map<String, dynamic>>().where((s) => _filtre == 'tout' || s['genre'] == _filtre).toList();
        return CustomScrollView(slivers: [
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(40, 34, 40, 6),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                const Text('Lecture', style: TextStyle(fontSize: 32, fontWeight: FontWeight.w800)),
                if (genres.length > 1) ...[
                  const SizedBox(height: 14),
                  Wrap(spacing: 10, runSpacing: 8, children: [
                    for (final g in ['tout', ...genres])
                      ChoiceChip(
                        label: Text(g == 'tout' ? 'Tout' : _genres[g] ?? g),
                        selected: _filtre == g,
                        showCheckmark: false,
                        onSelected: (_) => setState(() => _filtre = g),
                        backgroundColor: Colors.white.withValues(alpha: 0.08),
                        selectedColor: Couleurs.ambre,
                        labelStyle: TextStyle(fontWeight: FontWeight.w600, color: _filtre == g ? const Color(0xFF1A1206) : Couleurs.texteDoux),
                        side: BorderSide(color: Colors.white.withValues(alpha: 0.14)),
                        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
                      ),
                  ]),
                ],
              ]),
            ),
          ),
          if (reprendre.isNotEmpty && _filtre == 'tout') ...[
            _titre('Reprendre la lecture'),
            SliverToBoxAdapter(
              child: SizedBox(
                height: 176,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.symmetric(horizontal: 37, vertical: 4),
                  itemCount: reprendre.length,
                  separatorBuilder: (_, __) => const SizedBox(width: 18),
                  itemBuilder: (_, i) => _CarteReprendre(reprendre[i], autofocus: i == 0, onTap: () => lireTome(context, reprendre[i]['id'], recharger)),
                ),
              ),
            ),
          ],
          _titre('Séries'),
          if (series.isEmpty)
            const SliverToBoxAdapter(
              child: Padding(
                padding: EdgeInsets.symmetric(horizontal: 40),
                child: Text('Rien ici pour le moment. Ajoute des BD dans Calibre, puis « Actualiser ».', style: TextStyle(color: Couleurs.texteDoux)),
              ),
            ),
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(37, 0, 37, 40),
            sliver: SliverGrid.builder(
              gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                maxCrossAxisExtent: 200,
                mainAxisSpacing: 22,
                crossAxisSpacing: 20,
                childAspectRatio: 0.565,
              ),
              itemCount: series.length,
              itemBuilder: (_, i) {
                final s = series[i];
                final tomes = s['tomes'] as int, lus = s['lus'] as int;
                return Affiche(
                  titre: s['titre'],
                  sousTitre: [
                    _genresUn[s['genre']] ?? '',
                    '$tomes tome${tomes > 1 ? 's' : ''}',
                    if (s['en_cours'] == true) 'en cours' else if (lus > 0 && lus < tomes) '$lus lu${lus > 1 ? 's' : ''}',
                  ].where((x) => x.isNotEmpty).join(' · '),
                  image: s['couverture'],
                  largeur: double.infinity,
                  vu: lus == tomes,
                  onTap: () => ouvrir(context, FicheLecture(cle: s['cle']), recharger),
                );
              },
            ),
          ),
        ]);
      },
    );
  }

  Widget _titre(String t) => SliverToBoxAdapter(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(40, 22, 40, 12),
          child: Text(t, style: const TextStyle(fontSize: 21, fontWeight: FontWeight.w700)),
        ),
      );
}

/// Carte large de « Reprendre la lecture » : couverture, série, page, bouton Continuer.
class _CarteReprendre extends StatelessWidget {
  final Map<String, dynamic> l;
  final VoidCallback onTap;
  final bool autofocus;
  const _CarteReprendre(this.l, {required this.onTap, this.autofocus = false});

  @override
  Widget build(BuildContext context) {
    final genre = (_genresUn[l['genre']] ?? '').toUpperCase();
    return SizedBox(
      width: 420,
      child: Carte(
        rayon: 18,
        autofocus: autofocus,
        onTap: onTap,
        onActif: () => ambiance.value = l['couverture'],
        child: Container(
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            color: Colors.white.withValues(alpha: 0.07),
            border: Border.all(color: Colors.white.withValues(alpha: 0.10)),
            borderRadius: BorderRadius.circular(18),
          ),
          child: Row(children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(10),
              child: SizedBox(width: 98, height: 147, child: ImageReseau(l['couverture'])),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.center, children: [
                Text('$genre · ${nomTome(l).toUpperCase()}',
                    maxLines: 1, overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: Couleurs.ambre, fontSize: 11.5, fontWeight: FontWeight.w800, letterSpacing: 1.2)),
                const SizedBox(height: 4),
                Text('${l['serie']}', maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 19, fontWeight: FontWeight.w700)),
                const SizedBox(height: 4),
                Text(avanceeTome(l), style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13)),
                const SizedBox(height: 10),
                BarreAvance(_avance(l)),
                const SizedBox(height: 12),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 7),
                  decoration: BoxDecoration(color: Couleurs.ambre, borderRadius: BorderRadius.circular(9)),
                  child: const Row(mainAxisSize: MainAxisSize.min, children: [
                    Icon(Icons.play_arrow_rounded, size: 18, color: Color(0xFF1A1206)),
                    SizedBox(width: 4),
                    Text('Continuer', style: TextStyle(color: Color(0xFF1A1206), fontWeight: FontWeight.w700, fontSize: 14)),
                  ]),
                ),
              ]),
            ),
          ]),
        ),
      ),
    );
  }
}

/// Fiche d'une série : couverture, résumé, Continuer / Recommencer / Marquer comme lu, et les tomes.
class FicheLecture extends StatelessWidget {
  final String cle;
  const FicheLecture({super.key, required this.cle});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Chargeur<Map<String, dynamic>>(
        charger: () async => await Api.i.get('/api/lecture/series/${Uri.encodeComponent(cle)}') as Map<String, dynamic>,
        construire: (context, s, recharger) {
          final livres = (s['livres'] as List).cast<Map<String, dynamic>>();
          final suivant = s['suivant'] as Map<String, dynamic>;
          final toutLu = livres.every((l) => l['fini'] == true);
          final commence = suivant['commence'] == true && suivant['fini'] != true;
          final infos = [
            if ((s['auteurs'] as List).isNotEmpty) (s['auteurs'] as List).join(', '),
            if ((s['editeur'] ?? '') != '') s['editeur'],
            if ((s['annee'] ?? 0) > 0) '${s['annee']}',
            '${livres.length} tome${livres.length > 1 ? 's' : ''}',
          ];
          final etroit = MediaQuery.sizeOf(context).width < 760;
          final couverture = ClipRRect(
            borderRadius: BorderRadius.circular(16),
            child: SizedBox(width: etroit ? 150 : 240, child: AspectRatio(aspectRatio: 2 / 3, child: ImageReseau(s['couverture']))),
          );

          Future<void> marquer(List<Map<String, dynamic>> l, bool lu) async {
            final p = Api.i.profil;
            if (p == null) return;
            await Api.i.post('/api/lecture/lu', {'profil_id': p.id, 'livres': [for (final x in l) x['id']], 'lu': lu});
            recharger();
          }

          final infosCol = Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
            Text('${(_genresUn[s['genre']] ?? '').toUpperCase()}${s['genre'] == 'manga' ? ' · SENS DE LECTURE JAPONAIS' : ''}',
                style: const TextStyle(color: Couleurs.ambre, fontWeight: FontWeight.w800, letterSpacing: 2, fontSize: 11.5)),
            const SizedBox(height: 6),
            Text(s['titre'], style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800, height: 1.05)),
            const SizedBox(height: 10),
            Text(infos.join('  ·  '), style: const TextStyle(color: Colors.white70, fontSize: 15)),
            if ((s['resume'] ?? '') != '') ...[
              const SizedBox(height: 14),
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 680),
                child: Text(s['resume'], maxLines: 6, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 15, height: 1.45, color: Color(0xFFD4D4DA))),
              ),
            ],
            const SizedBox(height: 20),
            Wrap(spacing: 12, runSpacing: 12, children: [
              FilledButton.icon(
                autofocus: true,
                onPressed: () => lireTome(context, suivant['id'], recharger),
                icon: const Icon(Icons.play_arrow_rounded),
                label: Text(commence
                    ? 'Continuer · ${nomTome(suivant).toLowerCase()}, page ${(suivant['page'] as int) + 1}'
                    : (livres.length > 1 ? 'Lire · ${nomTome(suivant).toLowerCase()}' : 'Lire')),
              ),
              if (commence)
                OutlinedButton.icon(
                  onPressed: () => marquer([suivant], false),
                  icon: const Icon(Icons.replay_rounded),
                  label: const Text('Recommencer'),
                ),
              OutlinedButton.icon(
                onPressed: () => marquer(livres, !toutLu),
                icon: Icon(toutLu ? Icons.remove_done_rounded : Icons.done_all_rounded),
                label: Text(toutLu ? 'Marquer comme non lu' : (livres.length > 1 ? 'Tout marquer comme lu' : 'Marquer comme lu')),
              ),
            ]),
          ]);

          return Stack(children: [
            Positioned.fill(child: FondFlou(s['couverture'])),
            CustomScrollView(slivers: [
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(28, 22, 28, 0),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop()),
                  ),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(40, 18, 40, 0),
                  child: etroit
                      ? Column(crossAxisAlignment: CrossAxisAlignment.start, children: [couverture, const SizedBox(height: 20), infosCol])
                      : Row(crossAxisAlignment: CrossAxisAlignment.start, children: [couverture, const SizedBox(width: 36), Expanded(child: infosCol)]),
                ),
              ),
              const SliverToBoxAdapter(
                  child: Padding(
                    padding: EdgeInsets.fromLTRB(40, 30, 40, 12),
                    child: Text('Tomes', style: TextStyle(fontSize: 21, fontWeight: FontWeight.w700)),
                  ),
                ),
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(37, 0, 37, 40),
                sliver: SliverGrid.builder(
                  gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                    maxCrossAxisExtent: 170,
                    mainAxisSpacing: 20,
                    crossAxisSpacing: 18,
                    childAspectRatio: 0.56,
                  ),
                  itemCount: livres.length,
                  itemBuilder: (_, i) {
                    final l = livres[i];
                    return Affiche(
                      titre: nomTome(l),
                      sousTitre: avanceeTome(l),
                      image: l['couverture'],
                      largeur: double.infinity,
                      vu: l['fini'] == true,
                      avance: _avance(l),
                      onTap: () => lireTome(context, l['id'], recharger),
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
