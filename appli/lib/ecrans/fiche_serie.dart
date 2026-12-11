// Fiche d'une série : saisons, épisodes (présents, manquants, à venir), reprise.

import 'package:flutter/material.dart';

import '../api.dart';
import '../sous_titres.dart';
import '../tele.dart';
import '../essai.dart';
import '../demandes.dart';
import '../distribution.dart';
import '../enfants.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'lecteur.dart';
import 'perso.dart';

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
  Map<String, String> _etatsSaisons = const {}; // demandes Jellyseerr par saison (« 3 » → « en_cours »)

  @override
  void initState() {
    super.initState();
    _charger();
    _defilerEssai();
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
          final premiere = saisons.where((x) => x['absente'] != true).firstOrNull ?? saisons.firstOrNull;
          _saison = prochain?['saison'] ?? premiere?['numero'];
        }
      });
      final tmdb = ((s['tmdb_id'] ?? 0) as num).toInt();
      if (Demandes.i.actif && tmdb > 0) {
        final e = await Api.i.get('/api/demandes/serie/$tmdb') as Map<String, dynamic>;
        if (mounted) setState(() => _etatsSaisons = e.cast<String, String>());
      }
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

  /// Saisons à demander : épisodes sortis absents du NAS, et pas déjà demandées.
  List<int> _aDemander(List<Map<String, dynamic>> saisons) => [
        for (final sa in saisons)
          if (sa['numero'] != 0 &&
              _etatsSaisons['${sa['numero']}'] == null &&
              (sa['episodes'] as List).any((e) => e['etat'] == 'manquant'))
            sa['numero'] as int,
      ];

  Future<void> _demander(List<int> saisons) async {
    final s = _serie!;
    final ok = await Demandes.i.demanderSaisons(context,
        tmdb: ((s['tmdb_id'] ?? 0) as num).toInt(), titre: '${s['titre']}', saisons: saisons);
    if (ok && mounted) {
      setState(() => _etatsSaisons = {..._etatsSaisons, for (final n in saisons) '$n': 'demande'});
    }
  }

  void _surTele(Map<String, dynamic> e) => lancerSurTele(context,
      fichierId: (e['versions'] as List).first['id'] as int,
      titre: '${_serie?['titre'] ?? ''} · S${deuxChiffres(e['saison'] ?? 0)}E${deuxChiffres(e['episode'] ?? 0)}');

  void _lire(Map<String, dynamic> e, {bool depuisDebut = false}) {
    final versions = (e['versions'] as List).cast<Map<String, dynamic>>();
    ouvrir(context, EcranLecteur(fichierId: versions.first['id'], depuisDebut: depuisDebut), _charger);
  }

  Future<void> _marquer(Map<String, dynamic> corps) async {
    await Api.i.post('/api/vu', {'profil_id': Api.i.profil!.id, ...corps});
    _charger();
  }

  // essais : page déjà défilée (captures)
  final _defilement = ScrollController();
  void _defilerEssai() {
    final d = essaiNombre('defiler');
    if (d == null) return;
    Future.delayed(const Duration(seconds: 3), () {
      if (_defilement.hasClients) _defilement.jumpTo(d.toDouble().clamp(0, _defilement.position.maxScrollExtent));
    });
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

    final boutonTon = FilledButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white);
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Stack(children: [
        Positioned.fill(child: FondFlou(s['fond'] ?? s['affiche'])),
        CustomScrollView(controller: _defilement, slivers: [
        SliverToBoxAdapter(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(30),
              child: SizedBox(
                height: hauteurBandeau(context),
                child: Stack(fit: StackFit.expand, children: [
                  FondEntier(s['fond'] ?? s['affiche']),
                  Positioned(
                    left: 18,
                    top: 18,
                    child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop()),
                  ),
                  Positioned(
                    left: 28,
                    bottom: 28,
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 640),
                      child: Verre(
                        padding: const EdgeInsets.all(28),
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                          Text(s['titre'], style: const TextStyle(fontSize: 40, fontWeight: FontWeight.w800, height: 1.05)),
                          const SizedBox(height: 10),
                          Text(infos.join('  ·  '), style: const TextStyle(color: Colors.white70, fontSize: 15)),
                          if ((s['resume'] ?? '') != '') ...[
                            const SizedBox(height: 12),
                            Text(s['resume'], maxLines: 4, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 15, height: 1.45)),
                          ],
                          const SizedBox(height: 20),
                          Wrap(spacing: 12, runSpacing: 12, children: [
                            if (prochain != null)
                              FilledButton.icon(
                                autofocus: true,
                                onPressed: () => _lire(prochain),
                                icon: const Icon(Icons.play_arrow_rounded),
                                label: Text('${_position(prochain) > 0 ? 'Reprendre' : 'Lire'} '
                                    'S${deuxChiffres(prochain['saison'])}E${deuxChiffres(prochain['episode'])}'),
                              ),
                            if (prochain != null && peutLancerSurTele)
                              FilledButton.tonalIcon(
                                style: boutonTon,
                                onPressed: () => _surTele(prochain),
                                icon: const Icon(Icons.tv_rounded),
                                label: const Text('Sur la télé'),
                              ),
                            if (saison != null)
                              FilledButton.tonalIcon(
                                style: boutonTon,
                                onPressed: () => _marquer({'serie_id': widget.id, 'saison': saison['numero'], 'vu': true}),
                                icon: const Icon(Icons.done_all),
                                label: const Text('Saison vue'),
                              ),
                            if (Demandes.i.actif && _aDemander(saisons).length > 1)
                              FilledButton.tonalIcon(
                                style: boutonTon,
                                onPressed: () => _demander(_aDemander(saisons)),
                                icon: const Icon(Icons.download_rounded),
                                label: Text('Demander les ${_aDemander(saisons).length} saisons manquantes'),
                              ),
                            IconButton.filledTonal(
                              style: IconButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                              tooltip: 'Personnaliser (affiche, infos, corriger)',
                              onPressed: () async {
                                final n = await personnaliser(context, genre: 'serie', id: widget.id, titre: s['titre'], annee: s['annee']);
                                if (n == null || !mounted) return;
                                if (n != widget.id && n > 0) {
                                  Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => FicheSerie(id: n)));
                                } else {
                                  _charger();
                                }
                              },
                              icon: const Icon(Icons.tune_rounded),
                            ),
                            boutonEnfants(context, genre: 'serie', id: widget.id, enfants: s['enfants'], apres: _charger),
                          ]),
                        ]),
                      ),
                    ),
                  ),
                ]),
              ),
            ),
          ),
        ),
        // Les saisons, chacune avec son affiche ; la saison choisie est entourée.
        SliverToBoxAdapter(
          child: SizedBox(
            height: 296,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.fromLTRB(26, 22, 26, 8),
              itemCount: saisons.length,
              separatorBuilder: (_, __) => const SizedBox(width: 16),
              itemBuilder: (_, i) {
                final sa = saisons[i];
                return _CarteSaison(
                  saison: sa,
                  etat: Demandes.texte(_etatsSaisons['${sa['numero']}']),
                  secours: s['affiche'],
                  choisie: sa['numero'] == _saison,
                  onTap: () => setState(() => _saison = sa['numero']),
                );
              },
            ),
          ),
        ),
        if (saison != null && ((saison['resume'] ?? '') != '' || (saison['nom'] ?? '') != ''))
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(26, 8, 26, 6),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Wrap(spacing: 16, runSpacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
                  Text(saison['nom'] ?? '', style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
                  if (Demandes.i.actif && Demandes.texte(_etatsSaisons['${saison['numero']}']) != null)
                    Chip(
                      avatar: const Icon(Icons.downloading_rounded, size: 18, color: Couleurs.ambre),
                      label: Text(Demandes.texte(_etatsSaisons['${saison['numero']}'])!),
                    )
                  else if (Demandes.i.actif && _aDemander([saison]).isNotEmpty)
                    FilledButton.icon(
                      onPressed: () => _demander([saison['numero'] as int]),
                      icon: const Icon(Icons.download_rounded),
                      label: Text(saison['absente'] == true ? 'Demander cette saison' : 'Demander les épisodes manquants'),
                    ),
                ]),
                if ((saison['resume'] ?? '') != '')
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 900),
                      child: Text(saison['resume'], style: const TextStyle(color: Colors.white70, height: 1.45)),
                    ),
                  ),
              ]),
            ),
          ),
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(22, 8, 22, 48),
          sliver: SliverList.separated(
            itemCount: episodes.length,
            separatorBuilder: (_, __) => const SizedBox(height: 14),
            itemBuilder: (_, i) => _LigneEpisode(
              e: episodes[i],
              vu: _vu(episodes[i]),
              position: _position(episodes[i]),
              onLire: () => _lire(episodes[i]),
              onTele: peutLancerSurTele ? () => _surTele(episodes[i]) : null,
              onVu: (vu) {
                final v = (episodes[i]['versions'] as List).first;
                _marquer({'fichier_id': v['id'], 'vu': vu});
              },
            ),
          ),
        ),
        SliverToBoxAdapter(child: Distribution(genre: 'serie', id: widget.id)),
        const SliverToBoxAdapter(child: SizedBox(height: 40)),
        ]),
      ]),
    );
  }
}

