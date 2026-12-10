// Kino — appli PC (Windows, Ubuntu). Les films sont lus directement sur le NAS ;
// le serveur fournit la bibliothèque, les profils et la reprise de lecture.

import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'api.dart';
import 'ecrans/connexion.dart';
import 'ecrans/profils.dart';
import 'essai.dart';
import 'theme.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  MediaKit.ensureInitialized();
  await Api.i.charger();
  if (essai['serveur'] != null) await Api.i.enregistrer(essai['serveur']!, essai['cle'] ?? '');
  runApp(const MonLecteur());
}

class MonLecteur extends StatelessWidget {
  const MonLecteur({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Kino',
      debugShowCheckedModeBanner: false,
      theme: themeLecteur(),
      locale: const Locale('fr'),
      home: Api.i.base.isEmpty ? const EcranConnexion() : const EcranProfils(),
    );
  }
}
