// « Lancer sur la télé » : depuis Kino sur l'ordinateur, on choisit un film et Kino Player le lit sur la télé.
//  - La télé (EcouteTele) se signale au serveur tant que Kino est ouvert dessus (ou qu'un film y passe), et attend les ordres.
//  - L'ordinateur (lancerSurTele) montre les télés présentes ; un clic, la télé lance le film avec le profil de celui qui l'envoie.
// Seulement à la maison : le serveur ferme ces routes à la porte internet.

import 'dart:async';
import 'dart:io';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'ecrans/lecteur.dart';
import 'theme.dart';

final cleNavigation = GlobalKey<NavigatorState>();

/// Le bouton 📺 : seulement sur l'ordinateur, et à la maison.
bool get peutLancerSurTele => !Platform.isAndroid && !Api.i.surInternet;

// ---------------------------------------------------------------- côté télé

/// Vrai sur une télé Android (Freebox, Android TV…) : rempli au démarrage (main.dart).
bool surTele = false;

/// Le bouton 🔍 en haut à droite de l'écran principal : la flèche du haut y mène depuis le haut d'une page (main.dart).
final focusRecherche = FocusNode(debugLabel: 'recherche');

class EcouteTele with WidgetsBindingObserver {
  EcouteTele._();
  static final EcouteTele i = EcouteTele._();
  static const _canal = MethodChannel('kino/lecteur');

  String _id = '';
  String _nom = 'Télé';
  bool _devant = true; // Kino est à l'écran
  String? _lit; // titre du film en cours sur la télé (le lecteur natif est alors devant)
  bool _demarree = false;

  /// À appeler une fois, au démarrage de l'appli (sur Android seulement).
  Future<void> demarrer() async {
    if (_demarree || !Platform.isAndroid) return;
    _demarree = true;
    // seulement sur une vraie télé : une tablette ou un téléphone ne se signale pas (le wifi resterait réveillé pour rien)
    try {
      if (await _canal.invokeMethod<bool>('estTele') != true) return;
    } catch (_) {
      return;
    }
    final p = await SharedPreferences.getInstance();
    _id = p.getString('ecran_id') ?? '';
    if (_id.isEmpty) {
      final r = Random.secure();
      _id = 'tele-${List.generate(12, (_) => r.nextInt(36).toRadixString(36)).join()}';
      await p.setString('ecran_id', _id);
    }
    try {
      _nom = await _canal.invokeMethod<String>('nomAppareil') ?? 'Télé';
    } catch (_) {}
    WidgetsBinding.instance.addObserver(this);
    _boucle();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState etat) => _devant = etat == AppLifecycleState.resumed;

  /// Le lecteur de la télé le dit quand un film commence et s'arrête.
  void lecture(String? titre) {
    _lit = titre;
    if (_id.isEmpty || Api.i.surInternet) return;
    Api.i.get('/api/ecrans/attendre', {'id': _id, 'nom': _nom, if (titre != null) 'lit': titre, 'etat': '1'}).ignore();
  }

  Future<void> _boucle() async {
    var vite = true;
    while (true) {
      final present = (_devant || _lit != null) && Api.i.base.isNotEmpty && !Api.i.surInternet;
      if (!present) {
        await Future.delayed(const Duration(seconds: 5));
        vite = true;
        continue;
      }
      try {
        final v = await Api.i.attendre('/api/ecrans/attendre', {'id': _id, 'nom': _nom, if (_lit != null) 'lit': _lit!, if (vite) 'vite': '1'});
        vite = false;
        final o = (v as Map?)?['ordre'] as Map<String, dynamic>?;
        if (o != null && o['action'] == 'lancer') await _lancer(o);
      } catch (_) {
        await Future.delayed(const Duration(seconds: 5)); // serveur arrêté, réseau coupé…
      }
    }
  }

  Future<void> _lancer(Map<String, dynamic> o) async {
    // le profil de celui qui envoie (sa reprise de lecture, ses règles s'il est enfant)
    try {
      final l = (await Api.i.get('/api/profils') as List).cast<Map<String, dynamic>>();
      final m = l.where((p) => p['id'] == o['profil']).firstOrNull;
      if (m != null) Api.i.profil = Profil.depuis(m);
    } catch (_) {}
    // un film passe déjà : on l'arrête (sa position est gardée) avant de lancer l'autre
    if (_lit != null) {
      try {
        await _canal.invokeMethod('arreter');
      } catch (_) {}
      for (var n = 0; n < 40 && _lit != null; n++) {
        await Future.delayed(const Duration(milliseconds: 100));
      }
      await Future.delayed(const Duration(milliseconds: 800)); // le temps que l'ancien écran de lecture se ferme
    }
    cleNavigation.currentState?.push(MaterialPageRoute(
      builder: (_) => EcranLecteur(fichierId: (o['fichier'] as num).toInt(), depuisDebut: o['depuis_debut'] == true),
    ));
  }
}

