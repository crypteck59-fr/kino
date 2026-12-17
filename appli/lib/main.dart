// Kino — appli PC (Windows, Ubuntu) et télé (Android TV). Les films sont lus directement sur le NAS ;
// le serveur fournit la bibliothèque, les profils et la reprise de lecture.

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'ecrans/connexion.dart';
import 'ecrans/profils.dart';
import 'essai.dart';
import 'tele.dart';
import 'theme.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // Essais (KINO_ESSAI) : réglages à part, pour ne jamais toucher ceux de l'appli de tous les jours.
  if (essai.isNotEmpty) SharedPreferences.setPrefix('essai.');
  MediaKit.ensureInitialized();
  // Télé : on se déplace à la télécommande, le cadre orange doit toujours montrer où on est.
  if (Platform.isAndroid) FocusManager.instance.highlightStrategy = FocusHighlightStrategy.alwaysTraditional;
  await Api.i.charger();
  if (essai['serveur'] != null) await Api.i.enregistrer(essai['serveur']!, essai['cle'] ?? '');
  // Essais de l'accès hors de la maison : « internet=<adresse>;jeton=<jeton> ».
  if (essai['internet'] != null) {
    Api.i.internet = essai['internet']!;
    Api.i.jeton = essai['jeton'] ?? '';
    Api.i.compte = 'essai';
  }
  // Maison ou dehors : on choisit l'adresse (1,5 s au plus).
  if (Api.i.maison.isNotEmpty) await Api.i.choisirReseau();
  // Une vraie télé ? (son affichage est mis à l'échelle de l'écran, voir _aLEchelle)
  if (Platform.isAndroid) {
    try {
      surTele = await const MethodChannel('kino/lecteur').invokeMethod<bool>('estTele') == true;
    } catch (_) {}
  }
  runApp(const MonLecteur());
  // Télé : elle se signale au serveur, pour qu'on puisse lui envoyer un film depuis l'ordinateur.
  EcouteTele.i.demarrer();
}

/// Télé : l'appli est dessinée pour un écran de 540 « points » de haut (une télé 1080p au réglage habituel).
/// Certaines télés grossissent l'affichage (moins de points) : tout débordait, les profils sortaient de l'écran.
/// On dessine alors l'appli à sa taille prévue, puis on la réduit pour remplir l'écran (la télécommande marche pareil).
Widget _aLEchelle(BuildContext context, Widget enfant) {
  final mq = MediaQuery.of(context);
  final h = mq.size.height;
  if (!surTele || h <= 0 || h >= 540) return enfant;
  final f = h / 540; // < 1
  final virtuel = mq.size / f;
  return MediaQuery(
    data: mq.copyWith(
      size: virtuel,
      devicePixelRatio: mq.devicePixelRatio * f,
      padding: mq.padding / f,
      viewPadding: mq.viewPadding / f,
      viewInsets: mq.viewInsets / f,
    ),
    child: FittedBox(
      fit: BoxFit.fill,
      alignment: Alignment.topLeft,
      child: SizedBox(width: virtuel.width, height: virtuel.height, child: enfant),
    ),
  );
}

class MonLecteur extends StatelessWidget {
  const MonLecteur({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Kino',
      navigatorKey: cleNavigation,
      debugShowCheckedModeBanner: false,
      theme: themeLecteur(),
      locale: const Locale('fr'),
      // Télécommande : le bouton OK (« select ») valide comme Entrée.
      shortcuts: {
        ...WidgetsApp.defaultShortcuts,
        const SingleActivator(LogicalKeyboardKey.select): const ActivateIntent(),
      },
      // Télécommande : ↑ ↓ sortent aussi des champs de saisie (sinon on y reste coincé).
      builder: (context, enfant) => Shortcuts(
        shortcuts: const {
          SingleActivator(LogicalKeyboardKey.arrowUp): DirectionalFocusIntent(TraversalDirection.up, ignoreTextFields: false),
          SingleActivator(LogicalKeyboardKey.arrowDown): DirectionalFocusIntent(TraversalDirection.down, ignoreTextFields: false),
        },
        child: Actions(
          actions: {DirectionalFocusIntent: _Deplacer()},
          child: _aLEchelle(context, enfant!),
        ),
      ),
      home: Api.i.base.isEmpty || essai['connexion'] == '1' ? const EcranConnexion() : const EcranProfils(),
    );
  }
}


/// Flèches de la télécommande. Le déplacement habituel colle l'élément choisi en haut de l'écran : en remontant sur
/// « Lecture », le haut de la page (l'affiche, la loupe 🔍) restait caché et on ne pouvait plus monter.
/// Ici, en montant : si on arrive près du haut de la page, ou s'il n'y a plus rien au-dessus, la page défile jusqu'en haut.
class _Deplacer extends Action<DirectionalFocusIntent> {
  static ScrollableState? _page(BuildContext? c) {
    var s = c == null || !c.mounted ? null : Scrollable.maybeOf(c);
    while (s != null && s.position.axis != Axis.vertical) {
      s = Scrollable.maybeOf(s.context);
    }
    return s;
  }

