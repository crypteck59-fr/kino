// Liseuse des BD, mangas, comics et webtoons : page par page (une ou deux pages, droite → gauche
// pour les mangas) ou en défilement (une longue bande, pour les webtoons). Reprise à la page,
// tome suivant à la fin. Souris, doigt, clavier et télécommande.

import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api.dart';
import '../essai.dart';
import '../theme.dart';
import '../widgets.dart';
import 'lecture.dart';

class EcranLiseuse extends StatefulWidget {
  final int livreId;
  const EcranLiseuse({super.key, required this.livreId});
  @override
  State<EcranLiseuse> createState() => _EcranLiseuseState();
}

class _EcranLiseuseState extends State<EcranLiseuse> {
  Map<String, dynamic>? _l;
  String? _erreur;
  int _n = 0; // nombre de pages
  List<double> _formes = []; // largeur / hauteur de chaque page

  // Réglages (gardés par série sur l'appareil).
  String _sens = 'ltr'; // rtl = manga
  String _mode = 'pages'; // ou « defilement »
  bool? _double; // null = selon la taille de l'écran
  String _ajuster = 'hauteur'; // ou « largeur » (page seule, on descend dedans)

  // Confort (gardés pour toutes les lectures sur l'appareil) : luminosité propre à la liseuse (-1 = celle de l'appareil)
  // et mode nuit (pages assombries et plus chaudes). Sur Android, c'est le vrai rétroéclairage qui baisse : la batterie dure plus.
  double _lumiere = -1;
  bool _nuit = false;
  static const _canal = MethodChannel('kino/lecteur');

  int _page = 0; // première page affichée
  bool _fin = false; // écran « Fin du tome »
  bool _barre = false;
  double? _glisse; // position du curseur pendant qu'on le fait glisser

  PageController? _pc;
  String _clePc = '';
  ScrollController? _sc; // défilement
  double _largeurBande = 0;
  List<double> _hauteurs = [];
  List<double> _debuts = [];
  ScrollController? _scPage; // page seule ajustée en largeur

  final _focus = FocusNode(debugLabel: 'liseuse');
  final _focusCurseur = FocusNode(debugLabel: 'curseur');
  final _focusFin = FocusNode(debugLabel: 'fin');
  Timer? _envoi;
  Timer? _saut;
  DateTime _derniereMolette = DateTime(2000);

  @override
  void initState() {
    super.initState();
    if (Platform.isIOS || Platform.isAndroid) SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    _charger();
  }

  @override
  void dispose() {
    if (Platform.isIOS || Platform.isAndroid) SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    if (Platform.isAndroid && _lumiere >= 0) _canal.invokeMethod('luminosite', {'valeur': -1.0}).ignore(); // on rend celle de l'appareil
    if (_l != null) _envoyer();
    _envoi?.cancel();
    _saut?.cancel();
    _pc?.dispose();
    _sc?.dispose();
    _scPage?.dispose();
    _focus.dispose();
    _focusCurseur.dispose();
    _focusFin.dispose();
    super.dispose();
  }

  Future<void> _charger() async {
    try {
      final l = await Api.i.get('/api/lecture/livres/${widget.livreId}') as Map<String, dynamic>;
      final prefs = await SharedPreferences.getInstance();
      final r = jsonDecode(prefs.getString('lecture:${l['cle_serie']}') ?? '{}') as Map<String, dynamic>;
      setState(() {
        _l = l;
        _n = l['nb_pages'] as int;
        _formes = [for (final f in (l['formes'] as List)) (f as num).toDouble()];
        _sens = r['sens'] ?? l['sens'] ?? 'ltr';
        _mode = r['mode'] ?? l['mode'] ?? 'pages';
        _double = r['double'] as bool?;
        _ajuster = r['ajuster'] ?? 'hauteur';
        _page = l['fini'] == true ? 0 : ((l['page'] ?? 0) as int).clamp(0, math.max(0, _n - 1));
        _lumiere = prefs.getDouble('liseuse:lumiere') ?? -1;
        _nuit = prefs.getBool('liseuse:nuit') ?? false;
        // essais : « barre=1 », « nuit=1 », « lumiere=0.4 »
        if (essai['barre'] == '1') _barre = true;
        if (essai['nuit'] == '1') _nuit = true;
        if (essai['lumiere'] != null) _lumiere = double.tryParse(essai['lumiere']!) ?? _lumiere;
      });
      _appliquerLumiere();
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _focus.requestFocus(); // une fois la liseuse affichée
      });
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  void _appliquerLumiere() {
    if (Platform.isAndroid) _canal.invokeMethod('luminosite', {'valeur': _lumiere}).ignore();
  }

