// Sous-titres ajoutés à la main : un fichier .srt, .vtt ou .ass choisi sur l'ordinateur ou le téléphone, envoyé au serveur
// pour un film ou un épisode. Ensuite, tous les lecteurs (PC, téléphone, télé) le proposent dans le menu des sous-titres.
// Les fichiers posés à côté de la vidéo (« Film.fr.srt ») sont trouvés tout seuls par le serveur.

import 'dart:io';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';

import 'api.dart';
import 'theme.dart';

/// Un enfant n'ajoute ni ne retire de sous-titres (le serveur refuse aussi).
bool get peutGererSousTitres => !(Api.i.profil?.enfant ?? false);

/// L'appli Android est celle de la télé : pas de fichiers à choisir, on ajoute depuis l'ordinateur.
bool get peutChoisirFichier => !Platform.isAndroid;

const _langues = [('fr', 'Français'), ('en', 'Anglais'), ('es', 'Espagnol'), ('de', 'Allemand'), ('it', 'Italien'), ('ja', 'Japonais'), ('', 'Autre langue')];

/// Choisit un fichier, demande la langue, l'envoie. Renvoie la nouvelle liste, ou null (annulé ou erreur, déjà expliquée).
Future<List<Map<String, dynamic>>?> ajouterSousTitres(BuildContext context, int fichierId) async {
  dynamic choix;
  try {
    choix = await FilePicker.pickFiles(
        dialogTitle: 'Choisis un fichier de sous-titres', type: FileType.custom, allowedExtensions: ['srt', 'vtt', 'ass', 'ssa']);
  } catch (e) {
    if (context.mounted) _dire(context, 'Impossible d’ouvrir le choix de fichier sur cet appareil ($e)', erreur: true);
    return null;
  }
  final PlatformFile? f = choix?.files.firstOrNull;
  if (f == null || !context.mounted) return null;
  final octets = f.path != null ? await File(f.path!).readAsBytes() : null;
  if (octets == null || !context.mounted) return null;
  // la langue : devinée d'après le nom du fichier (« .fr. », « french »…), à confirmer
  final n = f.name.toLowerCase();
  final devinee = RegExp(r'[._ -](fr|fre|fra|french|vf|vostfr)[._ -]').hasMatch(n)
      ? 'fr'
      : RegExp(r'[._ -](en|eng|english)[._ -]').hasMatch(n)
          ? 'en'
          : 'fr';
  final langue = await showDialog<String>(
    context: context,
    builder: (ctx) => SimpleDialog(
      title: Text('Langue de « ${f.name} »'),
      children: [
        for (final l in _langues)
          SimpleDialogOption(
            onPressed: () => Navigator.of(ctx).pop(l.$1),
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 6),
              child: Row(children: [
                SizedBox(width: 26, child: l.$1 == devinee ? const Icon(Icons.star_rounded, size: 18, color: Couleurs.ambre) : null),
                Text(l.$2, style: const TextStyle(fontSize: 16)),
              ]),
            ),
          ),
      ],
    ),
  );
  if (langue == null || !context.mounted) return null;
  try {
    final l = await Api.i.envoyerImage('/api/fichiers/$fichierId/sous-titres', octets, {'langue': langue}) as List;
    if (context.mounted) _dire(context, 'Sous-titres ajoutés : ils sont dans le menu des sous-titres du lecteur.');
    return l.cast<Map<String, dynamic>>();
  } catch (e) {
    if (context.mounted) _dire(context, '$e', erreur: true);
    return null;
  }
}

/// La fenêtre « Sous-titres » d'un film ou d'un épisode : ceux en plus, les retirer, en ajouter.
Future<void> gererSousTitres(BuildContext context, int fichierId, String titre) =>
    showDialog(context: context, builder: (_) => _Fenetre(fichierId: fichierId, titre: titre));

class _Fenetre extends StatefulWidget {
  final int fichierId;
  final String titre;
  const _Fenetre({required this.fichierId, required this.titre});
  @override
  State<_Fenetre> createState() => _FenetreState();
}

class _FenetreState extends State<_Fenetre> {
  List<Map<String, dynamic>>? _l;
  String? _erreur;

  @override
  void initState() {
    super.initState();
    Api.i.get('/api/fichiers/${widget.fichierId}/sous-titres').then((v) {
      if (mounted) setState(() => _l = (v as List).cast<Map<String, dynamic>>());
    }, onError: (e) {
      if (mounted) setState(() => _erreur = '$e');
    });
  }

  Future<void> _retirer(Map<String, dynamic> s) async {
    try {
      final v = await Api.i.envoyer('DELETE', s['url'] as String, const {}) as List;
      setState(() => _l = v.cast<Map<String, dynamic>>());
    } catch (e) {
      if (mounted) _dire(context, '$e', erreur: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = _l;
    return AlertDialog(
      title: Text('Sous-titres · ${widget.titre}'),
      content: SizedBox(
        width: 520,
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('Ceux du fichier vidéo sont toujours là. Ici, ceux en plus : un fichier .srt, .vtt ou .ass ajouté, ou posé à côté de la vidéo avec le même nom.',
              style: TextStyle(color: Couleurs.texteDoux)),
          const SizedBox(height: 12),
          if (_erreur != null) Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
          if (l == null && _erreur == null) const Center(child: Padding(padding: EdgeInsets.all(12), child: CircularProgressIndicator())),
          if (l != null && l.isEmpty) const Text('Aucun pour l’instant.', style: TextStyle(color: Couleurs.texteFaible)),
          for (final s in l ?? const <Map<String, dynamic>>[])
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.subtitles_outlined, color: Couleurs.ambre),
              title: Text('${s['nom']}'),
              subtitle: Text(s['source'] == 'dossier' ? 'Fichier à côté de la vidéo' : 'Ajouté depuis Kino · .${s['format']}',
                  style: const TextStyle(color: Couleurs.texteDoux)),
              trailing: s['source'] == 'ajout' && peutGererSousTitres
                  ? IconButton(tooltip: 'Retirer ces sous-titres', icon: const Icon(Icons.delete_outline_rounded), onPressed: () => _retirer(s))
                  : null,
            ),
          if (!peutChoisirFichier) ...[
            const SizedBox(height: 10),
            const Text('Pour en ajouter : depuis Kino sur l’ordinateur (même fiche, bouton Sous-titres), ou en posant le fichier à côté de la vidéo.',
                style: TextStyle(color: Couleurs.texteFaible, fontSize: 13)),
          ],
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Fermer')),
        if (peutGererSousTitres && peutChoisirFichier)
          FilledButton.icon(
            autofocus: true,
            onPressed: () async {
              final n = await ajouterSousTitres(context, widget.fichierId);
              if (n != null && mounted) setState(() => _l = n);
            },
            icon: const Icon(Icons.add_rounded),
            label: const Text('Ajouter un fichier…'),
          ),
      ],
    );
  }
}

void _dire(BuildContext context, String texte, {bool erreur = false}) => ScaffoldMessenger.of(context)
    .showSnackBar(SnackBar(content: Text(texte), backgroundColor: erreur ? Couleurs.rouge : null, duration: Duration(seconds: erreur ? 6 : 4)));
