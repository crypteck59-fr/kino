// Fiche d'un film : grande image, infos, versions, pistes, saga.

import 'package:flutter/material.dart';

import '../api.dart';
import '../sous_titres.dart';
import '../tele.dart';
import '../distribution.dart';
import '../enfants.dart';
import '../theme.dart';
import '../widgets.dart';
import 'bibliotheque.dart';
import 'coquille.dart';
import 'lecteur.dart';
import 'perso.dart';
import '../essai.dart';

class FicheFilm extends StatefulWidget {
  final int id;
  final bool lancer; // « Lecture » depuis l'accueil : on démarre tout de suite
  const FicheFilm({super.key, required this.id, this.lancer = false});
  @override
  State<FicheFilm> createState() => _FicheFilmState();
}

class _FicheFilmState extends State<FicheFilm> {
  Map<String, dynamic>? _film;
  String? _erreur;
  int _version = 0;
  bool _lance = false;

  @override
  void initState() {
    super.initState();
    _charger();
    _defilerEssai();
    // Essais : ouvrir directement le menu Personnaliser.
    if (essai['tele'] == '1') {
      Future.delayed(const Duration(seconds: 2), () {
        if (mounted && _film != null) lancerSurTele(context, fichierId: _v['id'] as int, titre: '${_film!['titre']}');
      });
    }
    if (essai['soustitres'] == '1') {
      Future.delayed(const Duration(seconds: 2), () {
        if (mounted && _film != null) gererSousTitres(context, _v['id'] as int, '${_film!['titre']}');
      });
    }
    if (essai['perso'] == '1') {
      Future.delayed(const Duration(seconds: 2), () {
        if (mounted && _film != null) {
          personnaliser(context, genre: 'film', id: widget.id, titre: _film!['titre'], annee: _film!['annee']);
        }
      });
    }
  }

