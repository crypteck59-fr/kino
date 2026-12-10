// « Qui regarde ? » : choix du profil, code PIN, création.

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'connexion.dart';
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

  Future<List<Profil>> _charger() async {
    final l = await Api.i.get('/api/profils') as List;
    final profils = l.map((m) => Profil.depuis(m as Map<String, dynamic>)).toList();
    final auto = profils.where((p) => p.id == essaiNombre('profil') && !p.avecPin).firstOrNull;
    if (auto != null && !_essaiFait) {
      _essaiFait = true;
      WidgetsBinding.instance.addPostFrameCallback((_) => _ouvrir(auto));
    }
    return profils;
  }

  Future<void> _ouvrir(Profil p) async {
    if (p.avecPin) {
      final ok = await showDialog<bool>(context: context, builder: (_) => DialoguePin(profil: p));
      if (ok != true) return;
    }
    await Api.i.choisirProfil(p);
    if (!mounted) return;
    Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const Coquille()));
  }

  Future<void> _creer() async {
    final cree = await showDialog<bool>(context: context, builder: (_) => const DialogueNouveauProfil());
    if (cree == true) setState(() {});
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
                const Text('Qui regarde ?', style: TextStyle(fontSize: 38, fontWeight: FontWeight.w800)),
                const SizedBox(height: 40),
                Wrap(spacing: 28, runSpacing: 28, alignment: WrapAlignment.center, children: [
                  for (final (i, p) in profils.indexed)
                    _CarteProfil(
                      nom: p.nom,
                      autofocus: i == 0,
                      visuel: AvatarProfil(nom: p.nom, avatar: p.avatar),
                      cadenas: p.avecPin,
                      onTap: () => _ouvrir(p),
                    ),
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
                      await _creer();
                      recharger();
                    },
                  ),
                ]),
              ]),
            ),
          ),
        ),
        Positioned(
          right: 20,
          top: 20,
          child: IconButton(
            tooltip: 'Changer de serveur',
            icon: const Icon(Icons.dns_outlined, color: Couleurs.texteDoux),
            onPressed: () => Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranConnexion())),
          ),
        ),
      ]),
    );
  }
}

class _CarteProfil extends StatelessWidget {
  final String nom;
  final Widget visuel;
  final bool cadenas;
  final bool autofocus;
  final VoidCallback onTap;
  const _CarteProfil({required this.nom, required this.visuel, required this.onTap, this.cadenas = false, this.autofocus = false});

  @override
  Widget build(BuildContext context) => SizedBox(
        width: 140,
        child: Column(children: [
          Carte(rayon: 26, autofocus: autofocus, onTap: onTap, child: visuel),
          const SizedBox(height: 12),
          Row(mainAxisAlignment: MainAxisAlignment.center, children: [
            Flexible(child: Text(nom, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 17, color: Couleurs.texteDoux))),
            if (cadenas) const Padding(padding: EdgeInsets.only(left: 6), child: Icon(Icons.lock, size: 15, color: Couleurs.texteFaible)),
          ]),
        ]),
      );
}

/// Saisie du code PIN d'un profil.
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

  Future<void> _valider() async {
    setState(() {
      _attente = true;
      _erreur = null;
    });
    try {
      await Api.i.post('/api/profils/${widget.profil.id}/verifier', {'pin': _code.text});
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      setState(() {
        _erreur = e is ErreurApi && e.code == 403 ? 'Code incorrect' : '$e';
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
            onSubmitted: (_) => _valider(),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.of(context).pop(false), child: const Text('Annuler')),
          FilledButton(onPressed: _attente ? null : _valider, child: const Text('Valider')),
        ],
      );
}

/// Création d'un profil : nom, émoji (facultatif), code (facultatif), profil enfant.
class DialogueNouveauProfil extends StatefulWidget {
  const DialogueNouveauProfil({super.key});
  @override
  State<DialogueNouveauProfil> createState() => _DialogueNouveauProfilState();
}

class _DialogueNouveauProfilState extends State<DialogueNouveauProfil> {
  final _nom = TextEditingController();
  final _pin = TextEditingController();
  String _avatar = '';
  bool _enfant = false;
  String? _erreur;

  static const emojis = ['', '🦊', '🐻', '🐼', '🦁', '🐸', '🦄', '🐙', '🚀', '⚽', '🎮', '🌟', '🍿'];

  Future<void> _creer() async {
    try {
      await Api.i.post('/api/profils', {'nom': _nom.text.trim(), 'avatar': _avatar, 'pin': _pin.text, 'enfant': _enfant});
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: const Text('Nouveau profil'),
        content: SizedBox(
          width: 420,
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Center(
              child: ValueListenableBuilder(
                valueListenable: _nom,
                builder: (_, v, __) => AvatarProfil(nom: v.text, avatar: _avatar, taille: 88),
              ),
            ),
            const SizedBox(height: 16),
            TextField(controller: _nom, autofocus: true, maxLength: 40, decoration: const InputDecoration(labelText: 'Prénom')),
            const SizedBox(height: 4),
            Wrap(spacing: 6, runSpacing: 6, children: [
              for (final e in emojis)
                ChoiceChip(
                  label: Text(e.isEmpty ? 'Initiale' : e, style: const TextStyle(fontSize: 18)),
                  selected: _avatar == e,
                  onSelected: (_) => setState(() => _avatar = e),
                ),
            ]),
            const SizedBox(height: 16),
            TextField(
              controller: _pin,
              obscureText: true,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly, LengthLimitingTextInputFormatter(8)],
              decoration: const InputDecoration(labelText: 'Code PIN (facultatif, 4 à 8 chiffres)'),
            ),
            const SizedBox(height: 8),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('Profil enfant'),
              subtitle: const Text('Grosses affiches et contenus choisis (bientôt)'),
              value: _enfant,
              onChanged: (v) => setState(() => _enfant = v),
            ),
            if (_erreur != null) Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.of(context).pop(false), child: const Text('Annuler')),
          FilledButton(onPressed: _creer, child: const Text('Créer')),
        ],
      );
}
