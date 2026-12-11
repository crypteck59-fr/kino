// « Qui regarde ? » : choix du profil, code PIN, création et modification des profils.

import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import '../enfants.dart';
import 'connexion.dart';
import 'internet.dart';
import 'parametres.dart';
import 'coquille.dart';
import '../essai.dart';

class EcranProfils extends StatefulWidget {
  const EcranProfils({super.key});
  @override
  State<EcranProfils> createState() => _EcranProfilsState();
}

class _EcranProfilsState extends State<EcranProfils> {
  final _cle = GlobalKey();
  static bool _essaiFait = false;
  bool _modifier = false; // mode « Modifier les profils » : un clic ouvre la fiche du profil

  Future<List<Profil>> _charger() async {
    final l = await Api.i.get('/api/profils') as List;
    final profils = l.map((m) => Profil.depuis(m as Map<String, dynamic>)).toList();
    if (!_essaiFait) {
      _essaiFait = true;
      final p = profils.where((p) => p.id == essaiNombre('profil')).firstOrNull;
      if (essai['parametres'] != null) {
        WidgetsBinding.instance.addPostFrameCallback((_) => ouvrirParametres(context, rubrique: essai['parametres']));
      } else if (p != null && essai['modifier'] == '1') {
        _modifier = true;
        WidgetsBinding.instance.addPostFrameCallback((_) => _modifierProfil(p));
      } else if (p != null && !p.avecPin) {
        WidgetsBinding.instance.addPostFrameCallback((_) => _ouvrir(p));
      }
    }
    return profils;
  }

  Future<void> _ouvrir(Profil p) async {
    if (p.avecPin) {
      final code = await showDialog<String>(context: context, builder: (_) => DialoguePin(profil: p));
      if (code == null) return;
    }
    await Api.i.choisirProfil(p);
    if (!mounted) return;
    Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const Coquille()));
  }

  Future<bool> _creer() async => await showDialog<bool>(context: context, builder: (_) => const DialogueProfil()) == true;

  Future<bool> _modifierProfil(Profil p) async {
    var code = '';
    if (p.avecPin) {
      final c = await showDialog<String>(context: context, builder: (_) => DialoguePin(profil: p));
      if (c == null) return false;
      code = c;
    }
    if (!mounted) return false;
    return await showDialog<bool>(context: context, builder: (_) => DialogueProfil(profil: p, codeActuel: code)) == true;
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Stack(children: [
        const Positioned.fill(child: FondFlou(null)),
        Chargeur<List<Profil>>(
          key: _cle,
          charger: _charger,
          construire: (context, profils, recharger) => Center(
            child: SingleChildScrollView(
              padding: const EdgeInsets.all(40),
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                Text(_modifier ? 'Modifier les profils' : 'Qui regarde ?', style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800)),
                const SizedBox(height: 40),
                Wrap(spacing: 28, runSpacing: 28, alignment: WrapAlignment.center, children: [
                  for (final (i, p) in profils.indexed)
                    _CarteProfil(
                      nom: p.nom,
                      autofocus: i == 0,
                      visuel: AvatarProfil(nom: p.nom, avatar: p.avatar),
                      cadenas: p.avecPin,
                      crayon: _modifier,
                      onTap: () async {
                        if (!_modifier) return _ouvrir(p);
                        if (await _modifierProfil(p)) recharger();
                      },
                    ),
                  if (!_modifier && !Api.i.surInternet) // hors de la maison : les profils se gèrent à la maison
                    _CarteProfil(
                      nom: 'Ajouter',
                      autofocus: profils.isEmpty,
                      visuel: Container(
                        width: 120,
                        height: 120,
                        decoration: BoxDecoration(
                          border: Border.all(color: Couleurs.ligne, width: 2),
                          borderRadius: BorderRadius.circular(26),
                        ),
                        child: const Icon(Icons.add, size: 54, color: Couleurs.texteDoux),
                      ),
                      onTap: () async {
                        if (await _creer()) recharger();
                      },
                    ),
                ]),
                if (profils.isNotEmpty && !Api.i.surInternet) ...[
                  const SizedBox(height: 44),
                  _modifier
                      ? FilledButton.icon(
                          onPressed: () => setState(() => _modifier = false),
                          icon: const Icon(Icons.check_rounded),
                          label: const Text('Terminé'),
                        )
                      : OutlinedButton.icon(
                          onPressed: () => setState(() => _modifier = true),
                          icon: const Icon(Icons.edit_rounded),
                          label: const Text('Modifier les profils'),
                        ),
                ],
              ]),
            ),
          ),
        ),
        Positioned(
          right: 20,
          top: 20,
          child: Row(children: [
            IconButton(
              tooltip: Api.i.surInternet ? 'Hors de la maison (connecté : ${Api.i.compte})' : 'Hors de la maison (4G, 5G)',
              icon: Icon(Icons.public_rounded, color: Api.i.jeton.isNotEmpty ? Couleurs.ambre : Couleurs.texteDoux),
              onPressed: () async {
                if (await ouvrirHorsMaison(context)) {
                  if (!mounted) return;
                  if (Api.i.base.isEmpty) {
                    Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranConnexion()));
                  } else {
                    setState(() {}); // recharge la liste (le compte peut être limité à certains profils)
                  }
                }
              },
            ),
            if (!Api.i.surInternet)
              IconButton(
                tooltip: 'Paramètres',
                icon: const Icon(Icons.settings_outlined, color: Couleurs.texteDoux),
                onPressed: () async {
                  await ouvrirParametres(context);
                  if (mounted) setState(() {}); // âges, photos ou profils ont pu changer
                },
              ),
            IconButton(
              tooltip: 'Changer de serveur',
              icon: const Icon(Icons.dns_outlined, color: Couleurs.texteDoux),
              onPressed: () => Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranConnexion())),
            ),
          ]),
        ),
        if (Api.i.surInternet)
          const Positioned(
            left: 24,
            top: 26,
            child: Text('🌍 Hors de la maison', style: TextStyle(color: Couleurs.texteDoux, fontSize: 15)),
          ),
      ]),
    );
  }
}

