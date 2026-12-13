// Kino — appli PC (Windows, Ubuntu) et télé (Android TV). Les films sont lus directement sur le NAS ;
// le serveur fournit la bibliothèque, les profils et la reprise de lecture.

import 'dart:io';

import 'package:flutter/material.dart';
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
        child: _aLEchelle(context, enfant!),
      ),
      home: Api.i.base.isEmpty || essai['connexion'] == '1' ? const EcranConnexion() : const EcranProfils(),
    );
  }
}
