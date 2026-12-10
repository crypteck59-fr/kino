// Premier lancement : où est le serveur ?

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'profils.dart';

class EcranConnexion extends StatefulWidget {
  const EcranConnexion({super.key});
  @override
  State<EcranConnexion> createState() => _EcranConnexionState();
}

class _EcranConnexionState extends State<EcranConnexion> {
  final _adresse = TextEditingController(text: Api.i.base.isEmpty ? Api.adresseParDefaut : Api.i.base);
  final _cle = TextEditingController(text: Api.i.cle);
  String? _erreur;
  bool _essai = false;

  Future<void> _tester() async {
    setState(() {
      _essai = true;
      _erreur = null;
    });
    final ancienneBase = Api.i.base, ancienneCle = Api.i.cle;
    try {
      await Api.i.enregistrer(_adresse.text, _cle.text);
      final sante = await Api.i.get('/api/sante') as Map<String, dynamic>;
      if (sante['nom'] != 'Kino') throw ErreurApi("Ce n'est pas un serveur Kino.");
      await Api.i.get('/api/profils'); // vérifie la clé
      if (!mounted) return;
      Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranProfils()));
    } catch (e) {
      if (ancienneBase.isNotEmpty) await Api.i.enregistrer(ancienneBase, ancienneCle);
      setState(() => _erreur = e is ErreurApi && e.code == 401 ? 'Clé incorrecte.' : '$e');
    } finally {
      if (mounted) setState(() => _essai = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Couleurs.fond,
      body: Stack(children: [
        const Positioned.fill(child: FondFlou(null)),
        Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 480),
          child: Verre(
            padding: const EdgeInsets.all(36),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Center(child: ClipRRect(borderRadius: BorderRadius.circular(20), child: Image.asset('assets/icone.png', width: 84, height: 84))),
              const SizedBox(height: 16),
              const Text('Kino', textAlign: TextAlign.center, style: TextStyle(fontSize: 32, fontWeight: FontWeight.w800)),
              const SizedBox(height: 8),
              const Text('Adresse du serveur sur le NAS', textAlign: TextAlign.center, style: TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 28),
              TextField(
                controller: _adresse,
                autofocus: true,
                decoration: const InputDecoration(labelText: 'Adresse', hintText: Api.adresseParDefaut),
                onSubmitted: (_) => _tester(),
              ),
              const SizedBox(height: 14),
              TextField(
                controller: _cle,
                obscureText: true,
                decoration: const InputDecoration(labelText: 'Clé (si le serveur en demande une)'),
                onSubmitted: (_) => _tester(),
              ),
              if (_erreur != null) ...[
                const SizedBox(height: 14),
                Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
              ],
              const SizedBox(height: 22),
              FilledButton(
                onPressed: _essai ? null : _tester,
                child: _essai
                    ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Text('Se connecter'),
              ),
            ]),
          ),
        ),
      ),
      ]),
    );
  }
}