class _CarteProfil extends StatelessWidget {
  final String nom;
  final Widget visuel;
  final bool cadenas;
  final bool crayon;
  final bool autofocus;
  final VoidCallback onTap;
  const _CarteProfil({required this.nom, required this.visuel, required this.onTap, this.cadenas = false, this.crayon = false, this.autofocus = false});

  @override
  Widget build(BuildContext context) => SizedBox(
        width: 140,
        child: Column(children: [
          Carte(
            rayon: 26,
            autofocus: autofocus,
            onTap: onTap,
            child: Stack(alignment: Alignment.center, children: [
              visuel,
              if (crayon)
                Container(
                  width: 120,
                  height: 120,
                  decoration: BoxDecoration(color: Colors.black.withValues(alpha: 0.5), borderRadius: BorderRadius.circular(26)),
                  child: const Icon(Icons.edit_rounded, size: 44, color: Colors.white),
                ),
            ]),
          ),
          const SizedBox(height: 12),
          Row(mainAxisAlignment: MainAxisAlignment.center, children: [
            Flexible(child: Text(nom, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 17, color: Couleurs.texteDoux))),
            if (cadenas) const Padding(padding: EdgeInsets.only(left: 6), child: Icon(Icons.lock, size: 15, color: Couleurs.texteFaible)),
          ]),
        ]),
      );
}

/// Saisie du code PIN d'un profil : renvoie le code s'il est bon (null si annulé).
/// Le code est essayé tout seul dès 4 chiffres (puis à chaque chiffre de plus, pour les codes plus longs).
class DialoguePin extends StatefulWidget {
  final Profil profil;
  const DialoguePin({super.key, required this.profil});
  @override
  State<DialoguePin> createState() => _DialoguePinState();
}