class _CarteSaison extends StatelessWidget {
  final Map<String, dynamic> saison;
  final dynamic secours; // affiche de la série si la saison n'a pas la sienne
  final bool choisie;
  final VoidCallback onTap;
  final String? etat; // demande Jellyseerr en cours (« En téléchargement »…)
  const _CarteSaison({required this.saison, required this.secours, required this.choisie, required this.onTap, this.etat});

  @override
  Widget build(BuildContext context) {
    final n = saison['numero'] as int;
    final total = (saison['episodes'] as List).length;
    final presents = saison['presents'] ?? total;
    return SizedBox(
      width: 150,
      child: Semantics(
        selected: choisie,
        button: true,
        label: n == 0 ? 'Épisodes spéciaux' : 'Saison $n',
        child: Carte(
          rayon: 18,
          onTap: onTap,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            padding: const EdgeInsets.all(6),
            decoration: BoxDecoration(
              color: choisie ? Couleurs.ambre.withValues(alpha: 0.22) : Colors.white.withValues(alpha: 0.06),
              border: Border.all(color: choisie ? Couleurs.ambre : Colors.white.withValues(alpha: 0.10), width: choisie ? 2 : 1),
              borderRadius: BorderRadius.circular(18),
            ),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(12),
                child: AspectRatio(
                  aspectRatio: 2 / 3,
                  child: Stack(fit: StackFit.expand, children: [
                    ImageReseau((saison['affiche'] ?? '') != '' ? saison['affiche'] : secours),
                    if (saison['absente'] == true) ...[
                      Container(color: Colors.black.withValues(alpha: 0.62)),
                      Center(
                        child: Padding(
                          padding: const EdgeInsets.all(8),
                          child: Text(etat ?? 'Pas sur le NAS',
                              textAlign: TextAlign.center,
                              style: const TextStyle(color: Colors.white70, fontWeight: FontWeight.w600)),
                        ),
                      ),
                    ],
                  ]),
                ),
              ),
              const SizedBox(height: 7),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 3),
                child: Text(n == 0 ? 'Spéciaux' : 'Saison $n',
                    style: TextStyle(fontWeight: FontWeight.w800, color: choisie ? Couleurs.ambre : Couleurs.texte)),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 3),
                child: Text(presents == total ? '$total épisode${total > 1 ? 's' : ''}' : '$presents sur $total épisodes',
                    style: const TextStyle(fontSize: 12, color: Couleurs.texteDoux)),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}

class _LigneEpisode extends StatelessWidget {
  final Map<String, dynamic> e;
  final bool vu;
  final double position;
  final VoidCallback onLire;
  final VoidCallback? onTele; // 📺 sur l'ordinateur, à la maison
  final ValueChanged<bool> onVu;
  const _LigneEpisode({required this.e, required this.vu, required this.position, required this.onLire, required this.onVu, this.onTele});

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
      child: Verre(
        flou: false,
        opacite: 0.07,
        rayon: 20,
        padding: const EdgeInsets.all(10),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        SizedBox(
          width: 250,
          child: Carte(
            rayon: 14,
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
        if (present && versions.isNotEmpty && onTele != null)
          IconButton(
            tooltip: 'Lancer cet épisode sur la télé',
            onPressed: onTele,
            icon: const Icon(Icons.tv_rounded, color: Couleurs.texteFaible),
          ),
        if (present && versions.isNotEmpty && peutGererSousTitres)
          IconButton(
            tooltip: 'Sous-titres de cet épisode',
            onPressed: () => gererSousTitres(context, versions.first['id'] as int, 'S${deuxChiffres(e['saison'] ?? 0)}E${deuxChiffres(e['episode'] ?? 0)}'),
            icon: const Icon(Icons.subtitles_outlined, color: Couleurs.texteFaible),
          ),
        if (present)
          IconButton(
            tooltip: vu ? 'Marquer comme pas vu' : 'Marquer comme vu',
            onPressed: () => onVu(!vu),
            icon: Icon(vu ? Icons.check_circle : Icons.check_circle_outline, color: vu ? Couleurs.ambre : Couleurs.texteFaible),
          ),
      ]),
      ),
    );
  }
}

String _date(String iso) {
  final p = iso.split('-');
  return p.length == 3 ? '${p[2]}/${p[1]}/${p[0]}' : iso;
}
