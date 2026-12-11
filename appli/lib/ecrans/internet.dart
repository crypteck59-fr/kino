// « Hors de la maison » : se connecter avec un compte Kino pour regarder en 4G / 5G (ou se déconnecter).

import 'dart:io';

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';

/// Renvoie vrai si quelque chose a changé (connexion ou déconnexion).
Future<bool> ouvrirHorsMaison(BuildContext context) async =>
    await showDialog<bool>(context: context, builder: (_) => const DialogueHorsMaison()) == true;

class DialogueHorsMaison extends StatefulWidget {
  const DialogueHorsMaison({super.key});
  @override
  State<DialogueHorsMaison> createState() => _DialogueHorsMaisonState();
}

class _DialogueHorsMaisonState extends State<DialogueHorsMaison> {
  late final _adresse = TextEditingController(text: Api.i.internet.isNotEmpty ? Api.i.internet : Api.i.internetPropose);
  final _nom = TextEditingController();
  final _mdp = TextEditingController();
  String? _erreur;
  bool _attente = false;

  String get _appareil {
    final systeme = Platform.isAndroid ? 'Android' : Platform.isWindows ? 'Windows' : Platform.isIOS ? 'iPad / iPhone' : Platform.operatingSystem;
    try {
      return '$systeme · ${Platform.localHostname}';
    } catch (_) {
      return systeme;
    }
  }

  Future<void> _connecter() async {
    setState(() {
      _attente = true;
      _erreur = null;
    });
    try {
      await Api.i.connecterInternet(_adresse.text, _nom.text.trim(), _mdp.text, _appareil);
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      setState(() {
        _erreur = e is ErreurApi && e.code == 401 ? 'Nom ou mot de passe incorrect.' : '$e';
        _attente = false;
      });
    }
  }

  Future<void> _deconnecter() async {
    setState(() => _attente = true);
    await Api.i.deconnecterInternet();
    if (mounted) Navigator.of(context).pop(true);
  }

  @override
  Widget build(BuildContext context) {
    final connecte = Api.i.jeton.isNotEmpty;
    return AlertDialog(
      title: const Text('Hors de la maison'),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            if (connecte) ...[
              Text('Connecté avec le compte « ${Api.i.compte} ».', style: const TextStyle(fontSize: 16)),
              const SizedBox(height: 6),
              Text('Adresse internet : ${Api.i.internet}', style: const TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 6),
              Text(Api.i.surInternet ? '🌍 En ce moment : hors de la maison.' : '🏠 En ce moment : à la maison (Wi-Fi).',
                  style: const TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 10),
              const Text('Kino passe tout seul de la maison à internet.', style: TextStyle(fontSize: 13, color: Couleurs.texteFaible)),
            ] else ...[
              const Text('Pour regarder en 4G, en 5G ou chez quelqu’un : connecte-toi une fois avec ton compte Kino (créé dans les réglages du serveur). '
                  'Ensuite, Kino passe tout seul de la maison à internet.',
                  style: TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 14),
              TextField(
                  controller: _adresse,
                  keyboardType: TextInputType.url,
                  decoration: const InputDecoration(labelText: 'Adresse internet', hintText: 'https://kino.mondomaine.fr')),
              const SizedBox(height: 10),
              TextField(controller: _nom, autofocus: true, decoration: const InputDecoration(labelText: 'Nom du compte')),
              const SizedBox(height: 10),
              TextField(controller: _mdp, obscureText: true, decoration: const InputDecoration(labelText: 'Mot de passe'), onSubmitted: (_) => _connecter()),
            ],
            if (_erreur != null) Padding(padding: const EdgeInsets.only(top: 12), child: Text(_erreur!, style: const TextStyle(color: Couleurs.rouge))),
          ]),
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.of(context).pop(false), child: Text(connecte ? 'Fermer' : 'Annuler')),
        if (connecte)
          FilledButton(
              style: FilledButton.styleFrom(backgroundColor: Couleurs.rouge), onPressed: _attente ? null : _deconnecter, child: const Text('Se déconnecter'))
        else
          FilledButton(onPressed: _attente ? null : _connecter, child: const Text('Se connecter')),
      ],
    );
  }
}