class _DialoguePinState extends State<DialoguePin> {
  final _code = TextEditingController();
  String? _erreur;
  bool _attente = false;

  /// [discret] : essai automatique pendant la saisie (pas de message tant que le code peut être plus long).
  Future<void> _valider({bool discret = false}) async {
    final code = _code.text;
    if (code.isEmpty) return;
    setState(() {
      _attente = true;
      if (!discret) _erreur = null;
    });
    try {
      await Api.i.post('/api/profils/${widget.profil.id}/verifier', {'pin': code});
      if (mounted) Navigator.of(context).pop(code);
    } catch (e) {
      if (!mounted) return;
      final faux = e is ErreurApi && e.code == 403;
      // Pendant la saisie, un code faux de moins de 8 chiffres peut être le début d'un code plus long.
      if (discret && faux && code.length < 8) return;
      setState(() {
        _erreur = faux ? 'Code incorrect' : '$e';
        _code.clear();
      });
    } finally {
      if (mounted) setState(() => _attente = false);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text('Code de ${widget.profil.nom}'),
        content: SizedBox(
          width: 280,
          child: TextField(
            controller: _code,
            autofocus: true,
            obscureText: true,
            keyboardType: TextInputType.number,
            inputFormatters: [FilteringTextInputFormatter.digitsOnly, LengthLimitingTextInputFormatter(8)],
            textAlign: TextAlign.center,
            style: const TextStyle(fontSize: 28, letterSpacing: 12),
            decoration: InputDecoration(errorText: _erreur),
            onChanged: (v) {
              if (v.length >= 4) _valider(discret: true);
            },
            onSubmitted: (_) => _valider(),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Annuler')),
          FilledButton(onPressed: _attente ? null : _valider, child: const Text('Valider')),
        ],
      );
}

/// Création (profil == null) ou modification d'un profil : prénom, image (initiale, émoji, photo, affiche), code PIN, âge.
class DialogueProfil extends StatefulWidget {
  final Profil? profil;
  final String codeActuel; // code du profil, déjà vérifié (modification d'un profil protégé)
  const DialogueProfil({super.key, this.profil, this.codeActuel = ''});
  @override
  State<DialogueProfil> createState() => _DialogueProfilState();
}

class _DialogueProfilState extends State<DialogueProfil> {
  late final _nom = TextEditingController(text: widget.profil?.nom ?? '');
  final _pin = TextEditingController();
  late String _avatar = widget.profil?.avatar ?? '';
  Uint8List? _photo; // photo choisie, envoyée à l'enregistrement
  bool _retirerPin = false;
  int _age = 0; // création seulement (ensuite : page des réglages du serveur)
  String? _erreur;
  bool _attente = false;

  bool get _creation => widget.profil == null;

  static const emojis = ['', '🦊', '🐻', '🐼', '🦁', '🐸', '🦄', '🐙', '🚀', '⚽', '🎮', '🌟', '🍿'];

  /// Une photo du PC ou du téléphone, réduite à 512 px (plus léger à envoyer et à afficher).
  Future<void> _choisirPhoto() async {
    try {
      final r = await FilePicker.pickFiles(dialogTitle: 'Choisis une photo', type: FileType.image);
      if (r.isEmpty) return;
      final octets = await r.first.readAsBytes();
      final codec = await ui.instantiateImageCodec(octets, targetWidth: 512);
      final image = (await codec.getNextFrame()).image;
      final png = await image.toByteData(format: ui.ImageByteFormat.png);
      setState(() {
        _photo = png!.buffer.asUint8List();
        _erreur = null;
      });
    } catch (e) {
      setState(() => _erreur = 'Image illisible ou pas de sélecteur de fichiers sur cet appareil ($e)');
    }
  }

  Future<void> _choisirAffiche() async {
    final a = await showDialog<String>(context: context, builder: (_) => const _ChoixAffiche());
    if (a == null) return;
    setState(() {
      _avatar = a;
      _photo = null;
    });
  }

  Future<void> _enregistrer() async {
    final nom = _nom.text.trim();
    if (nom.isEmpty) return setState(() => _erreur = 'Il faut un prénom.');
    if (_pin.text.isNotEmpty && _pin.text.length < 4) return setState(() => _erreur = 'Le code doit faire 4 à 8 chiffres.');
    setState(() {
      _attente = true;
      _erreur = null;
    });
    try {
      var id = widget.profil?.id;
      final garderPhoto = _avatar.startsWith('/api/photos/'); // la photo déjà en place reste
      if (_creation) {
        final p = await Api.i.post('/api/profils', {'nom': nom, 'avatar': garderPhoto ? '' : _avatar, 'pin': _pin.text, 'age_max': _age});
        id = (p as Map)['id'] as int;
      } else {
        await Api.i.envoyer('PUT', '/api/profils/$id', {
          'nom': nom,
          if (!garderPhoto && _photo == null) 'avatar': _avatar,
          if (_retirerPin) 'pin': '' else if (_pin.text.isNotEmpty) 'pin': _pin.text,
          'pin_actuel': widget.codeActuel,
        });
      }
      if (_photo != null) {
        final code = _creation || _retirerPin || _pin.text.isNotEmpty ? _pin.text : widget.codeActuel;
        await Api.i.envoyerImage('/api/profils/$id/photo', _photo!, {'pin': code});
      }
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      setState(() {
        _erreur = '$e';
        _attente = false;
      });
    }
  }

  Future<void> _supprimer() async {
    final p = widget.profil!;
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Supprimer ${p.nom} ?'),
        content: const Text('Les films en cours et ce que ce profil a déjà vu seront oubliés. Les films eux-mêmes restent.'),
        actions: [
          TextButton(autofocus: true, onPressed: () => Navigator.of(c).pop(false), child: const Text('Annuler')),
          FilledButton(style: FilledButton.styleFrom(backgroundColor: Couleurs.rouge), onPressed: () => Navigator.of(c).pop(true), child: const Text('Supprimer')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await Api.i.envoyer('DELETE', '/api/profils/${p.id}', {'pin_actuel': widget.codeActuel});
      if (Api.i.profil?.id == p.id) await Api.i.choisirProfil(null);
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final apercu = ValueListenableBuilder(
      valueListenable: _nom,
      builder: (_, v, __) => _photo != null
          ? ClipRRect(borderRadius: BorderRadius.circular(20), child: Image.memory(_photo!, width: 88, height: 88, fit: BoxFit.cover))
          : AvatarProfil(nom: v.text, avatar: _avatar, taille: 88),
    );
    final age = widget.profil?.ageMax ?? 0;
    final nomAge = agesProfil.where((x) => x.$1 == age).map((x) => x.$2.toLowerCase()).firstOrNull ?? '$age ans';
    return AlertDialog(
      title: Text(_creation ? 'Nouveau profil' : 'Modifier ${widget.profil!.nom}'),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Center(child: apercu),
            const SizedBox(height: 16),
            TextField(controller: _nom, autofocus: _creation, maxLength: 40, decoration: const InputDecoration(labelText: 'Prénom')),
            const SizedBox(height: 4),
            const Text('Image', style: TextStyle(color: Couleurs.texteDoux)),
            const SizedBox(height: 6),
            Wrap(spacing: 6, runSpacing: 6, children: [
              for (final e in emojis)
                ChoiceChip(
                  label: Text(e.isEmpty ? 'Initiale' : e, style: const TextStyle(fontSize: 18)),
                  selected: _photo == null && _avatar == e,
                  onSelected: (_) => setState(() {
                    _avatar = e;
                    _photo = null;
                  }),
                ),
            ]),
            const SizedBox(height: 8),
            Wrap(spacing: 8, runSpacing: 8, children: [
              OutlinedButton.icon(onPressed: _choisirPhoto, icon: const Icon(Icons.photo_rounded), label: const Text('Une photo…')),
              OutlinedButton.icon(onPressed: _choisirAffiche, icon: const Icon(Icons.movie_rounded), label: const Text('Une affiche de film…')),
            ]),
            const SizedBox(height: 16),
            TextField(
              controller: _pin,
              obscureText: true,
              enabled: !_retirerPin,
              keyboardType: TextInputType.number,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly, LengthLimitingTextInputFormatter(8)],
              decoration: InputDecoration(
                labelText: _creation || !widget.profil!.avecPin ? 'Code PIN (facultatif, 4 à 8 chiffres)' : 'Nouveau code PIN (vide = garder l’actuel)',
              ),
            ),
            if (!_creation && widget.profil!.avecPin)
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                title: const Text('Retirer le code'),
                value: _retirerPin,
                onChanged: (v) => setState(() => _retirerPin = v ?? false),
              ),
            const SizedBox(height: 12),
            if (_creation) ...[
              const Text('Ce profil voit', style: TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 6),
              Wrap(spacing: 6, runSpacing: 6, children: [
                for (final (a, nom) in agesProfil)
                  ChoiceChip(label: Text(a == 0 ? 'Tout (adulte)' : nom), selected: _age == a, onSelected: (_) => setState(() => _age = a)),
              ]),
              if (_age > 0)
                const Padding(
                  padding: EdgeInsets.only(top: 6),
                  child: Text('Films et séries de son âge seulement. L’âge se change ensuite dans les réglages du serveur.',
                      style: TextStyle(fontSize: 13, color: Couleurs.texteFaible)),
                ),
            ] else
              Text(
                age > 0 ? '🧒 Profil enfant ($nomAge). L’âge se change dans les réglages du serveur.' : 'Profil adulte : voit tout.',
                style: const TextStyle(fontSize: 13, color: Couleurs.texteFaible),
              ),
            if (_erreur != null) Padding(padding: const EdgeInsets.only(top: 10), child: Text(_erreur!, style: const TextStyle(color: Couleurs.rouge))),
          ]),
        ),
      ),
      actions: [
        if (!_creation) TextButton(onPressed: _attente ? null : _supprimer, child: const Text('Supprimer', style: TextStyle(color: Couleurs.rouge))),
        TextButton(onPressed: () => Navigator.of(context).pop(false), child: const Text('Annuler')),
        FilledButton(onPressed: _attente ? null : _enregistrer, child: Text(_creation ? 'Créer' : 'Enregistrer')),
      ],
    );
  }
}

