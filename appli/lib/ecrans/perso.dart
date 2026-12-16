// « Personnaliser » une fiche de film ou de série : actualiser depuis TMDB, changer l'affiche ou l'image de fond,
// corriger quand Kino s'est trompé de titre.

import 'dart:ui' as ui;

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';

import '../api.dart';
import '../tele.dart';
import '../theme.dart';
import '../widgets.dart';

/// Ouvre le menu. Renvoie l'identifiant de la fiche à afficher ensuite (il change après une correction),
/// ou null si rien n'a changé.
Future<int?> personnaliser(BuildContext context, {required String genre, required int id, required String titre, int? annee}) {
  final route = genre == 'serie' ? 'series' : 'films';
  return showDialog<int>(
    context: context,
    builder: (ctx) => _Fenetre(
      titre: 'Personnaliser',
      largeur: 460,
      enfant: Column(mainAxisSize: MainAxisSize.min, children: [
        _Choix(
          icone: Icons.refresh_rounded,
          texte: 'Actualiser les infos',
          detail: 'Relire titre, résumé et images sur TMDB',
          autofocus: true,
          onTap: () async {
            final ok = await _action(ctx, () => Api.i.post('/api/$route/$id/actualiser', {}), 'Infos actualisées');
            if (ok && ctx.mounted) Navigator.of(ctx).pop(id);
          },
        ),
        _Choix(
          icone: Icons.image_outlined,
          texte: "Changer l'affiche",
          detail: 'Choisir parmi les affiches de TMDB',
          onTap: () async {
            final ok = await _choisirImage(ctx, route: route, id: id, type: 'affiche');
            if (ok == true && ctx.mounted) Navigator.of(ctx).pop(id);
          },
        ),
        _Choix(
          icone: Icons.wallpaper_rounded,
          texte: "Changer l'image de fond",
          detail: 'La grande image en haut de la page',
          onTap: () async {
            final ok = await _choisirImage(ctx, route: route, id: id, type: 'fond');
            if (ok == true && ctx.mounted) Navigator.of(ctx).pop(id);
          },
        ),
        _Choix(
          icone: Icons.find_replace_rounded,
          texte: genre == 'serie' ? "Ce n'est pas la bonne série" : "Ce n'est pas le bon film",
          detail: 'Chercher le bon titre et corriger',
          onTap: () async {
            final nouveau = await _corriger(ctx, genre: genre, route: route, id: id, titre: titre, annee: annee);
            if (nouveau != null && ctx.mounted) Navigator.of(ctx).pop(nouveau);
          },
        ),
        _Choix(
          icone: Icons.collections_bookmark_outlined,
          texte: 'Ranger dans une saga ou un univers',
          detail: "Si Kino ne l'a pas fait tout seul",
          onTap: () async {
            final change = await showDialog<bool>(
              context: ctx,
              builder: (_) => _Fenetre(
                titre: 'Ranger « $titre »',
                largeur: 560,
                enfant: SizedBox(height: 520, child: _Groupes(route: route, id: id)),
              ),
            );
            if (change == true && ctx.mounted) Navigator.of(ctx).pop(id);
          },
        ),
      ]),
    ),
  );
}

/// Lance une action, affiche le résultat en bas de l'écran. true si elle a réussi.
Future<bool> _action(BuildContext context, Future<dynamic> Function() faire, String reussite) async {
  final messager = ScaffoldMessenger.of(context);
  try {
    await faire();
    messager.showSnackBar(SnackBar(content: Text(reussite)));
    return true;
  } catch (e) {
    messager.showSnackBar(SnackBar(content: Text('Impossible : $e')));
    return false;
  }
}