  Future<void> _charger() async {
    try {
      final f = await Api.i.get('/api/films/${widget.id}') as Map<String, dynamic>;
      setState(() {
        _film = f;
        _erreur = null;
        if (_version >= (f['versions'] as List).length) _version = 0;
      });
      if (widget.lancer && !_lance && mounted) {
        _lance = true;
        _lire(false);
      }
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  Map<String, dynamic> get _v => (_film!['versions'] as List)[_version] as Map<String, dynamic>;

  void _lire(bool depuisDebut) => ouvrir(
        context,
        EcranLecteur(fichierId: _v['id'], depuisDebut: depuisDebut),
        _charger,
      );

  Future<void> _marquer(bool vu) async {
    await Api.i.post('/api/vu', {'profil_id': Api.i.profil!.id, 'film_id': widget.id, 'vu': vu});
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
    if (_film == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final f = _film!;
    final versions = (f['versions'] as List).cast<Map<String, dynamic>>();
    final v = _v;
    final prog = v['progression'] as Map<String, dynamic>?;
    final position = (prog?['position'] ?? 0).toDouble();
    final vu = versions.any((x) => (x['progression']?['vu'] ?? false) == true);
    final analyse = v['analyse'] as Map<String, dynamic>?;
    final dureeFilm = (f['duree'] ?? 0) > 0 ? (f['duree'] as int) * 60 : (analyse?['duree'] ?? 0).toDouble();
    final infos = [
      if ((f['annee'] ?? 0) > 0) '${f['annee']}',
      if (dureeFilm > 0) duree(dureeFilm),
      // si on le lance maintenant (en reprenant là où on en était)
      if (dureeFilm > 0) heureFin(dureeFilm - (vu ? 0 : position).clamp(0, dureeFilm)),
      if ((f['genres'] ?? '') != '') f['genres'],
      if ((f['age'] ?? '') != '') 'Âge : ${(f['age'] as String).split(':').last}',
      if ((f['note'] ?? 0) > 0) '★ ${(f['note'] as num).toStringAsFixed(1)}',
    ];
    final saga = f['saga'] as Map<String, dynamic>?;

    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Stack(children: [
        Positioned.fill(child: FondFlou(f['fond'] ?? f['affiche'])),
        CustomScrollView(controller: _defilement, slivers: [
        SliverToBoxAdapter(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(30),
              child: SizedBox(
                height: hauteurBandeau(context),
                child: Stack(fit: StackFit.expand, children: [
                  FondEntier(f['fond'] ?? f['affiche']),
                  Positioned(
                    left: 18,
                    top: 18,
                    child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop()),
                  ),
                  Positioned(
                    left: 28,
                    bottom: 28,
                    right: 28,
                    child: Align(
                      alignment: Alignment.bottomLeft,
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 820),
                        child: Verre(
                          padding: const EdgeInsets.all(26),
                          child: Row(crossAxisAlignment: CrossAxisAlignment.end, mainAxisSize: MainAxisSize.min, children: [
                            SizedBox(
                              width: 150,
                              child: ClipRRect(
                                borderRadius: BorderRadius.circular(14),
                                child: AspectRatio(aspectRatio: 2 / 3, child: ImageReseau(f['affiche'])),
                              ),
                            ),
                            const SizedBox(width: 26),
                            Flexible(
                              child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                                if (saga != null)
                                  Padding(
                                    padding: const EdgeInsets.only(bottom: 8),
                                    child: Text('SAGA · ${saga['nom']}'.toUpperCase(),
                                        style: const TextStyle(color: Couleurs.ambre, fontWeight: FontWeight.w800, letterSpacing: 2.5, fontSize: 11.5)),
                                  ),
                                Text(f['titre'], style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800, height: 1.05)),
                                if ((f['titre_original'] ?? '') != '' && f['titre_original'] != f['titre'])
                                  Padding(
                                    padding: const EdgeInsets.only(top: 4),
                                    child: Text(f['titre_original'], style: const TextStyle(color: Colors.white60, fontStyle: FontStyle.italic)),
                                  ),
                                const SizedBox(height: 10),
                                Text(infos.join('  ·  '), style: const TextStyle(color: Colors.white70, fontSize: 15)),
                                const SizedBox(height: 12),
                                Badges(v['badges']),
                                const SizedBox(height: 20),
                                Wrap(spacing: 12, runSpacing: 12, children: [
                                  FilledButton.icon(
                                    autofocus: true,
                                    onPressed: () => _lire(false),
                                    icon: const Icon(Icons.play_arrow_rounded),
                                    label: Text(position > 30 ? 'Reprendre à ${horloge(position)}' : 'Lecture'),
                                  ),
                                  if (position > 30)
                                    FilledButton.tonalIcon(
                                      style: FilledButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                                      onPressed: () => _lire(true),
                                      icon: const Icon(Icons.replay),
                                      label: const Text('Depuis le début'),
                                    ),
                                  if (peutLancerSurTele)
                                    FilledButton.tonalIcon(
                                      style: FilledButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                                      onPressed: () => lancerSurTele(context, fichierId: _v['id'] as int, titre: '${f['titre']}'),
                                      icon: const Icon(Icons.tv_rounded),
                                      label: const Text('Sur la télé'),
                                    ),
                                  FilledButton.tonalIcon(
                                    style: FilledButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                                    onPressed: () => _marquer(!vu),
                                    icon: Icon(vu ? Icons.check_circle : Icons.check_circle_outline, color: vu ? Couleurs.ambre : null),
                                    label: Text(vu ? 'Vu' : 'Marquer comme vu'),
                                  ),
                                  IconButton.filledTonal(
                                    style: IconButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                                    tooltip: 'Personnaliser (affiche, infos, corriger)',
                                    onPressed: () async {
                                      final n = await personnaliser(context, genre: 'film', id: widget.id, titre: f['titre'], annee: f['annee']);
                                      if (n == null || !mounted) return;
                                      if (n != widget.id && n > 0) {
                                        Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => FicheFilm(id: n)));
                                      } else {
                                        _charger();
                                      }
                                    },
                                    icon: const Icon(Icons.tune_rounded),
                                  ),
                                  if (peutGererSousTitres)
                                    IconButton.filledTonal(
                                      style: IconButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
                                      tooltip: 'Sous-titres (ajouter un fichier .srt…)',
                                      onPressed: () => gererSousTitres(context, _v['id'] as int, '${f['titre']}'),
                                      icon: const Icon(Icons.subtitles_outlined),
                                    ),
                                  boutonEnfants(context, genre: 'film', id: widget.id, enfants: f['enfants'], apres: _charger),
                                ]),
                              ]),
                            ),
                          ]),
                        ),
                      ),
                    ),
                  ),
                ]),
              ),
            ),
          ),
        ),
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(22, 22, 22, 0),
          sliver: SliverToBoxAdapter(
            child: Verre(
              flou: false,
              padding: const EdgeInsets.all(28),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              if ((f['slogan'] ?? '') != '')
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text(f['slogan'], style: const TextStyle(color: Couleurs.ambre, fontStyle: FontStyle.italic, fontSize: 16)),
                ),
              if ((f['resume'] ?? '') != '')
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 900),
                  child: Text(f['resume'], style: const TextStyle(fontSize: 16, height: 1.5)),
                ),
              if (versions.length > 1) ...[
                const SizedBox(height: 28),
                const Text('Versions', style: TextStyle(fontSize: 19, fontWeight: FontWeight.w700)),
                const SizedBox(height: 10),
                Wrap(spacing: 10, runSpacing: 10, children: [
                  for (final (i, x) in versions.indexed)
                    ChoiceChip(
                      selected: i == _version,
                      onSelected: (_) => setState(() => _version = i),
                      label: Text(_nomVersion(x)),
                    ),
                ]),
              ],
              const SizedBox(height: 28),
              _Pistes(analyse: analyse, version: v),
            ]),
            ),
          ),
        ),
        if (saga != null)
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.only(left: 8, top: 8),
              child: Rangee(
                titre: '${saga['nom']} · ${saga['presents']} sur ${saga['total']}',
                enfants: [
                  for (final sf in (saga['films'] as List).cast<Map<String, dynamic>>())
                    Affiche(
                      titre: sf['titre'],
                      sousTitre: '${sf['annee'] ?? ''}',
                      image: sf['film']?['affiche'] ?? sf['affiche'],
                      fond: sf['film']?['fond'],
                      vu: sf['film']?['vu'] == true,
                      grise: sf['film'] == null,
                      onTap: sf['film'] == null || sf['film']['id'] == widget.id
                          ? null
                          : () => Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => FicheFilm(id: sf['film']['id']))),
                    ),
                  Affiche(
                    titre: 'Toute la saga',
                    image: saga['affiche'],
                    onTap: () => ouvrir(context, EcranSaga(id: saga['id']), _charger),
                  ),
                ],
              ),
            ),
          ),
        SliverToBoxAdapter(child: Distribution(genre: 'film', id: widget.id)),
        const SliverToBoxAdapter(child: SizedBox(height: 48)),
        ]),
      ]),
    );
  }
}

