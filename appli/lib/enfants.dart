// Profils enfants : le bouton « Enfants » des fiches (profils adultes seulement) pour cacher ou montrer un titre
// à tous les profils enfants, et le choix de l'âge à la création d'un profil.

import 'package:flutter/material.dart';

import 'api.dart';
import 'theme.dart';

/// Les âges proposés pour un profil (0 = adulte).
const agesProfil = <(int, String)>[(0, 'Adulte'), (6, 'Jusqu’à 6 ans'), (10, 'Jusqu’à 10 ans'), (12, 'Jusqu’à 12 ans'), (16, 'Jusqu’à 16 ans')];

/// Ce que dit le serveur d'un titre : {"choix": "" | "cacher" | "montrer", "ages": [6, 10, …]} (âges qui le voient d'après la règle).
String resumeEnfants(Map<String, dynamic> e) {
  final choix = (e['choix'] ?? '') as String;
  if (choix == 'cacher') return 'Caché à tous les enfants';
  if (choix == 'montrer') return 'Montré à tous les enfants';
  if (choix == 'enfants') return 'Seulement pour les enfants';
  final ages = ((e['ages'] ?? []) as List).cast<int>();
  if (ages.isEmpty) return 'Pas pour les enfants (adultes seulement)';
  if (ages.first == 6) return 'Pour tous les enfants';
  return 'Pour les enfants à partir de ${ages.first == 16 ? 13 : ages.first == 12 ? 11 : 7} ans';
}

/// Le bouton à mettre dans la rangée de boutons d'une fiche. Rien pour un profil enfant (le serveur n'envoie pas « enfants »).
Widget boutonEnfants(BuildContext context, {required String genre, required int id, required dynamic enfants, required VoidCallback apres}) {
  if (enfants is! Map<String, dynamic>) return const SizedBox.shrink();
  final choix = (enfants['choix'] ?? '') as String;
  return IconButton.filledTonal(
    style: IconButton.styleFrom(backgroundColor: Colors.white.withValues(alpha: 0.16), foregroundColor: Colors.white),
    tooltip: 'Enfants : ${resumeEnfants(enfants)}',
    onPressed: () async {
      final choisi = await showDialog<String>(context: context, builder: (_) => _DialogueEnfants(genre: genre, id: id, enfants: enfants));
      if (choisi == null || !context.mounted) return;
      if (choisi == 'enfants') {
        // Le titre n'est plus visible dans ce profil adulte : on quitte sa fiche.
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(
            content: Text('Réservé aux enfants : il n’apparaît plus dans les profils adultes. Pour l’annuler : réglages du serveur, « Profils et enfants ».')));
        Navigator.of(context).maybePop();
      } else {
        apres();
      }
    },
    icon: Icon(choix == 'cacher' ? Icons.no_accounts_rounded : choix == 'montrer' || choix == 'enfants' ? Icons.child_care_rounded : Icons.family_restroom_rounded),
  );
}

class _DialogueEnfants extends StatefulWidget {
  final String genre;
  final int id;
  final Map<String, dynamic> enfants;
  const _DialogueEnfants({required this.genre, required this.id, required this.enfants});
  @override
  State<_DialogueEnfants> createState() => _DialogueEnfantsState();
}

class _DialogueEnfantsState extends State<_DialogueEnfants> {
  late String _choix = (widget.enfants['choix'] ?? '') as String;
  String? _erreur;
  bool _attente = false;

  Future<void> _valider() async {
    setState(() => _attente = true);
    try {
      await Api.i.post('/api/${widget.genre == 'film' ? 'films' : 'series'}/${widget.id}/enfants', {'choix': _choix});
      if (mounted) Navigator.of(context).pop(_choix);
    } catch (e) {
      setState(() {
        _erreur = '$e';
        _attente = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final regle = resumeEnfants({'ages': widget.enfants['ages']});
    Widget option(String valeur, String titre, String sous) => RadioListTile<String>(
          value: valeur,
          groupValue: _choix,
          onChanged: (v) => setState(() => _choix = v!),
          title: Text(titre),
          subtitle: Text(sous, style: const TextStyle(color: Couleurs.texteDoux)),
          contentPadding: EdgeInsets.zero,
        );
    return AlertDialog(
      title: const Text('Et les enfants ?'),
      content: SizedBox(
        width: 440,
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          option('', 'Suivre son âge', regle),
          option('cacher', 'Cacher à tous les enfants', 'Même s’il est classé tous publics'),
          option('montrer', 'Montrer à tous les enfants', 'Même s’il est classé pour les plus grands'),
          option('enfants', 'Seulement pour les enfants', 'Montré aux enfants, caché dans les profils adultes'),
          if (_erreur != null) Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Annuler')),
        FilledButton(autofocus: true, onPressed: _attente ? null : _valider, child: const Text('Valider')),
      ],
    );
  }
}