/// Saga ou univers : changer l'affiche (la carte) ou la grande image de la page.
Future<bool?> personnaliserGroupe(BuildContext context, {required String route, required Object id}) {
  return showDialog<bool>(
    context: context,
    builder: (ctx) => _Fenetre(
      titre: 'Personnaliser',
      largeur: 460,
      enfant: Column(mainAxisSize: MainAxisSize.min, children: [
        _Choix(
          icone: Icons.image_outlined,
          texte: "Changer l'affiche",
          detail: route == 'sagas' ? 'La carte de la saga (TMDB ou ton image)' : "La carte de l'univers (ou ton image)",
          autofocus: true,
          onTap: () async {
            final ok = await _choisirImage(ctx, route: route, id: id, type: 'affiche');
            if (ok == true && ctx.mounted) Navigator.of(ctx).pop(true);
          },
        ),
        _Choix(
          icone: Icons.wallpaper_rounded,
          texte: "Changer l'image de fond",
          detail: 'La grande image en haut de la page (ou ton image)',
          onTap: () async {
            final ok = await _choisirImage(ctx, route: route, id: id, type: 'fond');
            if (ok == true && ctx.mounted) Navigator.of(ctx).pop(true);
          },
        ),
      ]),
    ),
  );
}

/// Pour la porte d'essai (vérifications automatiques) seulement.
Future<bool?> essaiChoisirImage(BuildContext context, String route, Object id, String type) =>
    _choisirImage(context, route: route, id: id, type: type);

Future<bool?> _choisirImage(BuildContext context, {required String route, required Object id, required String type}) {
  final affiche = type == 'affiche';
  return showDialog<bool>(
    context: context,
    builder: (ctx) => _Fenetre(
      titre: affiche ? "Choisir l'affiche" : "Choisir l'image de fond",
      largeur: 980,
      enfant: SizedBox(
        height: 560,
        child: Chargeur<Map<String, dynamic>>(
          charger: () async => await Api.i.get('/api/$route/$id/images') as Map<String, dynamic>,
          construire: (context, d, _) {
            final l = ((affiche ? d['affiches'] : d['fonds']) as List).cast<Map<String, dynamic>>();
            final actuelle = affiche ? d['affiche_actuelle'] : d['fond_actuel'];
            // Sagas et univers : on peut aussi envoyer sa propre image (pas sur la télé : pas de fichiers à choisir)
            final persoPossible = (route == 'sagas' || route == 'univers') && !surTele;
            Future<void> monImage() async {
              final ok = await _action(ctx, () async {
                final octets = await _lireImagePerso(affiche);
                if (octets == null) throw 'aucune image choisie';
                return Api.i.envoyerImage('/api/$route/$id/image/perso', octets, {'type': type});
              }, 'Ton image est en place');
              if (ok && ctx.mounted) Navigator.of(ctx).pop(true);
            }

            Future<void> choisir(String chemin) async {
              final ok = await _action(ctx, () => Api.i.post('/api/$route/$id/image', {'type': type, 'chemin': chemin}),
                  chemin.isEmpty ? "Image d'origine remise" : 'Image changée');
              if (ok && ctx.mounted) Navigator.of(ctx).pop(true);
            }

            return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Expanded(
                child: l.isEmpty
                    ? const MessageErreur("Pas d'autre image proposée.")
                    : GridView.builder(
                        gridDelegate: SliverGridDelegateWithMaxCrossAxisExtent(
                          maxCrossAxisExtent: affiche ? 150 : 300,
                          mainAxisSpacing: 12,
                          crossAxisSpacing: 12,
                          childAspectRatio: affiche ? 2 / 3 : 16 / 9,
                        ),
                        itemCount: l.length,
                        itemBuilder: (_, i) {
                          final im = l[i];
                          final choisie = im['chemin'] == actuelle;
                          return Carte(
                            rayon: 12,
                            autofocus: i == 0,
                            onTap: () => choisir(im['chemin']),
                            child: Stack(fit: StackFit.expand, children: [
                              ClipRRect(borderRadius: BorderRadius.circular(12), child: ImageReseau(im['url'])),
                              if (choisie)
                                Container(
                                  decoration: BoxDecoration(
                                    border: Border.all(color: Couleurs.ambre, width: 3),
                                    borderRadius: BorderRadius.circular(12),
                                  ),
                                ),
                              if ((im['langue'] ?? '') != '')
                                Positioned(
                                  left: 6,
                                  top: 6,
                                  child: Container(
                                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                                    decoration: BoxDecoration(color: Colors.black.withValues(alpha: 0.7), borderRadius: BorderRadius.circular(6)),
                                    child: Text(im['langue'] == 'moi' ? 'Mon image' : '${im['langue']}'.toUpperCase(),
                                        style: const TextStyle(fontSize: 11, fontWeight: FontWeight.w700)),
                                  ),
                                ),
                            ]),
                          );
                        },
                      ),
              ),
              const SizedBox(height: 14),
              Row(children: [
                TextButton.icon(
                  onPressed: () => choisir(''),
                  icon: const Icon(Icons.restore_rounded),
                  label: const Text("Remettre l'image d'origine"),
                ),
                if (persoPossible) ...[
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: monImage,
                    icon: const Icon(Icons.add_photo_alternate_outlined),
                    label: const Text('Mon image…'),
                  ),
                ],
                const Spacer(),
                TextButton(onPressed: () => Navigator.of(ctx).pop(false), child: const Text('Fermer')),
              ]),
            ]);
          },
        ),
      ),
    ),
  );
}