String _nomVersion(Map<String, dynamic> v) {
  final b = v['badges'] as Map<String, dynamic>? ?? {};
  final morceaux = [
    if ((v['edition'] ?? '') != '') v['edition'],
    if (v['iso'] == true) 'Blu-ray (ISO)',
    if ((b['resolution'] ?? '') != '') b['resolution'],
    if ((b['hdr'] ?? '') != '') b['hdr'],
    '${((v['taille'] as num) / 1e9).toStringAsFixed(1)} Go',
  ];
  return morceaux.join(' · ');
}

/// Liste des pistes audio et sous-titres (ce qu'on trouvera dans le lecteur).
/// Caractéristiques du fichier (image, son, sous-titres) : repliées en une ligne de résumé,
/// dépliées d'un clic (ou OK à la télécommande).
class _Pistes extends StatefulWidget {
  final Map<String, dynamic>? analyse;
  final Map<String, dynamic> version;
  const _Pistes({required this.analyse, required this.version});

  @override
  State<_Pistes> createState() => _PistesState();
}

class _PistesState extends State<_Pistes> {
  bool _ouvert = false;

  @override
  Widget build(BuildContext context) {
    final analyse = widget.analyse;
    if (analyse == null) {
      return const Text('Analyse du fichier en cours sur le serveur…', style: TextStyle(color: Couleurs.texteFaible));
    }
    final audios = (analyse['audios'] as List? ?? []).cast<Map<String, dynamic>>();
    final sts = (analyse['sous_titres'] as List? ?? []).cast<Map<String, dynamic>>();
    final video = analyse['video'] as Map<String, dynamic>?;
    final h = (video?['hauteur'] ?? 0) as int;
    final l = (video?['largeur'] ?? 0) as int;
    final definition = l >= 3000 || h >= 2000 ? '4K' : (l >= 1800 || h >= 1000 ? '1080p' : (h >= 700 ? '720p' : (h > 0 ? '${h}p' : '')));
    final resume = [
      if (definition.isNotEmpty) definition,
      if (video?['hdr'] != null) '${video!['hdr']}',
      if (audios.isNotEmpty) '${audios.length} piste${audios.length > 1 ? 's' : ''} son',
      if (sts.isNotEmpty) '${sts.length} sous-titre${sts.length > 1 ? 's' : ''}',
    ].join('  ·  ');
    Widget colonne(String titre, List<String> lignes) => Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(titre, style: const TextStyle(fontWeight: FontWeight.w700, color: Couleurs.texteDoux)),
            const SizedBox(height: 6),
            for (final l in lignes) Padding(padding: const EdgeInsets.symmetric(vertical: 2), child: Text(l)),
            if (lignes.isEmpty) const Text('—', style: TextStyle(color: Couleurs.texteFaible)),
          ]),
        );
    final reduire = MediaQuery.of(context).disableAnimations;
    return Container(
      decoration: BoxDecoration(color: Colors.black.withValues(alpha: 0.22), borderRadius: BorderRadius.circular(16)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Material(
          type: MaterialType.transparency,
          child: InkWell(
            borderRadius: BorderRadius.circular(16),
            onTap: () => setState(() => _ouvert = !_ouvert),
            child: Semantics(
              button: true,
              expanded: _ouvert,
              label: 'Caractéristiques techniques',
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
                child: Row(children: [
                  const Icon(Icons.info_outline_rounded, size: 20, color: Couleurs.texteDoux),
                  const SizedBox(width: 12),
                  const Text('Caractéristiques', style: TextStyle(fontWeight: FontWeight.w700)),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Text(resume, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Couleurs.texteDoux)),
                  ),
                  AnimatedRotation(
                    turns: _ouvert ? 0.5 : 0,
                    duration: Duration(milliseconds: reduire ? 0 : 200),
                    child: const Icon(Icons.expand_more_rounded),
                  ),
                ]),
              ),
            ),
          ),
        ),
        AnimatedSize(
          duration: Duration(milliseconds: reduire ? 0 : 220),
          curve: Curves.easeOut,
          alignment: Alignment.topCenter,
          child: !_ouvert
              ? const SizedBox(width: double.infinity)
              : Padding(
                  padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
                  child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    colonne('Image', [
                      if (video != null) '${video['largeur']}×${video['hauteur']} · ${(video['codec'] as String).toUpperCase()}',
                      if (video?['hdr'] != null) '${video!['hdr']}${video['dv_profil'] != null ? ' (profil ${video['dv_profil']})' : ''}',
                      if (video?['bits'] != null) '${video!['bits']} bits',
                      if ((analyse['chapitres'] as List? ?? []).isNotEmpty) '${(analyse['chapitres'] as List).length} chapitres',
                    ]),
                    colonne('Son', [for (final a in audios) a['nom'] as String]),
                    colonne('Sous-titres', [for (final s in sts) s['nom'] as String]),
                  ]),
                ),
        ),
      ]),
    );
  }
}