  Future<void> _changerConfort({double? lumiere, bool? nuit}) async {
    setState(() {
      if (lumiere != null) _lumiere = lumiere;
      if (nuit != null) _nuit = nuit;
    });
    if (lumiere != null) _appliquerLumiere();
    final prefs = await SharedPreferences.getInstance();
    await prefs.setDouble('liseuse:lumiere', _lumiere);
    await prefs.setBool('liseuse:nuit', _nuit);
  }

  Future<void> _garderReglages() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('lecture:${_l!['cle_serie']}',
        jsonEncode({'sens': _sens, 'mode': _mode, 'ajuster': _ajuster, if (_double != null) 'double': _double}));
  }

  // ---------- avancée ----------

  void _enregistrerBientot() {
    _envoi?.cancel();
    _envoi = Timer(const Duration(milliseconds: 1200), _envoyer);
  }

  void _envoyer() {
    final p = Api.i.profil;
    if (p == null || _n == 0) return;
    final derniere = _fin || _vues.isNotEmpty && _vueDe(_page) == _vues.length - 1;
    Api.i
        .post('/api/lecture/progression', {'profil_id': p.id, 'livre_id': widget.livreId, 'page': _page, 'pages': _n, 'fini': derniere})
        .catchError((_) => null); // pas grave : la prochaine page réessaiera
  }

  // ---------- pages et vues (une vue = une ou deux pages côte à côte) ----------

  bool _deuxPages(Size t) => _mode == 'pages' && (_double ?? (t.width > t.height * 1.15 && t.width >= 900));

  List<List<int>> _vues = [];

  /// Deux pages côte à côte : la couverture seule, puis les pages par deux ; une page large
  /// (double page déjà dessinée en une image) reste seule.
  List<List<int>> _calculerVues(bool deux) {
    if (!deux) return [for (var i = 0; i < _n; i++) [i]];
    bool large(int i) => i < _formes.length && _formes[i] > 1;
    final v = <List<int>>[];
    var i = 0;
    while (i < _n) {
      if (i == 0 || large(i) || i + 1 >= _n || large(i + 1)) {
        v.add([i]);
        i++;
      } else {
        v.add([i, i + 1]);
        i += 2;
      }
    }
    return v;
  }

  int _vueDe(int page) {
    for (var i = 0; i < _vues.length; i++) {
      if (_vues[i].contains(page)) return i;
    }
    return 0;
  }

  String _urlPage(int n, double largeurPhysique) =>
      Api.i.image('/api/lecture/livres/${widget.livreId}/page/$n${largeurPhysique < 900 ? '?l=800' : ''}');

  String _urlMiniature(int n) => Api.i.image('/api/lecture/livres/${widget.livreId}/miniature/$n');

  void _precharger(int page) {
    final dpr = MediaQuery.devicePixelRatioOf(context);
    final l = MediaQuery.sizeOf(context).width * dpr;
    for (final p in [page + 1, page + 2, page + 3, page - 1]) {
      if (p >= 0 && p < _n) precacheImage(NetworkImage(_urlPage(p, l)), context).catchError((_) {});
    }
  }

  // ---------- déplacements ----------

  /// Page suivante (+1) ou précédente (-1) dans l'ordre de lecture.
  void _tourner(int d) {
    if (_mode == 'defilement') {
      final cible = (_page + d).clamp(0, _n);
      _allerA(cible);
      return;
    }
    final pc = _pc;
    if (pc == null || !pc.hasClients) return;
    final actuelle = pc.page?.round() ?? 0;
    final cible = (actuelle + d).clamp(0, _vues.length);
    if (cible == actuelle) return;
    if (MediaQuery.of(context).disableAnimations) {
      pc.jumpToPage(cible);
    } else {
      pc.animateToPage(cible, duration: const Duration(milliseconds: 220), curve: Curves.easeOut);
    }
  }

  /// Tourne vers la gauche ou la droite de l'écran (le sens dépend du manga ou de la BD).
  void _versGauche() => _tourner(_sens == 'rtl' && _mode == 'pages' ? 1 : -1);
  void _versDroite() => _tourner(_sens == 'rtl' && _mode == 'pages' ? -1 : 1);

  void _allerA(int page) {
    page = page.clamp(0, _n);
    if (_mode == 'defilement') {
      final sc = _sc;
      if (sc == null || !sc.hasClients) return;
      final y = page >= _n ? sc.position.maxScrollExtent : _debuts[page];
      sc.jumpTo(y.clamp(0, sc.position.maxScrollExtent));
      return;
    }
    _pc?.jumpToPage(page >= _n ? _vues.length : _vueDe(page));
  }

  void _quandVueChange(int i) {
    setState(() {
      _fin = i >= _vues.length;
      if (!_fin) _page = _vues[i].first;
      _glisse = null;
    });
    _scPage = null; // la nouvelle page aura le sien (l'ancien reste à la page qui s'en va)
    if (_fin) {
      _envoyer();
      WidgetsBinding.instance.addPostFrameCallback((_) => _focusFin.requestFocus());
    } else {
      _enregistrerBientot();
      _precharger(_page);
      if (!_barre) _focus.requestFocus();
    }
  }

  void _quandDefile() {
    final sc = _sc;
    if (sc == null || !sc.hasClients || _debuts.isEmpty) return;
    final y = sc.offset + sc.position.viewportDimension * 0.35;
    var p = 0;
    while (p + 1 < _n && _debuts[p + 1] <= y) {
      p++;
    }
    final fin = sc.offset >= sc.position.maxScrollExtent - 4 && sc.position.maxScrollExtent > 0;
    if (p != _page || fin != _fin) {
      setState(() {
        _page = p;
        _fin = fin;
      });
      if (fin) {
        _envoyer();
        if (!_barre) WidgetsBinding.instance.addPostFrameCallback((_) => _focusFin.requestFocus());
      } else {
        _enregistrerBientot();
        _precharger(p);
        if (!_barre && !_focus.hasPrimaryFocus) _focus.requestFocus();
      }
    }
  }

  void _montrerBarre(bool v) {
    setState(() => _barre = v);
    if (v) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _focusCurseur.requestFocus());
    } else {
      _focus.requestFocus();
    }
  }

  void _changer(VoidCallback f) {
    final page = _page;
    setState(f);
    _garderReglages();
    // Les vues changent : on revient à la même page.
    WidgetsBinding.instance.addPostFrameCallback((_) => _allerA(page));
  }

  // ---------- clavier et télécommande ----------

  KeyEventResult _touche(FocusNode _, KeyEvent e) {
    if (e is! KeyDownEvent && e is! KeyRepeatEvent) return KeyEventResult.ignored;
    final k = e.logicalKey;
    if (k == LogicalKeyboardKey.escape) {
      _barre ? _montrerBarre(false) : Navigator.of(context).maybePop();
      return KeyEventResult.handled;
    }
    // Barre ouverte, ou écran de fin : les flèches passent d'un bouton à l'autre.
    if (_barre || (_fin && k != LogicalKeyboardKey.arrowLeft && k != LogicalKeyboardKey.arrowRight)) return KeyEventResult.ignored;
    final largeur = _scPage != null && _scPage!.hasClients;
    if (k == LogicalKeyboardKey.arrowLeft) {
      _versGauche();
    } else if (k == LogicalKeyboardKey.arrowRight) {
      _versDroite();
    } else if (k == LogicalKeyboardKey.pageDown || k == LogicalKeyboardKey.space) {
      _tourner(1);
    } else if (k == LogicalKeyboardKey.pageUp) {
      _tourner(-1);
    } else if (k == LogicalKeyboardKey.home) {
      _allerA(0);
    } else if (k == LogicalKeyboardKey.end) {
      _allerA(_n - 1);
    } else if (k == LogicalKeyboardKey.arrowDown || k == LogicalKeyboardKey.arrowUp) {
      final bas = k == LogicalKeyboardKey.arrowDown;
      final sc = _mode == 'defilement' ? _sc : (largeur ? _scPage : null);
      if (sc != null && sc.hasClients) {
        final pas = sc.position.viewportDimension * 0.7 * (bas ? 1 : -1);
        final reduit = MediaQuery.of(context).disableAnimations;
        final cible = (sc.offset + pas).clamp(0.0, sc.position.maxScrollExtent);
        if (cible == sc.offset && _mode == 'pages') {
          _tourner(bas ? 1 : -1); // bas de la page atteint : page suivante
        } else if (reduit) {
          sc.jumpTo(cible);
        } else {
          sc.animateTo(cible, duration: const Duration(milliseconds: 180), curve: Curves.easeOut);
        }
      } else if (bas) {
        _montrerBarre(true);
      }
    } else if (k == LogicalKeyboardKey.enter || k == LogicalKeyboardKey.select || k == LogicalKeyboardKey.numpadEnter ||
        k == LogicalKeyboardKey.gameButtonA) {
      _montrerBarre(true);
    } else {
      return KeyEventResult.ignored;
    }
    return KeyEventResult.handled;
  }

  // ---------- écran ----------

  @override
  Widget build(BuildContext context) {
    if (_erreur != null) {
      return Scaffold(
        backgroundColor: Colors.black,
        body: Stack(children: [
          MessageErreur(_erreur!, onReessayer: () {
            setState(() => _erreur = null);
            _charger();
          }),
          Positioned(left: 18, top: 18, child: BoutonVerre(icone: Icons.arrow_back_rounded, infobulle: 'Retour', onPressed: () => Navigator.of(context).pop())),
        ]),
      );
    }
    if (_l == null) return const Scaffold(backgroundColor: Colors.black, body: Center(child: CircularProgressIndicator()));

    return PopScope(
      canPop: !_barre,
      onPopInvokedWithResult: (fait, _) {
        if (!fait) _montrerBarre(false);
      },
      child: Scaffold(
        backgroundColor: Colors.black,
        body: Focus(
          focusNode: _focus,
          onKeyEvent: _touche,
          autofocus: true,
          child: LayoutBuilder(builder: (context, c) {
            final taille = Size(c.maxWidth, c.maxHeight);
            return Stack(children: [
              Positioned.fill(child: _pagesAvecConfort(_mode == 'defilement' ? _bande(taille) : _feuilles(taille))),
              _haut(),
              _bas(taille),
            ]);
          }),
        ),
      ),
    );
  }

  /// Mode nuit : pages plus sombres et plus chaudes (moins de bleu). Ordinateur : la luminosité est un voile noir
  /// (on ne touche pas à l'écran de l'ordinateur).
  Widget _pagesAvecConfort(Widget pages) {
    Widget w = pages;
    if (_nuit) w = ColorFiltered(colorFilter: const ColorFilter.mode(Color(0xFFC8AE8C), BlendMode.modulate), child: w);
    if (!Platform.isAndroid && _lumiere >= 0) {
      w = Stack(children: [
        Positioned.fill(child: w),
        Positioned.fill(child: IgnorePointer(child: ColoredBox(color: Colors.black.withValues(alpha: (1 - _lumiere) * 0.8)))),
      ]);
    }
    return w;
  }

  /// Zones de toucher : bord gauche / bord droit = tourner, milieu = barre.
  Widget _zones(Widget enfant, double largeur) => GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTapUp: (d) {
          final x = d.localPosition.dx / largeur;
          if (_mode == 'pages' && !_fin && x < 0.3) {
            _versGauche();
            if (_barre) _montrerBarre(false);
          } else if (_mode == 'pages' && !_fin && x > 0.7) {
            _versDroite();
            if (_barre) _montrerBarre(false);
          } else {
            _montrerBarre(!_barre);
          }
        },
        child: enfant,
      );

  // Page par page.
  Widget _feuilles(Size taille) {
    final deux = _deuxPages(taille);
    final cle = '$deux-$_n-$_sens';
    if (cle != _clePc || _pc == null) {
      _vues = _calculerVues(deux);
      _pc?.dispose();
      _pc = PageController(initialPage: _fin ? _vues.length : _vueDe(_page));
      _clePc = cle;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _precharger(_page);
      });
    }
    final dpr = MediaQuery.devicePixelRatioOf(context);
    return Listener(
      onPointerSignal: (s) {
        // Molette : page suivante / précédente (sauf dans une page ajustée en largeur, où l'on descend).
        if (s is PointerScrollEvent && !(_scPage?.hasClients ?? false)) {
          final maintenant = DateTime.now();
          if (maintenant.difference(_derniereMolette).inMilliseconds < 280) return;
          _derniereMolette = maintenant;
          _tourner(s.scrollDelta.dy > 0 ? 1 : -1);
        }
      },
      child: _zones(
        PageView.builder(
          controller: _pc,
          reverse: _sens == 'rtl',
          itemCount: _vues.length + 1,
          onPageChanged: _quandVueChange,
          itemBuilder: (context, i) {
            if (i >= _vues.length) return _ecranFin();
            final pages = _vues[i];
            if (pages.length == 1) {
              final n = pages.first;
              if (_ajuster == 'largeur' && !deux) { // « Largeur » : seulement en mode une page
                final sc = i == _vueDe(_page) ? (_scPage ??= ScrollController()) : null;
                return SingleChildScrollView(
                  controller: sc,
                  child: Center(
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 1400),
                      child: _Feuille(url: _urlPage(n, taille.width * dpr), fit: BoxFit.fitWidth, forme: _forme(n)),
                    ),
                  ),
                );
              }
              return Center(child: _Feuille(url: _urlPage(n, taille.width * dpr), fit: BoxFit.contain, forme: _forme(n)));
            }
            // Deux pages : la première à droite pour un manga.
            final ordre = _sens == 'rtl' ? pages.reversed.toList() : pages;
            return Row(children: [
              for (final (j, n) in ordre.indexed)
                Expanded(
                  child: Align(
                    alignment: j == 0 ? Alignment.centerRight : Alignment.centerLeft,
                    child: _Feuille(url: _urlPage(n, taille.width / 2 * dpr), fit: BoxFit.contain, forme: _forme(n)),
                  ),
                ),
            ]);
          },
        ),
        taille.width,
      ),
    );
  }

  double _forme(int n) => n < _formes.length && _formes[n] > 0 ? _formes[n] : 0.66;

  // Défilement : une longue bande, pages collées les unes aux autres.
  Widget _bande(Size taille) {
    final largeur = math.min(taille.width, 760.0);
    if (largeur != _largeurBande || _sc == null || _hauteurs.length != _n) {
      _largeurBande = largeur;
      _hauteurs = [for (var i = 0; i < _n; i++) largeur / _forme(i)];
      _debuts = [];
      var y = 0.0;
      for (final h in _hauteurs) {
        _debuts.add(y);
        y += h;
      }
      final depart = _page < _debuts.length ? _debuts[_page] : 0.0;
      _sc?.dispose();
      _sc = ScrollController(initialScrollOffset: depart)..addListener(_quandDefile);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _precharger(_page);
      });
    }
    final dpr = MediaQuery.devicePixelRatioOf(context);
    return _zones(
      ListView.builder(
        controller: _sc,
        itemCount: _n + 1,
        cacheExtent: taille.height * 2,
        itemExtentBuilder: (i, _) => i < _n ? _hauteurs[i] : math.max(360, taille.height * 0.6),
        itemBuilder: (_, i) => i >= _n
            ? _ecranFin()
            : Center(
                child: SizedBox(
                  width: largeur,
                  height: _hauteurs[i],
                  child: _Feuille(url: _urlPage(i, largeur * dpr), fit: BoxFit.fill, forme: _forme(i)),
                ),
              ),
      ),
      taille.width,
    );
  }

  Widget _ecranFin() {
    final suivant = _l!['suivant'] as Map<String, dynamic>?;
    return Center(
      child: Verre(
        padding: const EdgeInsets.all(32),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Icon(Icons.auto_stories_rounded, size: 44, color: Couleurs.ambre),
          const SizedBox(height: 12),
          Text('Fin · ${nomTome(_l!)}', style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w800)),
          const SizedBox(height: 6),
          Text('${_l!['serie']}', style: const TextStyle(color: Couleurs.texteDoux)),
          const SizedBox(height: 22),
          Wrap(spacing: 12, runSpacing: 12, alignment: WrapAlignment.center, children: [
            if (suivant != null)
              FilledButton.icon(
                focusNode: _focusFin,
                onPressed: () => Navigator.of(context).pushReplacement(PageRouteBuilder(
                  pageBuilder: (_, __, ___) => EcranLiseuse(livreId: suivant['id'] as int),
                  transitionsBuilder: (_, a, __, e) => FadeTransition(opacity: a, child: e),
                )),
                icon: const Icon(Icons.skip_next_rounded),
                label: Text('${nomTome(suivant)} ▸'),
              ),
            OutlinedButton.icon(
              focusNode: suivant == null ? _focusFin : null,
              onPressed: () => Navigator.of(context).pop(),
              icon: const Icon(Icons.arrow_back_rounded),
              label: const Text('Retour à la série'),
            ),
          ]),
        ]),
      ),
    );
  }

  // ---------- barres ----------

  String get _libellePage {
    if (_fin) return 'Fin';
    final v = _mode == 'pages' && _vues.isNotEmpty ? _vues[_vueDe(_page)] : [_page];
    return v.length == 2 ? 'Pages ${v[0] + 1}–${v[1] + 1} / $_n' : 'Page ${v[0] + 1} / $_n';
  }

  Widget _haut() {
    final l = _l!;
    return Positioned(
      left: 0,
      right: 0,
      top: 0,
      child: IgnorePointer(
        ignoring: !_barre,
        child: AnimatedOpacity(
          opacity: _barre ? 1 : 0,
          duration: Duration(milliseconds: MediaQuery.of(context).disableAnimations ? 0 : 180),
          child: Container(
            padding: EdgeInsets.fromLTRB(18, 12 + MediaQuery.paddingOf(context).top, 24, 12),
            decoration: BoxDecoration(
              color: const Color(0xFF0D0E12).withValues(alpha: 0.9),
              border: const Border(bottom: BorderSide(color: Couleurs.ligne)),
            ),
            child: Row(children: [
              OutlinedButton.icon(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.arrow_back_rounded, size: 18),
                label: const Text('Retour'),
              ),
              const SizedBox(width: 16),
              Expanded(
                child: Text.rich(
                  TextSpan(children: [
                    TextSpan(text: '${l['serie']}', style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 17)),
                    if ((l['tome'] ?? 0) > 0) TextSpan(text: '  ·  ${nomTome(l)}', style: const TextStyle(color: Couleurs.texteDoux)),
                  ]),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              Text(_libellePage, style: const TextStyle(color: Couleurs.texteDoux, fontSize: 14)),
            ]),
          ),
        ),
      ),
    );
  }

  Widget _bas(Size taille) {
    final pages = _mode == 'pages';
    final deux = _deuxPages(taille);
    final maxi = pages ? _vues.length - 1 : _n - 1;
    final actuel = pages ? _vueDe(_page) : _page;
    final rtl = pages && _sens == 'rtl';
    Widget choix(String texte, IconData icone, bool actif, VoidCallback f) => Padding(
          padding: const EdgeInsets.all(4),
          child: OutlinedButton.icon(
            onPressed: f,
            style: OutlinedButton.styleFrom(
              foregroundColor: actif ? Couleurs.ambre : Couleurs.texte,
              backgroundColor: actif ? Couleurs.ambre.withValues(alpha: 0.12) : Couleurs.surfaceHaute,
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
              side: BorderSide(color: actif ? Couleurs.ambre : Couleurs.ligne),
            ),
            icon: Icon(icone, size: 18),
            label: Text(texte, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
          ),
        );
    final debut = math.max(0, _page - 3), fin = math.min(_n - 1, _page + 3);
    final vignettes = [for (var i = debut; i <= fin; i++) i];
    return Positioned(
      left: 0,
      right: 0,
      bottom: 18 + MediaQuery.paddingOf(context).bottom,
      child: IgnorePointer(
        ignoring: !_barre,
        child: AnimatedOpacity(
          opacity: _barre ? 1 : 0,
          duration: Duration(milliseconds: MediaQuery.of(context).disableAnimations ? 0 : 180),
          child: Center(
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: math.min(1060, taille.width - 24)),
              // Panneau sombre (pas de verre clair : sur une page blanche, il deviendrait illisible).
              child: Container(
                padding: const EdgeInsets.fromLTRB(18, 14, 18, 10),
                decoration: BoxDecoration(
                  color: const Color(0xFF16181F).withValues(alpha: 0.94),
                  border: Border.all(color: Couleurs.ligne),
                  borderRadius: BorderRadius.circular(22),
                  boxShadow: const [BoxShadow(color: Colors.black54, blurRadius: 24)],
                ),
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  if (_n > 1 && taille.height > 500)
                    SizedBox(
                      height: 66,
                      child: Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        textDirection: rtl ? TextDirection.rtl : TextDirection.ltr,
                        children: [
                          for (final i in vignettes)
                            Padding(
                              padding: const EdgeInsets.symmetric(horizontal: 3),
                              child: GestureDetector(
                                onTap: () => _allerA(i),
                                child: Container(
                                  decoration: BoxDecoration(
                                    border: Border.all(color: i == _page ? Couleurs.ambre : Colors.transparent, width: 2),
                                    borderRadius: BorderRadius.circular(5),
                                  ),
                                  child: Opacity(
                                    opacity: i == _page ? 1 : 0.55,
                                    child: ClipRRect(
                                      borderRadius: BorderRadius.circular(3),
                                      child: Image.network(_urlMiniature(i), height: 60, fit: BoxFit.contain, gaplessPlayback: true,
                                          errorBuilder: (_, __, ___) => const SizedBox(width: 40)),
                                    ),
                                  ),
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  if (maxi > 0)
                    Directionality(
                      textDirection: rtl ? TextDirection.rtl : TextDirection.ltr,
                      child: Row(children: [
                        Text('1', style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13)),
                        Expanded(
                          child: Slider(
                            focusNode: _focusCurseur,
                            value: (_glisse ?? actuel.toDouble()).clamp(0, maxi.toDouble()),
                            max: maxi.toDouble(),
                            divisions: maxi,
                            label: pages ? 'Page ${_vues[(_glisse ?? actuel.toDouble()).round().clamp(0, maxi)].first + 1}' : 'Page ${(_glisse ?? actuel.toDouble()).round() + 1}',
                            onChanged: (v) {
                              setState(() => _glisse = v);
                              _saut?.cancel();
                              _saut = Timer(const Duration(milliseconds: 250), () => _allerVers(v.round()));
                            },
                            onChangeEnd: (v) {
                              _saut?.cancel();
                              _allerVers(v.round());
                            },
                          ),
                        ),
                        Text('$_n', style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13)),
                      ]),
                    ),
                  Row(children: [
                    const Padding(
                      padding: EdgeInsets.only(left: 4, right: 2),
                      child: Icon(Icons.brightness_low_rounded, size: 20, color: Couleurs.texteDoux),
                    ),
                    Expanded(
                      child: Slider(
                        value: _lumiere < 0 ? 1 : _lumiere,
                        min: 0.02,
                        label: 'Luminosité',
                        semanticFormatterCallback: (v) => 'Luminosité ${(v * 100).round()} %',
                        onChanged: (v) => _changerConfort(lumiere: v),
                      ),
                    ),
                    const Icon(Icons.brightness_high_rounded, size: 20, color: Couleurs.texteDoux),
                    choix('Auto', Icons.brightness_auto_rounded, _lumiere < 0, () => _changerConfort(lumiere: -1)),
                    choix('Nuit', Icons.nightlight_round, _nuit, () => _changerConfort(nuit: !_nuit)),
                  ]),
                  Wrap(alignment: WrapAlignment.center, children: [
                    choix('Droite → gauche', Icons.west_rounded, pages && _sens == 'rtl', () => _changer(() {
                          _mode = 'pages';
                          _sens = 'rtl';
                        })),
                    choix('Gauche → droite', Icons.east_rounded, pages && _sens == 'ltr', () => _changer(() {
                          _mode = 'pages';
                          _sens = 'ltr';
                        })),
                    choix('Défilement', Icons.south_rounded, !pages, () => _changer(() => _mode = 'defilement')),
                    if (pages) const SizedBox(width: 14),
                    if (pages) choix('1 page', Icons.crop_portrait_rounded, !deux, () => _changer(() => _double = false)),
                    if (pages && taille.width >= 700) choix('2 pages', Icons.menu_book_rounded, deux, () => _changer(() => _double = true)),
                    if (pages && !deux) const SizedBox(width: 14),
                    if (pages && !deux) choix('Hauteur', Icons.height_rounded, _ajuster == 'hauteur', () => _changer(() => _ajuster = 'hauteur')),
                    if (pages && !deux) choix('Largeur', Icons.width_full_rounded, _ajuster == 'largeur', () => _changer(() => _ajuster = 'largeur')),
                  ]),
                ]),
              ),
            ),
          ),
        ),
      ),
    );
  }

  /// Le curseur : une vue (mode page) ou une page (défilement).
  void _allerVers(int v) {
    if (!mounted) return;
    if (_mode == 'pages') {
      if (v >= 0 && v < _vues.length) _pc?.jumpToPage(v);
    } else {
      _allerA(v);
    }
    setState(() => _glisse = null);
  }
}

/// Une page : image du serveur, roue pendant le chargement, message si elle manque.
class _Feuille extends StatelessWidget {
  final String url;
  final BoxFit fit;
  final double forme;
  const _Feuille({required this.url, required this.fit, required this.forme});

  @override
  Widget build(BuildContext context) {
    return Image.network(
      url,
      fit: fit,
      gaplessPlayback: true,
      filterQuality: FilterQuality.medium,
      loadingBuilder: (_, enfant, p) => p == null
          ? enfant
          : AspectRatio(
              aspectRatio: forme,
              child: const Center(child: SizedBox(width: 34, height: 34, child: CircularProgressIndicator(strokeWidth: 3))),
            ),
      errorBuilder: (_, __, ___) => AspectRatio(
        aspectRatio: forme,
        child: const Center(child: Text('Page illisible', style: TextStyle(color: Couleurs.texteDoux))),
      ),
    );
  }
}