Future<int?> _corriger(BuildContext context,
    {required String genre, required String route, required int id, required String titre, int? annee}) {
  return showDialog<int>(
    context: context,
    builder: (ctx) => _Fenetre(
      titre: genre == 'serie' ? 'Trouver la bonne série' : 'Trouver le bon film',
      largeur: 720,
      enfant: _Recherche(genre: genre, route: route, id: id, titre: titre, annee: annee),
    ),
  );
}

class _Recherche extends StatefulWidget {
  final String genre, route, titre;
  final int id;
  final int? annee;
  const _Recherche({required this.genre, required this.route, required this.id, required this.titre, this.annee});
  @override
  State<_Recherche> createState() => _RechercheState();
}

class _RechercheState extends State<_Recherche> {
  late final _texte = TextEditingController(text: widget.titre);
  late final _an = TextEditingController(text: (widget.annee ?? 0) > 0 ? '${widget.annee}' : '');
  Future<List>? _resultats;
  bool _enCours = false;

  @override
  void initState() {
    super.initState();
    _chercher();
  }

  void _chercher() {
    setState(() {
      _resultats = Api.i
          .get('/api/tmdb/recherche', {'genre': widget.genre, 'q': _texte.text, if (_an.text.trim().isNotEmpty) 'annee': _an.text.trim()})
          .then((v) => v as List);
    });
  }

