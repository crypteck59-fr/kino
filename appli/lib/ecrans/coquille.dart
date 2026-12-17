// Cadre principal : barre latérale (Accueil, Films, Séries, Mangas, Lecture, Sagas, Recherche) + contenu.

import 'package:flutter/material.dart';

import '../api.dart';
import '../demandes.dart';
import '../maj.dart';
import '../tele.dart';
import '../version.dart';
import '../theme.dart';
import '../widgets.dart';
import 'accueil.dart';
import 'bibliotheque.dart';
import 'profils.dart';
import 'recherche.dart';
import '../essai.dart';
import 'fiche_film.dart';
import 'fiche_serie.dart';
import 'lecture.dart';
import 'liseuse.dart';
import 'lecteur.dart';
import 'perso.dart';
import 'univers.dart';

class Coquille extends StatefulWidget {
  const Coquille({super.key});
  @override
  State<Coquille> createState() => _CoquilleState();
}

class _CoquilleState extends State<Coquille> {
  int _page = 0;
  // Change à chaque retour sur une page, pour la recharger (progression à jour après une lecture).
  int _version = 0;

  @override
  void initState() {
    super.initState();
    _page = essaiNombre('page') ?? 0;
    _chargerCategories();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (essaiNombre('film') != null) ouvrir(context, FicheFilm(id: essaiNombre('film')!));
      if (essaiNombre('serie') != null) ouvrir(context, FicheSerie(id: essaiNombre('serie')!));
      if (essaiNombre('saga') != null) ouvrir(context, EcranSaga(id: essaiNombre('saga')!));
      // essai : la fenêtre « Choisir l'affiche / l'image de fond » d'une saga (imagesaga=affiche|fond)
      if (essaiNombre('saga') != null && essai['imagesaga'] != null) {
        Future.delayed(const Duration(seconds: 2), () {
          if (mounted) essaiChoisirImage(context, 'sagas', essaiNombre('saga')!, essai['imagesaga']!);
        });
      }
      if (essai['univers'] != null) ouvrir(context, EcranUnivers(id: essai['univers']!));
      if (essaiNombre('lire') != null) ouvrir(context, EcranLecteur(fichierId: essaiNombre('lire')!));
      if (essai['lecture'] != null) ouvrir(context, FicheLecture(cle: essai['lecture']!));
      if (essaiNombre('liseuse') != null) ouvrir(context, EcranLiseuse(livreId: essaiNombre('liseuse')!));
    });
  }

  // Les pages du menu ; « Mangas » s'ajoute si le serveur a un dossier de cette catégorie.
  List<(IconData?, String, String)> _entrees = _base;
  static const List<(IconData?, String, String)> _base = [
    (Icons.home_rounded, 'Accueil', 'accueil'),
    (Icons.movie_rounded, 'Films', 'films'),
    (Icons.live_tv_rounded, 'Séries', 'series'),
    (Icons.collections_bookmark_rounded, 'Sagas', 'sagas'),
  ];

  Future<void> _chargerCategories() async {
    try {
      final sante = await Api.i.get('/api/sante') as Map<String, dynamic>;
      final cats = ((sante['categories'] ?? []) as List).cast<String>();
      Demandes.i.actif = sante['demandes'] == true;
      if (mounted) verifierMaj(context);
      // « Mangas » (dessins animés) si le serveur a ce dossier, « Lecture » s'il a des BD dans Calibre.
      final entrees = [
        ..._base.take(3),
        if (cats.contains('mangas')) (null, 'Mangas', 'mangas'),
        if (sante['lecture'] == true) (Icons.menu_book_rounded, 'Lecture', 'lecture'),
        ..._base.skip(3),
      ];
      if (mounted && entrees.length != _entrees.length) setState(() => _entrees = entrees);
    } catch (_) {
      // sans réponse, le menu reste celui de base
    }
  }

  // La recherche s'ouvre par le bouton en haut à droite (plus dans la barre).
  bool _recherche = false;

  Widget _contenu() {
    final k = ValueKey('$_page-$_version');
    if (_recherche) return EcranRecherche(key: k);
    switch (_entrees[_page.clamp(0, _entrees.length - 1)].$3) {
      case 'films':
        return GrilleFilms(key: k);
      case 'series':
        return GrilleSeries(key: k);
      case 'mangas':
        return GrilleSeries(key: k, categorie: 'mangas', titre: 'Mangas');
      case 'lecture':
        return EcranLecture(key: k);
      case 'sagas':
        return GrilleSagas(key: k);
      default:
        return EcranAccueil(key: k);
    }
  }

  bool _actualisation = false;

  /// Bouton « Actualiser » : le serveur cherche tout de suite les nouveaux fichiers du NAS
  /// (sinon il le fait tout seul toutes les 10 minutes), puis la page est redessinée.
  Future<void> _actualiser() async {
    if (_actualisation) return;
    setState(() => _actualisation = true);
    final messager = ScaffoldMessenger.of(context);
    messager.showSnackBar(const SnackBar(content: Text('Recherche des nouveaux films et épisodes…')));
    try {
      final b = await Api.i.post('/api/scan?attendre=1', {}) as Map<String, dynamic>;
      final n = (b['nouveaux'] ?? 0) as int;
      messager.hideCurrentSnackBar();
      messager.showSnackBar(
        SnackBar(content: Text(n == 0 ? 'Rien de nouveau sur le NAS.' : (n == 1 ? '1 nouveau fichier ajouté.' : '$n nouveaux fichiers ajoutés.'))),
      );
      Demandes.i.etats.value = {}; // les états des demandes seront relus
    } catch (e) {
      messager.hideCurrentSnackBar();
      messager.showSnackBar(SnackBar(content: Text('Actualisation impossible : $e')));
    }
    if (mounted) {
      setState(() {
        _actualisation = false;
        _version++;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = Api.i.profil!;
    // Télé (écran bas) : barre plus serrée et icônes plus petites, pour que tout y tienne sans défiler.
    final bas = MediaQuery.sizeOf(context).height < 640;
    // Retour (télécommande) dans la recherche : on revient à la page d'avant.
    return PopScope(
      canPop: !_recherche,
      onPopInvokedWithResult: (fait, _) {
        if (!fait && _recherche) setState(() => _recherche = false);
      },
      child: Scaffold(
        backgroundColor: Couleurs.fond,
        body: Stack(
          children: [
            const Positioned.fill(child: FondAmbiance()),
            Row(
              children: [
                // Barre latérale : une colonne de verre qui flotte sur le fond.
                Padding(
                  padding: EdgeInsets.fromLTRB(22, bas ? 12 : 22, 0, bas ? 12 : 22),
                  child: Verre(
                    rayon: 28,
                    // Écran bas (télé) : si tout ne tient pas, la barre défile (elle suit le cadre de la télécommande).
                    child: SizedBox(
                      width: 84,
                      child: LayoutBuilder(
                        builder: (_, c) => SingleChildScrollView(
                          child: ConstrainedBox(
                            constraints: BoxConstraints(minHeight: c.maxHeight),
                            child: IntrinsicHeight(
                              child: Column(
                                children: [
                                  SizedBox(height: bas ? 10 : 22),
                                  ClipRRect(
                                    borderRadius: BorderRadius.circular(14),
                                    child: Image.asset('assets/icone.png', width: bas ? 34 : 50, height: bas ? 34 : 50, filterQuality: FilterQuality.medium),
                                  ),
                                  SizedBox(height: bas ? 8 : 18),
                                  for (final (i, e) in _entrees.indexed)
                                    _BoutonNav(
                                      icone: e.$1,
                                      texte: e.$2,
                                      actif: !_recherche && _page == i,
                                      onTap: () => setState(() {
                                        _recherche = false;
                                        _page = i;
                                        _version++;
                                      }),
                                    ),
                                  const Spacer(),
                                  // « Mise à jour » : seulement quand une nouvelle version de Kino est là, avec une pastille orange
                                  ValueListenableBuilder(
                                    valueListenable: majDispo,
                                    builder: (_, m, __) => m == null
                                        ? const SizedBox.shrink()
                                        : _BoutonNav(
                                            icone: Icons.system_update_alt_rounded,
                                            texte: 'Mise à jour : Kino ${m['version']}',
                                            actif: false,
                                            pastille: true,
                                            onTap: () => lancerMaj(context),
                                          ),
                                  ),
                                  _BoutonNav(
                                    icone: _actualisation ? Icons.hourglass_top_rounded : Icons.refresh_rounded,
                                    texte: 'Actualiser',
                                    actif: false,
                                    onTap: _actualiser,
                                  ),
                                  const SizedBox(height: 6),
                                  Tooltip(
                                    message: 'Changer de profil (${p.nom})',
                                    child: Carte(
                                      rayon: 16,
                                      onTap: () async {
                                        await Api.i.choisirProfil(null);
                                        ambiance.value = null;
                                        if (!context.mounted) return;
                                        Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranProfils()));
                                      },
                                      child: AvatarProfil(nom: p.nom, avatar: p.avatar, taille: bas ? 40 : 52),
                                    ),
                                  ),
                                  // Numéro de version, en petit sous l'avatar
                                  SizedBox(height: bas ? 4 : 8),
                                  Text('v$versionAppli',
                                      semanticsLabel: 'Kino version $versionAppli',
                                      style: TextStyle(fontSize: bas ? 10 : 11, color: Colors.white.withValues(alpha: 0.6))),
                                  SizedBox(height: bas ? 8 : 14),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                Expanded(child: _contenu()),
              ],
            ),
            // Recherche : en haut à droite, comme dans la plupart des applis de films (caché pendant la recherche :
            // le champ prend sa place et le curseur y va tout seul).
            if (!_recherche)
              Positioned(
                top: 26,
                right: 30,
                child: Verre(
                  rayon: 22,
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 6),
                    child: _BoutonNav(
                      icone: Icons.search_rounded,
                  focusNode: focusRecherche,
                      texte: 'Recherche',
                      actif: _recherche,
                      onTap: () => setState(() {
                        _recherche = true;
                        _version++;
                      }),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _BoutonNav extends StatefulWidget {
  final IconData? icone; // null : le caractère 漫 (« manga ») à la place d'une icône
  final String texte;
  final bool actif;
  final VoidCallback onTap;
  final bool pastille; // petit rond orange : « il y a du nouveau »
  final FocusNode? focusNode;
  const _BoutonNav({required this.icone, required this.texte, required this.actif, required this.onTap, this.pastille = false, this.focusNode});

  @override
  State<_BoutonNav> createState() => _BoutonNavState();
}

class _BoutonNavState extends State<_BoutonNav> {
  bool _focus = false; // cadre orange quand la télécommande (ou le clavier) est dessus

  IconData? get icone => widget.icone;
  String get texte => widget.texte;
  bool get actif => widget.actif;
  VoidCallback get onTap => widget.onTap;

  // télé (écran bas) : boutons un peu plus petits
  bool get _bas => MediaQuery.sizeOf(context).height < 640;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.symmetric(vertical: _bas ? 1 : 5),
    child: Tooltip(
      message: texte,
      waitDuration: const Duration(milliseconds: 400),
      child: Material(
        color: actif ? Colors.white.withValues(alpha: 0.18) : Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(18),
          side: _focus ? const BorderSide(color: Couleurs.ambre, width: 3) : BorderSide.none,
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          focusNode: widget.focusNode,
          onFocusChange: (v) => setState(() => _focus = v),
          onTap: onTap,
          child: Semantics(
            label: texte,
            selected: actif,
            child: SizedBox(
              width: 58,
              height: _bas ? 40 : 58,
              child: Stack(
                alignment: Alignment.center,
                children: [
                  if (widget.pastille)
                    Positioned(
                      top: 9,
                      right: 9,
                      child: Container(
                        width: 13,
                        height: 13,
                        decoration: BoxDecoration(
                          color: Couleurs.ambre,
                          shape: BoxShape.circle,
                          border: Border.all(color: Colors.black54, width: 2),
                        ),
                      ),
                    ),
                  Center(
                    child: icone != null
                        ? Icon(icone, color: actif || widget.pastille ? Couleurs.ambre : Colors.white.withValues(alpha: 0.75), size: _bas ? 23 : 27)
                        : ExcludeSemantics(
                            child: Text(
                              '漫',
                              style: TextStyle(
                                fontFamily: 'Yu Gothic UI',
                                fontFamilyFallback: const ['Meiryo', 'Microsoft YaHei'],
                                fontSize: _bas ? 20 : 24,
                                height: 1,
                                fontWeight: FontWeight.w800,
                                color: actif ? Couleurs.ambre : Colors.white.withValues(alpha: 0.75),
                              ),
                            ),
                          ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

/// Ouvre une page par-dessus (fiche, lecteur) ; au retour, rafraîchit l'écran appelant.
Future<void> ouvrir(BuildContext context, Widget page, [VoidCallback? auRetour]) async {
  await Navigator.of(context).push(
    PageRouteBuilder(
      pageBuilder: (_, __, ___) => page,
      transitionDuration: const Duration(milliseconds: 220),
      transitionsBuilder: (_, a, __, enfant) => FadeTransition(opacity: a, child: enfant),
    ),
  );
  auRetour?.call();
}
