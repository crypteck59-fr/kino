// Demandes par Jellyseerr : ce qui n'est pas sur le NAS peut être « demandé ».
// Le serveur Kino transmet à Jellyseerr, qui passe à Radarr / Sonarr ; une fois rangé,
// le film ou la série apparaît tout seul dans Kino.

import 'package:flutter/material.dart';

import 'api.dart';
import 'theme.dart';
import 'widgets.dart';

class Demandes {
  Demandes._();
  static final i = Demandes._();

  /// Le serveur est branché sur Jellyseerr (sinon : pas de bouton).
  bool actif = false;

  /// « film:123 » → demande | en_cours | partiel | disponible
  final etats = ValueNotifier<Map<String, String>>({});

  static String cle(String genre, int tmdb) => '$genre:$tmdb';

  String? etat(String genre, int tmdb) => etats.value[cle(genre, tmdb)];

  Future<void> verifier() async {
    try {
      final sante = await Api.i.get('/api/sante') as Map<String, dynamic>;
      actif = sante['demandes'] == true;
    } catch (_) {
      actif = false;
    }
  }

  /// Où en sont ces titres dans Jellyseerr.
  Future<void> charger(List<(String, int)> titres) async {
    if (!actif || titres.isEmpty) return;
    try {
      final r = await Api.i.post('/api/demandes/etats', {
        'titres': [for (final t in titres) {'genre': t.$1, 'tmdb': t.$2}],
      }) as Map<String, dynamic>;
      etats.value = {...etats.value, ...r.cast<String, String>()};
    } catch (_) {}
  }

  /// Texte court affiché sur l'affiche grisée.
  static String? texte(String? etat) => switch (etat) {
        'demande' => 'Demandé',
        'en_cours' => 'En téléchargement',
        'partiel' => 'En partie là',
        'disponible' => 'Arrive dans Kino',
        _ => null,
      };

  /// Demande d'un coup tous les titres manquants d'une partie d'univers.
  Future<void> demanderTous(BuildContext context, String partie, List<(String, int, String)> titres) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Demander ${titres.length} titre${titres.length > 1 ? 's' : ''} ?'),
        content: Text('Tout ce qui manque dans « $partie » sera envoyé à Jellyseerr :\n\n'
            '${titres.map((t) => '• ${t.$3}').join('\n')}'),
        actions: [
          OutlinedButton(onPressed: () => Navigator.pop(c, false), child: const Text('Annuler')),
          FilledButton(autofocus: true, onPressed: () => Navigator.pop(c, true), child: const Text('Tout demander')),
        ],
      ),
    );
    if (ok != true || !context.mounted) return;
    final messager = ScaffoldMessenger.of(context);
    var reussis = 0;
    String? souci;
    for (final t in titres) {
      try {
        final r = await Api.i.post('/api/demandes', {'genre': t.$1, 'tmdb': t.$2}) as Map<String, dynamic>;
        etats.value = {...etats.value, cle(t.$1, t.$2): r['etat'] as String};
        reussis++;
      } catch (e) {
        souci ??= '$e';
      }
    }
    messager.showSnackBar(SnackBar(
      content: Text(souci == null ? '$reussis titre${reussis > 1 ? 's' : ''} demandé${reussis > 1 ? 's' : ''} à Jellyseerr.' : '$reussis sur ${titres.length} demandés. $souci'),
    ));
  }

  /// Demande de certaines saisons d'une série (celles qui manquent) ; renvoie vrai si c'est parti.
  Future<bool> demanderSaisons(BuildContext context, {required int tmdb, required String titre, required List<int> saisons}) async {
    if (saisons.isEmpty) return false;
    final liste = saisons.length == 1 ? 'la saison ${saisons.first}' : 'les saisons ${saisons.join(', ')}';
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(saisons.length == 1 ? 'Demander la saison ${saisons.first} ?' : 'Demander ${saisons.length} saisons ?'),
        content: Text("« $titre » : Kino envoie $liste à Jellyseerr. Les épisodes apparaîtront tout seuls une fois sur le NAS."),
        actions: [
          OutlinedButton(onPressed: () => Navigator.pop(c, false), child: const Text('Annuler')),
          FilledButton.icon(
            autofocus: true,
            onPressed: () => Navigator.pop(c, true),
            icon: const Icon(Icons.download_rounded),
            label: const Text('Demander'),
          ),
        ],
      ),
    );
    if (ok != true || !context.mounted) return false;
    final messager = ScaffoldMessenger.of(context);
    try {
      await Api.i.post('/api/demandes', {'genre': 'serie', 'tmdb': tmdb, 'saisons': saisons});
      messager.showSnackBar(SnackBar(content: Text('« $titre » : $liste demandée${saisons.length > 1 ? 's' : ''} à Jellyseerr.')));
      return true;
    } catch (e) {
      messager.showSnackBar(SnackBar(content: Text('Demande impossible : $e')));
      return false;
    }
  }

  /// Fenêtre « Demander ce film ? » ; renvoie vrai si la demande est partie.
  Future<bool> proposer(BuildContext context, {required String genre, required int tmdb, required String titre, int? annee}) async {
    if (!actif) {
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text("Pas sur le NAS (les demandes ne sont pas réglées sur le serveur).")));
      return false;
    }
    final deja = texte(etat(genre, tmdb));
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => Dialog(
        backgroundColor: Colors.transparent,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 460),
          child: Verre(
            opacite: 0.12,
            padding: const EdgeInsets.all(26),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Text(deja ?? (genre == 'serie' ? 'Demander cette série ?' : 'Demander ce film ?'),
                  style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
              const SizedBox(height: 12),
              Text('$titre${annee != null && annee > 0 ? ' ($annee)' : ''}', style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
              const SizedBox(height: 8),
              Text(
                deja != null
                    ? "C'est déjà demandé à Jellyseerr. ${genre == 'serie' ? 'La série' : 'Le film'} apparaîtra dans Kino une fois sur le NAS."
                    : "Kino l'envoie à Jellyseerr${genre == 'serie' ? ' (toutes les saisons)' : ''}. Il apparaîtra tout seul une fois sur le NAS.",
                style: const TextStyle(color: Couleurs.texteDoux),
              ),
              const SizedBox(height: 22),
              Row(mainAxisAlignment: MainAxisAlignment.end, children: [
                OutlinedButton(onPressed: () => Navigator.pop(c, false), child: Text(deja != null ? 'Fermer' : 'Annuler')),
                if (deja == null) ...[
                  const SizedBox(width: 10),
                  FilledButton.icon(
                    autofocus: true,
                    onPressed: () => Navigator.pop(c, true),
                    icon: const Icon(Icons.download_rounded),
                    label: const Text('Demander'),
                  ),
                ],
              ]),
            ]),
          ),
        ),
      ),
    );
    if (ok != true || !context.mounted) return false;
    final messager = ScaffoldMessenger.of(context);
    try {
      final r = await Api.i.post('/api/demandes', {'genre': genre, 'tmdb': tmdb}) as Map<String, dynamic>;
      etats.value = {...etats.value, cle(genre, tmdb): r['etat'] as String};
      messager.showSnackBar(SnackBar(content: Text('« $titre » demandé à Jellyseerr.')));
      return true;
    } catch (e) {
      messager.showSnackBar(SnackBar(content: Text('Demande impossible : $e')));
      return false;
    }
  }
}
