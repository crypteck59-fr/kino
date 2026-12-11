// Premier lancement : quel serveur Kino ? L'appli cherche toute seule les serveurs de la maison ;
// l'adresse ne se tape qu'en secours. Utilisable entièrement à la télécommande.

import 'package:flutter/material.dart';

import '../api.dart';
import '../decouverte.dart';
import '../theme.dart';
import '../widgets.dart';
import 'profils.dart';
import 'internet.dart';

class EcranConnexion extends StatefulWidget {
  const EcranConnexion({super.key});
  @override
  State<EcranConnexion> createState() => _EcranConnexionState();
}

class _EcranConnexionState extends State<EcranConnexion> {
  final _adresse = TextEditingController(text: Api.i.base);
  final _cle = TextEditingController(text: Api.i.cle);
  final _focusCle = FocusNode();
  String? _erreur;
  bool _essai = false;
  bool _recherche = false;
  bool _manuel = false;
  List<ServeurTrouve> _trouves = [];
  ServeurTrouve? _choisi;

  @override
  void initState() {
    super.initState();
    _chercher();
  }

  @override
  void dispose() {
    _adresse.dispose();
    _cle.dispose();
    _focusCle.dispose();
    super.dispose();
  }

  Future<void> _chercher() async {
    setState(() {
      _recherche = true;
      _erreur = null;
    });
    final l = await chercherServeurs();
    if (!mounted) return;
    setState(() {
      _trouves = l;
      _recherche = false;
      if (l.isEmpty) _manuel = true;
    });
  }

  void _choisir(ServeurTrouve s) {
    setState(() {
      _choisi = s;
      _adresse.text = s.adresse;
      _erreur = s.assistant ? 'Ce serveur n’est pas encore réglé : ouvre ${s.adresse}/reglages sur un ordinateur pour choisir les dossiers.' : null;
    });
    if (s.assistant) return;
    if (s.cle) {
      _focusCle.requestFocus();
      return;
    }
    _tester();
  }

