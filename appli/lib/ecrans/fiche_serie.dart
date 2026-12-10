// Fiche d'une série : saisons, épisodes (présents, manquants, à venir), reprise.

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'lecteur.dart';

class FicheSerie extends StatefulWidget {
  final int id;
  const FicheSerie({super.key, required this.id});
  @override
  State<FicheSerie> createState() => _FicheSerieState();
}

class _FicheSerieState extends State<FicheSerie> {
  Map<String, dynamic>? _serie;
  String? _erreur;
  int? _saison; // numéro affiché

  @override
  void initState() {
    super.initState();
    _charger();
  }

  Future<void> _charger() async {
    try {
      final s = await Api.i.get('/api/series/${widget.id}') as Map<String, dynamic>;
      setState(() {
        _serie = s;
        _erreur = null;
        final saisons = (s['saisons'] as List).cast<Map<String, dynamic>>();
        if (_saison == null || !saisons.any((x) => x['numero'] == _saison)) {
          final prochain = _prochain(s);
          _saison = prochain?['saison'] ?? (saisons.isEmpty ? null : saisons.first['numero']);
        }
      });
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  static bool _vu(Map<String, dynamic> e) =>
      ((e['versions'] as List?) ?? []).any((v) => v['progression']?['vu'] == true);

  static double _position(Map<String, dynamic> e) {
    for (final v in (e['versions'] as List?) ?? []) {
      final p = v['progression'];
      if (p != null && (p['position'] ?? 0) > 0) return (p['position'] as num).toDouble();
    }
    return 0;
  }

  /// L'épisode à regarder : le premier présent et pas vu, après le dernier vu.
  static Map<String, dynamic>? _prochain(Map<String, dynamic> s) {
    final tous = [
      for (final sa in (s['saisons'] as List).cast<Map<String, dynamic>>())
        if (sa['numero'] != 0) ...(sa['episodes'] as List).cast<Map<String, dynamic>>(),
    ].where((e) => e['etat'] == 'present').toList();
    var dernierVu = -1;
    for (var i = 0; i < tous.length; i++) {
      if (_vu(tous[i]) || _position(tous[i]) > 0) dernierVu = i;
    }
    if (dernierVu >= 0 && !_vu(tous[dernierVu])) return tous[dernierVu]; // commencé
    if (dernierVu + 1 < tous.length) return tous[dernierVu + 1];
    return tous.isEmpty ? null : tous.first;
  }

  void _lire(Map<String, dynamic> e, {bool depuisDebut = false}) {
    final versions = (e['versions'] as List).cast<Map<String, dynamic>>();
    ouvrir(context, EcranLecteur(fichierId: versions.first['id'], depuisDebut: depuisDebut), _charger);
  }

  Future<void> _marquer(Map<String, dynamic> corps) async {
    await Api.i.post('/api/vu', {'profil_id': Api.i.profil!.id, ...corps});
    _charger();
  }

  @override
  Widget build(BuildContext context) {
    if (_erreur != null) return Scaffold(body: MessageErreur(_erreur!, onReessayer: _charger));
    if (_serie == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final s = _serie!;
    final saisons = (s['saisons'] as List).cast<Map<String, dynamic>>();
    final saison = saisons.where((x) => x['numero'] == _saison).firstOrNull;
    final episodes = (saison?['episodes'] as List? ?? []).cast<Map<String, dynamic>>();
    final prochain = _prochain(s);
    final infos = [
      if ((s['annee'] ?? 0) > 0) '${s['annee']}',
      '${saisons.length} saison${saisons.length > 1 ? 's' : ''}',
      if ((s['genres'] ?? '') != '') s['genres'],
      if ((s['statut'] ?? '') == 'Ended') 'Terminée',
      if ((s['statut'] ?? '') == 'Returning Series') 'En cours',
    ];

    return Scaffold(
      body: CustomScrollView(slivers: [
        SliverToBoxAdapter(
          child: SizedBox(
            height: 500,
            child: Stack(fit: StackFit.expand, children: [
              ImageReseau(s['fond']),
              const DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.bottomCenter,
                    end: Alignment.topCenter,
                    colors: [Couleurs.fond, Color(0xA60D0E12), Color(0x330D0E12)],
                    stops: [0, 0.5, 1],
                  ),
                ),
              ),
              const DecoratedBox(
                decoration: BoxDecoration(gradient: LinearGradient(colors: [Color(0xE60D0E12), Colors.transparent], stops: [0.1, 0.75])),
              ),
              Positioned(left: 16, top: 16, child: BackButton(onPressed: () => Navigator.of(context).pop())),
              Positioned(
                left: 48,
                right: 48,
                bottom: 24,
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(s['titre'], style: const TextStyle(fontSize: 46, fontWeight: FontWeight.w800, height: 1.05)),
                  const SizedBox(height: 10),
                  Text(infos.join('  ·  '), style: const TextStyle(color: Couleurs.texteDoux, fontSize: 15)),
                  if ((s['resume'] ?? '') != '') ...[
                    const SizedBox(height: 12),
                    ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 820),
                      child: Text(s['resume'], maxLines: 4, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 15, height: 1.45)),
                    ),
                  ],
                  const SizedBox(height: 20),
                  if (prochain != null)
                    FilledButton.icon(
                      autofocus: true,
                      onPressed: () => _lire(prochain),
                      icon: const Icon(Icons.play_arrow_rounded),
                      label: Text('${_position(prochain) > 0 ? 'Reprendre' : 'Lire'} '
                          'S${deuxChiffres(prochain['saison'])}E${deuxChiffres(prochain['episode'])}'),
                    ),
                ]),
              ),
            ]),
          ),
        ),
        SliverToBoxAdapter(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(48, 8, 48, 8),
            child: Row(children: [
              Expanded(
                child: Wrap(spacing: 8, runSpacing: 8, children: [
                  for (final sa in saisons)
                    ChoiceChip(
                      selected: sa['numero'] == _saison,
                      onSelected: (_) => setState(() => _saison = sa['numero']),
                      label: Text(sa['numero'] == 0 ? 'Spéciaux' : 'Saison ${sa['numero']}'),
                    ),
                ]),
              ),
              if (saison != null)
                TextButton.icon(
                  onPressed: () => _marquer({'serie_id': widget.id, 'saison': saison['numero'], 'vu': true}),
                  icon: const Icon(Icons.done_all),
                  label: const Text('Saison vue'),
                ),
            ]),
          ),
        ),
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(48, 8, 48, 48),
          sliver: SliverList.separated(
            itemCount: episodes.length,
            separatorBuilder: (_, __) => const SizedBox(height: 14),
            itemBuilder: (_, i) => _LigneEpisode(
              e: episodes[i],
              vu: _vu(episodes[i]),
              position: _position(episodes[i]),
              onLire: () => _lire(episodes[i]),
              onVu: (vu) {
                final v = (episodes[i]['versions'] as List).first;
                _marquer({'fichier_id': v['id'], 'vu': vu});
              },
            ),
          ),
        ),
      ]),
    );
  }
}