  Future<void> _choisir(Map<String, dynamic> r) async {
    setState(() => _enCours = true);
    final messager = ScaffoldMessenger.of(context);
    try {
      final rep = await Api.i.post('/api/${widget.route}/${widget.id}/corriger', {'tmdb_id': r['tmdb_id']}) as Map<String, dynamic>;
      messager.showSnackBar(SnackBar(content: Text('Corrigé : ${r['titre']}')));
      if (mounted) Navigator.of(context).pop((rep['id'] ?? widget.id) as int);
    } catch (e) {
      messager.showSnackBar(SnackBar(content: Text('Impossible : $e')));
      if (mounted) setState(() => _enCours = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 560,
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Row(children: [
          Expanded(
            child: TextField(
              controller: _texte,
              autofocus: true,
              decoration: const InputDecoration(labelText: 'Titre', prefixIcon: Icon(Icons.search)),
              onSubmitted: (_) => _chercher(),
            ),
          ),
          const SizedBox(width: 12),
          SizedBox(
            width: 110,
            child: TextField(
              controller: _an,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(labelText: 'Année'),
              onSubmitted: (_) => _chercher(),
            ),
          ),
          const SizedBox(width: 12),
          FilledButton(onPressed: _chercher, child: const Text('Chercher')),
        ]),
        const SizedBox(height: 16),
        Expanded(
          child: _enCours
              ? const Center(child: CircularProgressIndicator())
              : FutureBuilder<List>(
                  future: _resultats,
                  builder: (context, s) {
                    if (s.hasError) return MessageErreur('${s.error}');
                    if (!s.hasData) return const Center(child: CircularProgressIndicator());
                    final l = s.data!.cast<Map<String, dynamic>>();
                    if (l.isEmpty) return const MessageErreur('Aucun résultat. Essaie le titre original, ou sans année.');
                    return ListView.separated(
                      itemCount: l.length,
                      separatorBuilder: (_, __) => const SizedBox(height: 8),
                      itemBuilder: (_, i) {
                        final r = l[i];
                        return Carte(
                          rayon: 14,
                          onTap: () => _choisir(r),
                          child: Container(
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(color: Colors.white.withValues(alpha: 0.06), borderRadius: BorderRadius.circular(14)),
                            child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                              SizedBox(
                                width: 60,
                                child: ClipRRect(
                                  borderRadius: BorderRadius.circular(8),
                                  child: AspectRatio(aspectRatio: 2 / 3, child: ImageReseau(r['affiche'])),
                                ),
                              ),
                              const SizedBox(width: 14),
                              Expanded(
                                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                  Text('${r['titre']}${(r['annee'] ?? 0) > 0 ? ' (${r['annee']})' : ''}',
                                      style: const TextStyle(fontWeight: FontWeight.w700)),
                                  if ((r['titre_original'] ?? '') != '' && r['titre_original'] != r['titre'])
                                    Text(r['titre_original'], style: const TextStyle(color: Couleurs.texteDoux, fontStyle: FontStyle.italic)),
                                  const SizedBox(height: 4),
                                  Text(r['resume'] ?? '',
                                      maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 13, color: Colors.white70)),
                                ]),
                              ),
                            ]),
                          ),
                        );
                      },
                    );
                  },
                ),
        ),
        const SizedBox(height: 8),
        Align(alignment: Alignment.centerRight, child: TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Annuler'))),
      ]),
    );
  }
}

/// Fenêtre en verre, posée au milieu de l'écran.
class _Fenetre extends StatelessWidget {
  final String titre;
  final double largeur;
  final Widget enfant;
  const _Fenetre({required this.titre, required this.largeur, required this.enfant});

  @override
  Widget build(BuildContext context) => Dialog(
        backgroundColor: Colors.transparent,
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: largeur),
          child: Verre(
            opacite: 0.12,
            padding: const EdgeInsets.all(26),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Text(titre, style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
              const SizedBox(height: 18),
              enfant,
            ]),
          ),
        ),
      );
}

class _Choix extends StatelessWidget {
  final IconData icone;
  final String texte, detail;
  final VoidCallback onTap;
  final bool autofocus;
  const _Choix({required this.icone, required this.texte, required this.detail, required this.onTap, this.autofocus = false});

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Material(
          color: Colors.white.withValues(alpha: 0.06),
          borderRadius: BorderRadius.circular(16),
          child: ListTile(
            autofocus: autofocus,
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
            leading: Icon(icone, color: Couleurs.ambre),
            title: Text(texte, style: const TextStyle(fontWeight: FontWeight.w700)),
            subtitle: Text(detail, style: const TextStyle(color: Couleurs.texteDoux)),
            onTap: onTap,
          ),
        ),
      );
}

/// Liste des sagas et univers, à cocher. Ceux que Kino a trouvés tout seul sont cochés et grisés.
class _Groupes extends StatefulWidget {
  final String route;
  final int id;
  const _Groupes({required this.route, required this.id});

  @override
  State<_Groupes> createState() => _GroupesState();
}