  /// L'élément de la rangée juste sous [cadre] (ou juste au-dessus si [bas] est faux), dans la même page,
  /// le plus proche horizontalement ; null s'il n'y en a pas.
  static FocusNode? _rangeeVoisine(FocusNode avant, Rect cadre, ScrollableState page, {required bool bas}) {
    final scope = avant.nearestScope;
    if (scope == null) return null;
    final voisins = [
      for (final n in scope.traversalDescendants)
        if (n != avant && n.canRequestFocus && n.context != null && n.context!.mounted &&
            n.traversalDescendants.isEmpty &&
            (bas ? n.rect.top >= cadre.bottom - 2 : n.rect.bottom <= cadre.top + 2) &&
            _page(n.context) == page)
          n,
    ];
    if (voisins.isEmpty) return null;
    // la rangée la plus proche : bords les plus près (48 px de tolérance, une rangée n'est pas toujours bien alignée)
    final bord = bas
        ? voisins.map((n) => n.rect.top).reduce((a, b) => a < b ? a : b)
        : voisins.map((n) => n.rect.bottom).reduce((a, b) => a > b ? a : b);
    final rangee = voisins.where((n) => bas ? n.rect.top <= bord + 48 : n.rect.bottom >= bord - 48).toList();
    double ecart(FocusNode n) {
      final r = n.rect;
      if (r.right < cadre.left) return cadre.left - r.right;
      if (r.left > cadre.right) return r.left - cadre.right;
      return 0; // chevauche : c'est le plus proche, en priorité au centre le plus proche
    }
    rangee.sort((a, b) {
      final c = ecart(a).compareTo(ecart(b));
      return c != 0 ? c : (a.rect.center.dx - cadre.center.dx).abs().compareTo((b.rect.center.dx - cadre.center.dx).abs());
    });
    return rangee.first;
  }

  @override
  void invoke(DirectionalFocusIntent intent) {
    final avant = FocusManager.instance.primaryFocus;
    if (avant == null) return;
    if (intent.ignoreTextFields && avant.context?.widget is EditableText) return;
    final pageAvant = _page(avant.context);
    final cadreAvant = avant.rect;
    // ↓ dans une page : la rangée juste en dessous, l'élément le plus proche. Flutter, lui, cherche d'abord
    // un élément aligné sous l'actuel, même très loin (fiche série : de la saison 3 on sautait jusqu'aux
    // acteurs, tout en bas, sur un écran vide).
    if (intent.direction == TraversalDirection.down && pageAvant != null) {
      final cible = _rangeeVoisine(avant, cadreAvant, pageAvant, bas: true);
      if (cible != null && cible.context != null) {
        cible.requestFocus();
        Scrollable.ensureVisible(cible.context!,
            alignmentPolicy: ScrollPositionAlignmentPolicy.keepVisibleAtEnd,
            duration: const Duration(milliseconds: 200), curve: Curves.easeOut);
        return;
      }
    }
    // ↑ pareil : la rangée juste au-dessus (accueil : sous la 4ᵉ affiche, il n'y a souvent rien d'aligné dans
    // « Reprendre » qui n'a que 2 ou 3 cartes, et Flutter sautait tout en haut de la page).
    var bouge = false;
    final dessus = intent.direction == TraversalDirection.up && pageAvant != null
        ? _rangeeVoisine(avant, cadreAvant, pageAvant, bas: false)
        : null;
    if (dessus != null && dessus.context != null) {
      dessus.requestFocus();
      Scrollable.ensureVisible(dessus.context!,
          alignmentPolicy: ScrollPositionAlignmentPolicy.keepVisibleAtStart,
          duration: const Duration(milliseconds: 200), curve: Curves.easeOut);
      bouge = true;
    } else {
      bouge = avant.focusInDirection(intent.direction);
    }
    final vertical = intent.direction == TraversalDirection.up || intent.direction == TraversalDirection.down;
    if (!vertical) return;
    // Le nouvel élément n'est choisi qu'un instant plus tard : on regarde après le dessin suivant.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final apres = FocusManager.instance.primaryFocus;
      final arrive = bouge && apres != null && apres != avant;
      // ↓ tout en bas d'une page : ne pas sauter dans la barre de gauche, on reste où on est.
      if (intent.direction == TraversalDirection.down) {
        if (arrive && pageAvant != null && apres.rect.right <= cadreAvant.left && avant.context != null && avant.context!.mounted) {
          avant.requestFocus();
        }
        return;
      }
      // Du haut d'une page de l'écran principal, ↑ va sur la loupe 🔍 (au lieu de sauter dans la barre de gauche).
      final r = focusRecherche.context;
      final loupeIci = r != null && r.mounted && (ModalRoute.of(r)?.isCurrent ?? false) && focusRecherche.canRequestFocus;
      var enHaut = !arrive;
      if (loupeIci && pageAvant != null && apres != focusRecherche && (!arrive || apres.rect.right <= cadreAvant.left)) {
        focusRecherche.requestFocus();
        enHaut = true;
      }
      final s = enHaut ? pageAvant : _page(apres?.context);
      if (s == null || !s.mounted || s.position.pixels <= 0) return;
      if (!enHaut) {
        // arrivé près du haut de la page (l'élément tient dans le premier écran) : on la remonte tout en haut, pour tout voir
        final ro = apres?.context?.findRenderObject();
        final vp = ro == null ? null : RenderAbstractViewport.maybeOf(ro);
        if (ro == null || vp == null || vp.getOffsetToReveal(ro, 1.0).offset > 0) return; // pas entièrement visible tout en haut : on ne remonte pas
      }
      s.position.animateTo(0, duration: const Duration(milliseconds: 250), curve: Curves.easeOut);
    });
  }
}