class _LigneEpisode extends StatelessWidget {
  final Map<String, dynamic> e;
  final bool vu;
  final double position;
  final VoidCallback onLire;
  final ValueChanged<bool> onVu;
  const _LigneEpisode({required this.e, required this.vu, required this.position, required this.onLire, required this.onVu});

  @override
  Widget build(BuildContext context) {
    final present = e['etat'] == 'present';
    final versions = (e['versions'] as List? ?? []).cast<Map<String, dynamic>>();
    final dureeEp = (e['duree'] ?? 0) > 0
        ? (e['duree'] as int) * 60.0
        : (versions.isNotEmpty ? ((versions.first['analyse']?['duree'] ?? 0) as num).toDouble() : 0.0);
    final titre = (e['titre'] ?? '') != '' ? e['titre'] : 'Épisode ${e['episode']}';
    final couleurTexte = present ? Couleurs.texte : Couleurs.texteFaible;
    final etat = switch (e['etat']) {
      'manquant' => 'Manquant sur le NAS',
      'a_venir' => (e['diffusion'] ?? '') != '' ? 'Diffusion le ${_date(e['diffusion'])}' : 'À venir',
      _ => null,
    };
    return Opacity(
      opacity: present ? 1 : 0.55,
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        SizedBox(
          width: 250,
          child: Carte(
            onTap: present ? onLire : null,
            child: AspectRatio(
              aspectRatio: 16 / 9,
              child: Stack(fit: StackFit.expand, children: [
                ImageReseau(e['image'], secours: Container(color: Couleurs.surfaceHaute, child: const Icon(Icons.tv, color: Couleurs.texteFaible))),
                if (present) const Center(child: Icon(Icons.play_circle_fill_rounded, size: 44, color: Colors.white70)),
                if (position > 0 && !vu && dureeEp > 0) Positioned(left: 0, right: 0, bottom: 0, child: BarreAvance(position / dureeEp)),
              ]),
            ),
          ),
        ),
        const SizedBox(width: 20),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const SizedBox(height: 4),
            Text('${e['episode']}. $titre', style: TextStyle(fontSize: 17, fontWeight: FontWeight.w700, color: couleurTexte)),
            const SizedBox(height: 4),
            Row(children: [
              if (dureeEp > 0) Text(duree(dureeEp), style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13)),
              if (etat != null) Text(etat, style: const TextStyle(color: Couleurs.ambre, fontSize: 13)),
              if (versions.isNotEmpty) ...[
                const SizedBox(width: 10),
                Badges(versions.first['badges'], petit: true),
              ],
            ]),
            if ((e['resume'] ?? '') != '') ...[
              const SizedBox(height: 6),
              Text(e['resume'], maxLines: 3, overflow: TextOverflow.ellipsis, style: TextStyle(color: couleurTexte.withValues(alpha: 0.85), height: 1.4)),
            ],
          ]),
        ),
        if (present)
          IconButton(
            tooltip: vu ? 'Marquer comme pas vu' : 'Marquer comme vu',
            onPressed: () => onVu(!vu),
            icon: Icon(vu ? Icons.check_circle : Icons.check_circle_outline, color: vu ? Couleurs.ambre : Couleurs.texteFaible),
          ),
      ]),
    );
  }
}

String _date(String iso) {
  final p = iso.split('-');
  return p.length == 3 ? '${p[2]}/${p[1]}/${p[0]}' : iso;
}