class _GroupesState extends State<_Groupes> {
  List<Map<String, dynamic>>? _l;
  String _filtre = '';
  bool _change = false;
  String? _erreur;

  @override
  void initState() {
    super.initState();
    _charger();
  }

  Future<void> _charger() async {
    try {
      final l = (await Api.i.get('/api/${widget.route}/${widget.id}/groupes') as List).cast<Map<String, dynamic>>();
      if (mounted) setState(() => _l = l);
    } catch (e) {
      if (mounted) setState(() => _erreur = '$e');
    }
  }

  Future<void> _basculer(Map<String, dynamic> g) async {
    final ajouter = g['ajoute'] != true;
    try {
      await Api.i.post('/api/${widget.route}/${widget.id}/groupes', {'cle': g['cle'], 'ajouter': ajouter});
      setState(() {
        g['ajoute'] = ajouter;
        _change = true;
      });
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Impossible : $e')));
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_erreur != null) return MessageErreur(_erreur!);
    final l = _l;
    if (l == null) return const Center(child: CircularProgressIndicator());
    final f = _filtre.toLowerCase();
    final vus = l.where((g) => f.isEmpty || (g['nom'] as String).toLowerCase().contains(f)).toList()
      // ceux qui contiennent déjà le titre en premier
      ..sort((a, b) => ((b['auto'] == true || b['ajoute'] == true) ? 1 : 0) - ((a['auto'] == true || a['ajoute'] == true) ? 1 : 0));
    Widget ligne(Map<String, dynamic> g) {
      final auto = g['auto'] == true;
      final coche = auto || g['ajoute'] == true;
      return CheckboxListTile(
        value: coche,
        onChanged: auto ? null : (_) => _basculer(g),
        activeColor: Couleurs.ambre,
        title: Text(g['nom']),
        subtitle: Text(
          [g['type'] == 'saga' ? 'Saga' : 'Univers', if (auto) 'trouvé par Kino', if (!auto && coche) 'ajouté à la main'].join(' · '),
          style: const TextStyle(color: Colors.white60, fontSize: 13),
        ),
        controlAffinity: ListTileControlAffinity.leading,
      );
    }

    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      TextField(
        decoration: const InputDecoration(prefixIcon: Icon(Icons.search_rounded), hintText: 'Chercher une saga ou un univers'),
        onChanged: (v) => setState(() => _filtre = v),
      ),
      const SizedBox(height: 8),
      Expanded(
        child: vus.isEmpty
            ? const MessageErreur('Aucune saga ni univers à ce nom.')
            : ListView(children: [for (final g in vus) ligne(g)]),
      ),
      const SizedBox(height: 8),
      Align(
        alignment: Alignment.centerRight,
        child: TextButton(onPressed: () => Navigator.of(context).pop(_change), child: const Text('Terminé')),
      ),
    ]);
  }
}

/// Une image du PC ou du téléphone pour une saga ou un univers. Envoyée telle quelle si elle est légère,
/// sinon réduite (affiche : 1000 px de large, fond : 1920 px). null si rien n'a été choisi.
Future<List<int>?> _lireImagePerso(bool affiche) async {
  final r = await FilePicker.pickFiles(dialogTitle: affiche ? 'Choisis une affiche' : 'Choisis une image de fond', type: FileType.image);
  if (r.isEmpty) return null;
  final octets = await r.first.readAsBytes();
  final largeurMax = affiche ? 1000 : 1920;
  final codec = await ui.instantiateImageCodec(octets); // vérifie aussi que c'est bien une image lisible
  final image = (await codec.getNextFrame()).image;
  if (octets.length <= 4 << 20 && image.width <= largeurMax * 1.5) return octets;
  final petit = await ui.instantiateImageCodec(octets, targetWidth: image.width > largeurMax ? largeurMax : image.width);
  final png = await (await petit.getNextFrame()).image.toByteData(format: ui.ImageByteFormat.png);
  return png!.buffer.asUint8List();
}