/// Choisir une affiche de la bibliothèque comme image de profil (pratique à la télécommande).
class _ChoixAffiche extends StatelessWidget {
  const _ChoixAffiche();

  Future<List<String>> _charger() async {
    final films = await Api.i.get('/api/films', {'tri': 'titre'}) as List;
    final series = await Api.i.get('/api/series', {'tri': 'titre'}) as List;
    return [
      for (final m in [...films, ...series])
        if ((m as Map)['affiche'] is String && (m['affiche'] as String).startsWith('/api/image/')) m['affiche'] as String,
    ];
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: const Text('Choisis une affiche'),
        content: SizedBox(
          width: 640,
          height: 480,
          child: Chargeur<List<String>>(
            charger: _charger,
            construire: (context, affiches, _) => GridView.builder(
              gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(maxCrossAxisExtent: 110, childAspectRatio: 2 / 3, mainAxisSpacing: 10, crossAxisSpacing: 10),
              itemCount: affiches.length,
              itemBuilder: (_, i) => Carte(
                autofocus: i == 0,
                onTap: () => Navigator.of(context).pop(affiches[i]),
                child: Image.network(Api.i.image(affiches[i]), fit: BoxFit.cover, cacheWidth: 220),
              ),
            ),
          ),
        ),
        actions: [TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Annuler'))],
      );
}