// ---------------------------------------------------------------- côté ordinateur

/// La fenêtre « Sur quelle télé ? ». Renvoie true si le film est parti sur une télé.
Future<bool> lancerSurTele(BuildContext context, {required int fichierId, required String titre, bool depuisDebut = false}) async =>
    await showDialog<bool>(
      context: context,
      builder: (_) => _ChoixTele(fichierId: fichierId, titre: titre, depuisDebut: depuisDebut),
    ) ==
    true;

class _ChoixTele extends StatefulWidget {
  final int fichierId;
  final String titre;
  final bool depuisDebut;
  const _ChoixTele({required this.fichierId, required this.titre, required this.depuisDebut});
  @override
  State<_ChoixTele> createState() => _ChoixTeleState();
}

class _ChoixTeleState extends State<_ChoixTele> {
  List<Map<String, dynamic>>? _teles;
  String? _erreur;
  String? _envoi; // id de la télé en cours d'envoi
  Timer? _minuterie;

  @override
  void initState() {
    super.initState();
    _charger();
    // une télé qu'on allume apparaît toute seule
    _minuterie = Timer.periodic(const Duration(seconds: 3), (_) => _charger());
  }

  @override
  void dispose() {
    _minuterie?.cancel();
    super.dispose();
  }

  Future<void> _charger() async {
    try {
      final l = (await Api.i.get('/api/ecrans') as List).cast<Map<String, dynamic>>();
      if (mounted) setState(() {
        _teles = l;
        _erreur = null;
      });
    } catch (e) {
      if (mounted) setState(() => _erreur = '$e');
    }
  }

  Future<void> _envoyer(Map<String, dynamic> t) async {
    setState(() => _envoi = t['id'] as String);
    try {
      await Api.i.post('/api/ecrans/${t['id']}/lancer', {
        'fichier': widget.fichierId,
        'profil': Api.i.profil?.id ?? 0,
        'depuis_debut': widget.depuisDebut,
        'de': Platform.localHostname,
      });
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('« ${widget.titre} » démarre sur ${t['nom']}.')));
      Navigator.of(context).pop(true);
    } catch (e) {
      if (mounted) setState(() {
        _envoi = null;
        _erreur = '$e';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = _teles;
    return AlertDialog(
      title: const Row(children: [Icon(Icons.tv_rounded, color: Couleurs.ambre), SizedBox(width: 12), Text('Sur quelle télé ?')]),
      content: SizedBox(
        width: 460,
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text(widget.titre, style: const TextStyle(color: Couleurs.texteDoux)),
          const SizedBox(height: 14),
          if (l == null && _erreur == null) const Center(child: Padding(padding: EdgeInsets.all(16), child: CircularProgressIndicator())),
          if (l != null && l.isEmpty)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 8),
              child: Text('Aucune télé pour l’instant. Ouvre Kino Player sur la télé : elle apparaîtra ici toute seule.',
                  style: TextStyle(color: Couleurs.texteDoux, height: 1.4)),
            ),
          for (final t in l ?? const <Map<String, dynamic>>[])
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Material(
                color: Colors.white.withValues(alpha: 0.06),
                borderRadius: BorderRadius.circular(14),
                child: ListTile(
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
                  leading: const Icon(Icons.tv_rounded, size: 30),
                  title: Text('${t['nom']}', style: const TextStyle(fontWeight: FontWeight.w700)),
                  subtitle: Text((t['lit'] ?? '') != '' ? 'Regarde : ${t['lit']} (sera remplacé)' : 'Prête',
                      style: TextStyle(color: (t['lit'] ?? '') != '' ? Couleurs.ambre : Couleurs.texteDoux)),
                  trailing: _envoi == t['id']
                      ? const SizedBox(width: 22, height: 22, child: CircularProgressIndicator(strokeWidth: 2.5))
                      : const Icon(Icons.play_circle_fill_rounded, color: Couleurs.ambre, size: 30),
                  onTap: _envoi == null ? () => _envoyer(t) : null,
                ),
              ),
            ),
          if (_erreur != null) Text(_erreur!, style: const TextStyle(color: Couleurs.rouge)),
        ]),
      ),
      actions: [TextButton(onPressed: () => Navigator.of(context).pop(false), child: const Text('Fermer'))],
    );
  }
}