  Future<void> _tester() async {
    if (_adresse.text.trim().isEmpty) {
      setState(() => _erreur = 'Choisis un serveur, ou tape son adresse.');
      return;
    }
    setState(() {
      _essai = true;
      _erreur = null;
    });
    final ancienneBase = Api.i.base, ancienneCle = Api.i.cle;
    try {
      var adresse = _adresse.text.trim();
      // « 192.168.1.23 » tout court : on ajoute le port habituel.
      if (!adresse.contains('://') && !RegExp(r':\d+$').hasMatch(adresse)) adresse = '$adresse:8097';
      await Api.i.enregistrer(adresse, _cle.text);
      final sante = await Api.i.get('/api/sante') as Map<String, dynamic>;
      if (sante['nom'] != 'Kino') throw ErreurApi("Ce n'est pas un serveur Kino.");
      await Api.i.get('/api/profils'); // vérifie la clé
      if (!mounted) return;
      Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranProfils()));
    } catch (e) {
      if (ancienneBase.isNotEmpty) await Api.i.enregistrer(ancienneBase, ancienneCle);
      setState(() => _erreur = e is ErreurApi && e.code == 401 ? 'Code incorrect.' : 'Pas de réponse de ce serveur. Vérifie que le PC ou le NAS est allumé.');
    } finally {
      if (mounted) setState(() => _essai = false);
    }
  }

  Widget _carteServeur(ServeurTrouve s, bool premier) {
    final choisi = _choisi == s;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Material(
        color: choisi ? Couleurs.ambre.withValues(alpha: .16) : Couleurs.surfaceHaute.withValues(alpha: .7),
        borderRadius: BorderRadius.circular(16),
        child: InkWell(
          autofocus: premier,
          borderRadius: BorderRadius.circular(16),
          focusColor: Couleurs.ambre.withValues(alpha: .22),
          onTap: _essai ? null : () => _choisir(s),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 14),
            child: Row(children: [
              Container(
                width: 44,
                height: 44,
                decoration: BoxDecoration(color: Couleurs.ambre.withValues(alpha: .18), borderRadius: BorderRadius.circular(12)),
                child: const Icon(Icons.dns_rounded, color: Couleurs.ambre),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(s.nom, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700)),
                  Text(s.assistant ? 'À régler sur un ordinateur' : s.adresse.replaceFirst('http://', ''),
                      style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13)),
                ]),
              ),
              if (s.cle) const Padding(padding: EdgeInsets.only(right: 8), child: Icon(Icons.lock_rounded, size: 18, color: Couleurs.texteDoux)),
              const Icon(Icons.chevron_right_rounded, color: Couleurs.texteDoux),
            ]),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final besoinCle = _manuel || (_choisi?.cle ?? false);
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Stack(children: [
        const Positioned.fill(child: FondFlou(null)),
        Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(20),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 500),
              child: Verre(
                padding: const EdgeInsets.all(32),
                child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                  Center(child: ClipRRect(borderRadius: BorderRadius.circular(20), child: Image.asset('assets/icone.png', width: 76, height: 76))),
                  const SizedBox(height: 14),
                  const Text('Kino', textAlign: TextAlign.center, style: TextStyle(fontSize: 30, fontWeight: FontWeight.w800)),
                  const SizedBox(height: 6),
                  Text(_recherche ? 'Recherche des serveurs Kino de la maison…' : _trouves.isEmpty ? 'Aucun serveur trouvé tout seul' : 'Choisis ton serveur',
                      textAlign: TextAlign.center, style: const TextStyle(color: Couleurs.texteDoux)),
                  const SizedBox(height: 22),
                  if (_recherche)
                    const Center(child: Padding(padding: EdgeInsets.all(12), child: CircularProgressIndicator()))
                  else ...[
                    for (var i = 0; i < _trouves.length; i++) _carteServeur(_trouves[i], i == 0),
                    Row(mainAxisAlignment: MainAxisAlignment.center, children: [
                      TextButton.icon(onPressed: _essai ? null : _chercher, icon: const Icon(Icons.refresh_rounded), label: const Text('Chercher à nouveau')),
                      if (!_manuel)
                        TextButton.icon(onPressed: () => setState(() => _manuel = true), icon: const Icon(Icons.keyboard_rounded), label: const Text('Taper l’adresse')),
                    ]),
                    Center(
                      child: TextButton.icon(
                        onPressed: _essai
                            ? null
                            : () async {
                                if (await ouvrirHorsMaison(context) && Api.i.base.isNotEmpty && context.mounted) {
                                  Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranProfils()));
                                }
                              },
                        icon: const Icon(Icons.public_rounded),
                        label: const Text('Je ne suis pas à la maison'),
                      ),
                    ),
                  ],
                  if (_manuel) ...[
                    const SizedBox(height: 10),
                    if (_trouves.isEmpty && !_recherche)
                      const Text(
                          'Vérifie que Kino Serveur est allumé (sur le PC ou le NAS) et que cet appareil est sur le même réseau. Tu peux aussi taper l’adresse affichée dans les réglages du serveur.',
                          style: TextStyle(color: Couleurs.texteFaible, fontSize: 13)),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _adresse,
                      autofocus: _trouves.isEmpty,
                      decoration: const InputDecoration(labelText: 'Adresse du serveur', hintText: '192.168.1.10:8097'),
                      onSubmitted: (_) => _tester(),
                    ),
                  ],
                  if (besoinCle) ...[
                    const SizedBox(height: 12),
                    TextField(
                      controller: _cle,
                      focusNode: _focusCle,
                      obscureText: true,
                      decoration: const InputDecoration(labelText: 'Code (si le serveur en demande un)'),
                      onSubmitted: (_) => _tester(),
                    ),
                  ],
                  if (_erreur != null) ...[
                    const SizedBox(height: 14),
                    Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
                  ],
                  if (_manuel || besoinCle) ...[
                    const SizedBox(height: 20),
                    FilledButton(
                      onPressed: _essai ? null : _tester,
                      child: _essai
                          ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                          : const Text('Se connecter'),
                    ),
                  ] else if (_essai) ...[
                    const SizedBox(height: 14),
                    const Center(child: SizedBox(width: 22, height: 22, child: CircularProgressIndicator(strokeWidth: 2))),
                  ],
                ]),
              ),
            ),
          ),
        ),
      ]),
    );
  }
}
