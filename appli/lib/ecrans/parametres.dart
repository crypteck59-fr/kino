// ⚙️ Paramètres : tout ce que la page /reglages du serveur sait faire, depuis l'appli (ordinateur, téléphone, télé).
// - Protégés par le mot de passe des réglages du serveur (le même que la page web) ; la session reste en mémoire
//   seulement et s'oublie en quittant les Paramètres (un enfant qui reprend la télécommande ne tombe pas dessus).
// - À la maison seulement : par internet, le serveur ferme les réglages (porte internet).
// - La page web reste en secours (première installation, identifiant d'un partage réseau).

import 'dart:async';
import 'dart:ui' as ui;

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';

import '../api.dart';
import '../essai.dart';
import '../maj.dart';
import '../theme.dart';
import '../version.dart';
import '../widgets.dart';

/// rubrique : pour les essais (KINO_ESSAI=…;parametres=apropos), la rubrique à ouvrir une fois connecté.
Future<void> ouvrirParametres(BuildContext context, {String? rubrique}) =>
    Navigator.of(context).push(MaterialPageRoute(builder: (_) => EcranParametres(rubrique: rubrique)));

/// « 0.9.0 » < « 0.10.0 »
bool _plusRecente(String? a, String? b) => a != null && b != null && plusRecente(a, b);

// ---------------------------------------------------------------------------------------------------------------
// L'écran d'entrée : mot de passe, puis la liste des rubriques.

class EcranParametres extends StatefulWidget {
  final String? rubrique;
  const EcranParametres({super.key, this.rubrique});
  @override
  State<EcranParametres> createState() => _EcranParametresState();
}

class _EcranParametresState extends State<EcranParametres> {
  Map<String, dynamic>? _etat;
  String? _erreur;
  bool _attente = false;
  final _mdp = TextEditingController();
  final _mdp2 = TextEditingController();

  @override
  void initState() {
    super.initState();
    _charger();
  }

  @override
  void dispose() {
    // On oublie la session : il faudra redonner le mot de passe la prochaine fois.
    Api.i.sessionReglages = '';
    _mdp.dispose();
    _mdp2.dispose();
    super.dispose();
  }

  Future<void> _charger() async {
    if (Api.i.surInternet) return setState(() => _erreur = 'internet');
    try {
      var e = await Api.i.get('/api/reglages/etat') as Map<String, dynamic>;
      // essais : le mot de passe donné dans KINO_ESSAI (mdpreglages=…)
      if (e['connecte'] != true && e['mdp_defini'] == true && essai['mdpreglages'] != null) {
        await Api.i.post('/api/reglages/connexion', {'mdp': essai['mdpreglages']});
        e = await Api.i.get('/api/reglages/etat') as Map<String, dynamic>;
      }
      setState(() {
        _etat = e;
        _erreur = null;
      });
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  Future<void> _entrer() async {
    final creation = _etat?['mdp_defini'] != true;
    if (creation && _mdp.text != _mdp2.text) return setState(() => _erreur = 'Les deux mots de passe ne sont pas pareils.');
    setState(() {
      _attente = true;
      _erreur = null;
    });
    try {
      if (creation) {
        await Api.i.post('/api/reglages/mdp', {'mdp': _mdp.text, 'cle': Api.i.cle});
      } else {
        await Api.i.post('/api/reglages/connexion', {'mdp': _mdp.text});
      }
      _mdp.clear();
      _mdp2.clear();
      await _charger();
    } catch (e) {
      setState(() => _erreur = '$e');
    } finally {
      if (mounted) setState(() => _attente = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final e = _etat;
    Widget corps;
    if (_erreur == 'internet') {
      corps = const _Message(
          icone: Icons.public_off_rounded,
          texte: 'Les paramètres s’ouvrent seulement à la maison (sur le Wi-Fi du serveur).\nHors de la maison, ils restent fermés : personne ne peut les changer par internet.');
    } else if (e == null) {
      corps = _erreur != null ? _Message(icone: Icons.cloud_off_rounded, texte: _erreur!) : const Center(child: CircularProgressIndicator());
    } else if (e['connecte'] != true) {
      corps = _Entree(
        creation: e['mdp_defini'] != true,
        mdp: _mdp,
        mdp2: _mdp2,
        erreur: _erreur,
        attente: _attente,
        valider: _entrer,
      );
    } else {
      corps = _Menu(etat: e, recharger: _charger, rubrique: widget.rubrique);
    }
    return _Page(titre: 'Paramètres', enfant: corps);
  }
}

class _Entree extends StatelessWidget {
  final bool creation, attente;
  final TextEditingController mdp, mdp2;
  final String? erreur;
  final VoidCallback valider;
  const _Entree({required this.creation, required this.mdp, required this.mdp2, required this.erreur, required this.attente, required this.valider});

  @override
  Widget build(BuildContext context) {
    return _Bloc(enfants: [
      Icon(creation ? Icons.lock_open_rounded : Icons.lock_rounded, size: 44, color: Couleurs.ambre),
      const SizedBox(height: 12),
      Text(creation ? 'Choisis le mot de passe des paramètres' : 'Mot de passe des paramètres',
          style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w700)),
      const SizedBox(height: 8),
      Text(
          creation
              ? 'Il protège les réglages du serveur (dossiers, âges des enfants, comptes pour l’extérieur). C’est le même que celui de la page web des réglages. 6 caractères au moins.'
              : 'Le même que celui de la page web des réglages du serveur.',
          style: const TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 18),
      TextField(
          controller: mdp,
          autofocus: true,
          obscureText: true,
          decoration: const InputDecoration(labelText: 'Mot de passe'),
          onSubmitted: (_) => creation ? null : valider()),
      if (creation) ...[
        const SizedBox(height: 10),
        TextField(controller: mdp2, obscureText: true, decoration: const InputDecoration(labelText: 'Encore une fois'), onSubmitted: (_) => valider()),
      ],
      if (erreur != null) Padding(padding: const EdgeInsets.only(top: 12), child: Text(erreur!, style: const TextStyle(color: Couleurs.rouge))),
      const SizedBox(height: 18),
      Align(
        alignment: Alignment.centerLeft,
        child: FilledButton(onPressed: attente ? null : valider, child: Text(creation ? 'Créer le mot de passe' : 'Ouvrir les paramètres')),
      ),
    ]);
  }
}

class _Menu extends StatefulWidget {
  final Map<String, dynamic> etat;
  final Future<void> Function() recharger;
  final String? rubrique;
  const _Menu({required this.etat, required this.recharger, this.rubrique});
  @override
  State<_Menu> createState() => _MenuState();
}

class _MenuState extends State<_Menu> {
  Map<String, dynamic> get etat => widget.etat;

  @override
  void initState() {
    super.initState();
    // essais : ouvrir tout de suite une rubrique
    final p = switch (widget.rubrique) {
      'apropos' => PageAPropos(etat: etat),
      'serveur' => const PageServeur(),
      'dossiers' => const PageDossiers(),
      'livres' => const PageLivres(),
      'affiches' => const PageAffiches(),
      'enfants' => const PageEnfants(),
      'internet' => const PageInternet(),
      'mdp' => const PageMdp(),
      _ => null,
    };
    if (p != null) WidgetsBinding.instance.addPostFrameCallback((_) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => p)));
  }

  @override
  Widget build(BuildContext context) {
    void ouvrir(Widget page) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => page));
    return _Bloc(enfants: [
      Text('${etat['nom']} · Kino Serveur ${etat['version']}', style: const TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 12),
      _Rubrique(
          icone: Icons.info_outline_rounded,
          titre: 'À propos et mises à jour',
          detail: 'Versions de l’appli, du serveur et du site',
          autofocus: true,
          onTap: () => ouvrir(PageAPropos(etat: etat))),
      _Rubrique(icone: Icons.dns_outlined, titre: 'Ce serveur', detail: 'Nom, tri automatique, port', onTap: () => ouvrir(const PageServeur())),
      _Rubrique(icone: Icons.folder_outlined, titre: 'Films et séries', detail: 'Les dossiers à trier, refaire le tri', onTap: () => ouvrir(const PageDossiers())),
      _Rubrique(icone: Icons.menu_book_rounded, titre: 'BD, comics et mangas', detail: 'Le dossier des livres à lire', onTap: () => ouvrir(const PageLivres())),
      _Rubrique(icone: Icons.image_outlined, titre: 'Affiches et résumés', detail: 'Clé TMDB, Jellyseerr', onTap: () => ouvrir(const PageAffiches())),
      _Rubrique(icone: Icons.child_care_rounded, titre: 'Profils et enfants', detail: 'Âges, photos, titres cachés ou montrés', onTap: () => ouvrir(const PageEnfants())),
      _Rubrique(icone: Icons.public_rounded, titre: 'Hors de la maison (4G, 5G)', detail: 'Adresse internet, comptes, appareils', onTap: () => ouvrir(const PageInternet())),
      _Rubrique(icone: Icons.lock_outline_rounded, titre: 'Mot de passe des paramètres', detail: 'Le changer', onTap: () => ouvrir(const PageMdp())),
    ]);
  }
}

// ---------------------------------------------------------------------------------------------------------------
// À propos et mises à jour

class PageAPropos extends StatefulWidget {
  final Map<String, dynamic> etat;
  const PageAPropos({super.key, required this.etat});
  @override
  State<PageAPropos> createState() => _PageAProposState();
}

class _PageAProposState extends State<PageAPropos> {
  Map<String, String>? _site;
  Map<String, dynamic>? _maj;
  bool _charge = false;

  @override
  void initState() {
    super.initState();
    () async {
      final site = versionDuSite(), maj = majDuServeur(); // les deux en même temps
      final v = await site, m = await maj;
      if (!mounted) return;
      setState(() {
        _site = v;
        _maj = m;
        _charge = true;
      });
    }();
  }

  @override
  Widget build(BuildContext context) {
    final e = widget.etat, serveur = '${e['version']}', site = _site?['version'];
    final majAppli = _maj != null && _plusRecente('${_maj!['version']}', versionAppli);
    final systeme = e['docker'] == true ? 'NAS (Docker)' : e['systeme'] == 'windows' ? 'Windows' : '${e['systeme']}';
    final adresses = (e['adresses'] as List? ?? []).cast<String>();
    return _Page(
      titre: 'À propos et mises à jour',
      enfant: _Bloc(enfants: [
        _Ligne('Kino Player (cet appareil)', versionAppli),
        _Ligne('Kino Serveur', '$serveur · $systeme'),
        _Ligne('Dernière version sur le site', !_charge ? '…' : site ?? 'site injoignable'),
        const SizedBox(height: 14),
        if (_charge) ...[
          if (majAppli) ...[
            Text('Kino ${_maj!['version']} est prêt sur ton serveur pour cet appareil.', style: const TextStyle(fontSize: 16)),
            const SizedBox(height: 10),
            Align(
                alignment: Alignment.centerLeft,
                child: FilledButton.icon(
                    autofocus: true,
                    onPressed: () => installerMaj(context, _maj!),
                    icon: const Icon(Icons.system_update_alt_rounded),
                    label: const Text('Mettre à jour maintenant'))),
          ] else if (_plusRecente(site, versionAppli) || _plusRecente(site, serveur)) ...[
            Text(
                'Kino $site est sorti. ${_plusRecente(site, serveur) ? 'Installe d’abord Kino Serveur $site, puis l’appli se mettra à jour toute seule. ' : ''}'
                'Les fichiers sont sur la page Kino de La Veillée :',
                style: const TextStyle(fontSize: 16)),
            const SizedBox(height: 6),
            SelectableText(_site!['page']!, style: const TextStyle(color: Couleurs.ambre)),
          ] else
            const Row(children: [
              Icon(Icons.check_circle_rounded, color: Couleurs.vert),
              SizedBox(width: 8),
              Expanded(child: Text('Tout est à jour.', style: TextStyle(fontSize: 16))),
            ]),
        ],
        const SizedBox(height: 22),
        const Text('Adresses du serveur à la maison', style: TextStyle(fontWeight: FontWeight.w700)),
        const SizedBox(height: 6),
        for (final a in adresses) SelectableText(a, style: const TextStyle(color: Couleurs.texteDoux)),
        if (Api.i.internet.isNotEmpty || Api.i.internetPropose.isNotEmpty) ...[
          const SizedBox(height: 10),
          const Text('Adresse hors de la maison', style: TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 6),
          SelectableText(Api.i.internet.isNotEmpty ? Api.i.internet : Api.i.internetPropose, style: const TextStyle(color: Couleurs.texteDoux)),
        ],
      ]),
    );
  }
}

// ---------------------------------------------------------------------------------------------------------------
// Les réglages généraux (GET / PUT /api/reglages) : partagés par « Ce serveur », « Films et séries », « BD » et « Affiches ».
// Enregistrer fait redémarrer le serveur : on attend qu'il revienne.

Future<Map<String, dynamic>> _lireReglages() async => Map<String, dynamic>.from(await Api.i.get('/api/reglages') as Map);

Future<bool> _enregistrerReglages(BuildContext context, Map<String, dynamic> r) async {
  final corps = {
    for (final k in ['nom', 'racines', 'livres', 'langue', 'scan_auto', 'port', 'seerr_url', 'tmdb_cle', 'seerr_cle']) if (r.containsKey(k)) k: r[k],
  };
  try {
    final rep = await Api.i.envoyer('PUT', '/api/reglages', corps) as Map<String, dynamic>;
    if (!context.mounted) return true;
    if (rep['port_change'] == true) {
      // Le serveur change de port : on garde la même machine, avec le nouveau port.
      final u = Uri.parse(Api.i.maison);
      await Api.i.enregistrer(u.replace(port: int.parse('${rep['port']}')).toString(), Api.i.cle);
    }
    if (context.mounted) await _attendreRedemarrage(context);
    return true;
  } catch (e) {
    if (context.mounted) _dire(context, '$e', erreur: true);
    return false;
  }
}

/// Le serveur redémarre après un enregistrement : petite fenêtre d'attente jusqu'à ce qu'il réponde de nouveau.
Future<void> _attendreRedemarrage(BuildContext context) async {
  var fini = false;
  showDialog(
    context: context,
    barrierDismissible: false,
    builder: (_) => const AlertDialog(
      content: Row(children: [
        SizedBox(width: 22, height: 22, child: CircularProgressIndicator(strokeWidth: 2.5)),
        SizedBox(width: 16),
        Expanded(child: Text('Enregistré. Kino Serveur redémarre…')),
      ]),
    ),
  );
  await Future.delayed(const Duration(milliseconds: 1500));
  for (var i = 0; i < 40 && !fini; i++) {
    try {
      await Api.i.get('/api/sante', null, false);
      fini = true;
    } catch (_) {
      await Future.delayed(const Duration(seconds: 1));
    }
  }
  if (context.mounted) {
    Navigator.of(context).pop();
    _dire(context, fini ? 'C’est enregistré.' : 'Le serveur met du temps à revenir : réessaie dans un instant.', erreur: !fini);
  }
}

/// Un écran qui charge les réglages généraux puis se dessine avec eux.
abstract class _PageReglages extends StatefulWidget {
  const _PageReglages({super.key});
}

abstract class _EtatReglages<T extends _PageReglages> extends State<T> {
  Map<String, dynamic>? r;
  String? erreurChargement;
  bool enregistrement = false;
  String get titre;
  List<Widget> contenu(BuildContext context);
  void apresChargement() {}

  @override
  void initState() {
    super.initState();
    recharger();
  }

  Future<void> recharger() async {
    try {
      final v = await _lireReglages();
      setState(() {
        r = v;
        erreurChargement = null;
      });
      apresChargement();
    } catch (e) {
      setState(() => erreurChargement = '$e');
    }
  }

  Future<void> enregistrer() async {
    setState(() => enregistrement = true);
    final ok = await _enregistrerReglages(context, r!);
    if (!mounted) return;
    setState(() => enregistrement = false);
    if (ok) await recharger();
  }

  Widget boutonEnregistrer({String texte = 'Enregistrer'}) => Align(
        alignment: Alignment.centerLeft,
        child: FilledButton.icon(onPressed: enregistrement ? null : enregistrer, icon: const Icon(Icons.save_rounded), label: Text(texte)),
      );

  @override
  Widget build(BuildContext context) => _Page(
        titre: titre,
        enfant: r == null
            ? (erreurChargement != null ? _Message(icone: Icons.error_outline_rounded, texte: erreurChargement!) : const Center(child: CircularProgressIndicator()))
            : _Bloc(enfants: contenu(context)),
      );
}

// ----- Ce serveur

class PageServeur extends _PageReglages {
  const PageServeur({super.key});
  @override
  State<PageServeur> createState() => _PageServeurState();
}

class _PageServeurState extends _EtatReglages<PageServeur> {
  final _nom = TextEditingController(), _port = TextEditingController();
  String? _tri;
  @override
  String get titre => 'Ce serveur';

  static const _choixTri = {0: 'Jamais (seulement « Refaire le tri »)', 15: 'Toutes les 15 minutes', 60: 'Toutes les heures', 360: 'Toutes les 6 heures', 1440: 'Une fois par jour'};

  @override
  void apresChargement() {
    _nom.text = '${r!['nom'] ?? ''}';
    _port.text = '${r!['port'] ?? '8097'}';
  }

  @override
  void dispose() {
    _nom.dispose();
    _port.dispose();
    super.dispose();
  }

  Future<void> _trier() async {
    setState(() => _tri = 'Tri en cours… (quelques secondes à quelques minutes)');
    try {
      final b = await Api.i.post('/api/scan?attendre=1', {}) as Map<String, dynamic>;
      setState(() => _tri = 'Tri fini : ${b['fichiers'] ?? '?'} fichiers, ${b['nouveaux'] ?? 0} nouveaux, ${b['retires'] ?? 0} retirés.');
    } catch (e) {
      setState(() => _tri = 'Tri impossible : $e');
    }
  }

  @override
  List<Widget> contenu(BuildContext context) {
    final scan = (r!['scan_auto'] ?? 0) as int;
    return [
      TextField(
          controller: _nom,
          autofocus: true,
          decoration: const InputDecoration(labelText: 'Nom vu par les applis', helperText: 'Vide = « Kino de <nom de l’ordinateur> »'),
          onChanged: (v) => r!['nom'] = v),
      const SizedBox(height: 16),
      const Text('Nouveau tri tout seul (les films et séries ajoutés apparaissent)', style: TextStyle(color: Couleurs.texteDoux)),
      DropdownButton<int>(
        value: scan,
        isExpanded: true,
        items: [
          for (final e in {..._choixTri, if (!_choixTri.containsKey(scan)) scan: 'Toutes les $scan minutes'}.entries)
            DropdownMenuItem(value: e.key, child: Text(e.value)),
        ],
        onChanged: (v) => setState(() => r!['scan_auto'] = v ?? 0),
      ),
      const SizedBox(height: 16),
      TextField(
          controller: _port,
          keyboardType: TextInputType.number,
          decoration: const InputDecoration(labelText: 'Port', helperText: 'À ne changer que si un autre logiciel utilise déjà 8097'),
          onChanged: (v) => r!['port'] = v.trim()),
      const SizedBox(height: 20),
      boutonEnregistrer(),
      const Divider(height: 40),
      const Text('Refaire le tri maintenant', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
      const SizedBox(height: 4),
      const Text('Kino regarde les dossiers et ajoute les nouveaux films et épisodes.', style: TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 10),
      Align(alignment: Alignment.centerLeft, child: OutlinedButton.icon(onPressed: _tri?.startsWith('Tri en cours') == true ? null : _trier, icon: const Icon(Icons.refresh_rounded), label: const Text('Refaire le tri'))),
      if (_tri != null) Padding(padding: const EdgeInsets.only(top: 10), child: Text(_tri!)),
    ];
  }
}

// ----- Films et séries

class PageDossiers extends _PageReglages {
  const PageDossiers({super.key});
  @override
  State<PageDossiers> createState() => _PageDossiersState();
}

class _PageDossiersState extends _EtatReglages<PageDossiers> {
  bool _modifie = false;
  @override
  String get titre => 'Films et séries';

  static const _genres = [
    ('films', '🎬 Films', 'films', ''),
    ('series', '📺 Séries', 'series', ''),
    ('mangas', '🎌 Animés / mangas', 'series', 'mangas'),
  ];
  static String _genreDe(Map r) => r['categorie'] == 'mangas' ? 'mangas' : (r['type'] == 'films' ? 'films' : 'series');

  List<Map<String, dynamic>> get _racines => (r!['racines'] as List).map((e) => Map<String, dynamic>.from(e as Map)).toList();
  set _racines(List<Map<String, dynamic>> l) => r!['racines'] = l;

  Future<void> _ajouter() async {
    final chemin = await choisirDossier(context, titre: 'Quel dossier ajouter ?');
    if (chemin == null || !mounted) return;
    final genre = await showDialog<String>(
      context: context,
      builder: (ctx) => SimpleDialog(title: const Text('Qu’y a-t-il dans ce dossier ?'), children: [
        for (final g in _genres) SimpleDialogOption(onPressed: () => Navigator.of(ctx).pop(g.$1), child: Padding(padding: const EdgeInsets.all(6), child: Text(g.$2, style: const TextStyle(fontSize: 17)))),
      ]),
    );
    if (genre == null) return;
    final g = _genres.firstWhere((x) => x.$1 == genre);
    final nom = chemin.split(RegExp(r'[\\/]')).where((x) => x.isNotEmpty).lastOrNull ?? 'Dossier';
    final pris = _racines.map((x) => '${x['nom']}'.toLowerCase()).toSet();
    var n = nom;
    for (var i = 2; pris.contains(n.toLowerCase()); i++) {
      n = '$nom $i';
    }
    setState(() {
      _racines = [..._racines, {'nom': n, 'type': g.$3, 'dossier': chemin, 'partage': '', if (g.$4.isNotEmpty) 'categorie': g.$4}];
      _modifie = true;
    });
  }

  @override
  List<Widget> contenu(BuildContext context) {
    final l = _racines;
    return [
      const Text('Kino trie les films et les séries de ces dossiers. Ajoute, retire ou change leur genre, puis enregistre : Kino refait le tri.',
          style: TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 14),
      for (var i = 0; i < l.length; i++)
        Card(
          color: Couleurs.surface,
          margin: const EdgeInsets.only(bottom: 10),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(child: Text('${l[i]['nom']}', style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700))),
                IconButton(
                    tooltip: 'Retirer ce dossier',
                    icon: const Icon(Icons.delete_outline_rounded),
                    onPressed: () => setState(() {
                          _racines = [...l]..removeAt(i);
                          _modifie = true;
                        })),
              ]),
              Text('${l[i]['dossier']}', style: const TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 8),
              Wrap(spacing: 8, children: [
                for (final g in _genres)
                  ChoiceChip(
                    label: Text(g.$2),
                    selected: _genreDe(l[i]) == g.$1,
                    onSelected: (_) => setState(() {
                      final x = {...l[i], 'type': g.$3};
                      if (g.$4.isEmpty) {
                        x.remove('categorie');
                      } else {
                        x['categorie'] = g.$4;
                      }
                      final n = [...l];
                      n[i] = x;
                      _racines = n;
                      _modifie = true;
                    }),
                  ),
              ]),
            ]),
          ),
        ),
      Align(alignment: Alignment.centerLeft, child: OutlinedButton.icon(autofocus: l.isEmpty, onPressed: _ajouter, icon: const Icon(Icons.add_rounded), label: const Text('Ajouter un dossier'))),
      const SizedBox(height: 18),
      if (_modifie) boutonEnregistrer(texte: 'Enregistrer et refaire le tri'),
      const SizedBox(height: 18),
      const Text('Un dossier sur un autre ordinateur qui demande un identifiant : règle-le une fois depuis la page web des réglages du serveur.',
          style: TextStyle(color: Couleurs.texteFaible, fontSize: 13)),
    ];
  }
}

// ----- BD, comics et mangas

class PageLivres extends _PageReglages {
  const PageLivres({super.key});
  @override
  State<PageLivres> createState() => _PageLivresState();
}

class _PageLivresState extends _EtatReglages<PageLivres> {
  bool _modifie = false;
  @override
  String get titre => 'BD, comics et mangas';

  @override
  List<Widget> contenu(BuildContext context) {
    final choisi = '${r!['livres'] ?? ''}', auto = '${r!['livres_auto'] ?? ''}';
    return [
      const Text('Le dossier des livres à lire (CBZ, CBR, PDF, EPUB). Sans choix, Kino prend tout seul le dossier « Livres » à côté des films s’il existe.',
          style: TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 16),
      _Ligne('Dossier', choisi.isNotEmpty ? choisi : (auto.isNotEmpty ? '$auto (trouvé tout seul)' : 'aucun')),
      const SizedBox(height: 14),
      Wrap(spacing: 10, runSpacing: 10, children: [
        OutlinedButton.icon(
          autofocus: true,
          onPressed: () async {
            final c = await choisirDossier(context, titre: 'Le dossier des livres');
            if (c != null) {
              setState(() {
                r!['livres'] = c;
                _modifie = true;
              });
            }
          },
          icon: const Icon(Icons.folder_open_rounded),
          label: const Text('Choisir…'),
        ),
        if (choisi.isNotEmpty)
          OutlinedButton(
              onPressed: () => setState(() {
                    r!['livres'] = '';
                    _modifie = true;
                  }),
              child: const Text('Revenir au choix automatique')),
      ]),
      const SizedBox(height: 18),
      if (_modifie) boutonEnregistrer(),
    ];
  }
}

// ----- Affiches et résumés

class PageAffiches extends _PageReglages {
  const PageAffiches({super.key});
  @override
  State<PageAffiches> createState() => _PageAffichesState();
}

class _PageAffichesState extends _EtatReglages<PageAffiches> {
  final _tmdb = TextEditingController(), _seerrUrl = TextEditingController(), _seerrCle = TextEditingController();
  @override
  String get titre => 'Affiches et résumés';

  @override
  void apresChargement() => _seerrUrl.text = '${r!['seerr_url'] ?? ''}';

  @override
  void dispose() {
    _tmdb.dispose();
    _seerrUrl.dispose();
    _seerrCle.dispose();
    super.dispose();
  }

  Future<void> _enregistrer({bool effacerTmdb = false, bool effacerSeerr = false}) async {
    r!.remove('tmdb_cle');
    r!.remove('seerr_cle');
    if (effacerTmdb) {
      r!['tmdb_cle'] = '';
    } else if (_tmdb.text.trim().isNotEmpty) {
      r!['tmdb_cle'] = _tmdb.text.trim();
    }
    if (effacerSeerr) {
      r!['seerr_cle'] = '';
      r!['seerr_url'] = '';
    } else {
      r!['seerr_url'] = _seerrUrl.text.trim();
      if (_seerrCle.text.trim().isNotEmpty) r!['seerr_cle'] = _seerrCle.text.trim();
    }
    _tmdb.clear();
    _seerrCle.clear();
    await enregistrer();
  }

  @override
  List<Widget> contenu(BuildContext context) {
    final tmdb = r!['tmdb_definie'] == true, seerr = r!['seerr_definie'] == true;
    return [
      const Text('TMDB', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 17)),
      const SizedBox(height: 4),
      Text(
          tmdb
              ? (r!['tmdb_actif'] == true ? '✅ Une clé est enregistrée et marche.' : '⚠️ Une clé est enregistrée, mais TMDB ne répond pas avec elle.')
              : 'Pas de clé : les films gardent le nom de leur fichier, sans affiche. Une clé gratuite se demande sur themoviedb.org (Paramètres → API).',
          style: const TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 8),
      TextField(controller: _tmdb, autofocus: true, obscureText: true, decoration: InputDecoration(labelText: tmdb ? 'Nouvelle clé TMDB (pour la changer)' : 'Clé TMDB')),
      const SizedBox(height: 8),
      Wrap(spacing: 10, children: [
        FilledButton(onPressed: enregistrement ? null : () => _enregistrer(), child: const Text('Enregistrer')),
        if (tmdb) OutlinedButton(onPressed: enregistrement ? null : () => _enregistrer(effacerTmdb: true), child: const Text('Effacer la clé')),
      ]),
      const Divider(height: 40),
      const Text('Jellyseerr / Overseerr (facultatif)', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 17)),
      const SizedBox(height: 4),
      const Text('Pour demander des films et séries depuis Kino.', style: TextStyle(color: Couleurs.texteDoux)),
      const SizedBox(height: 8),
      TextField(controller: _seerrUrl, keyboardType: TextInputType.url, decoration: const InputDecoration(labelText: 'Adresse', hintText: 'http://192.168.1.23:5055')),
      const SizedBox(height: 8),
      TextField(controller: _seerrCle, obscureText: true, decoration: InputDecoration(labelText: seerr ? 'Nouvelle clé d’API (pour la changer)' : 'Clé d’API')),
      const SizedBox(height: 8),
      Wrap(spacing: 10, children: [
        FilledButton(onPressed: enregistrement ? null : () => _enregistrer(), child: const Text('Enregistrer')),
        if (seerr) OutlinedButton(onPressed: enregistrement ? null : () => _enregistrer(effacerSeerr: true), child: const Text('Ne plus utiliser Jellyseerr')),
      ]),
    ];
  }
}

// ---------------------------------------------------------------------------------------------------------------
// Le choix d'un dossier du serveur (GET /api/reglages/dossiers?chemin=…), utilisable à la télécommande.

Future<String?> choisirDossier(BuildContext context, {required String titre}) =>
    showDialog<String>(context: context, builder: (_) => _ChoixDossier(titre: titre));

class _ChoixDossier extends StatefulWidget {
  final String titre;
  const _ChoixDossier({required this.titre});
  @override
  State<_ChoixDossier> createState() => _ChoixDossierState();
}

class _ChoixDossierState extends State<_ChoixDossier> {
  Map<String, dynamic>? _v;
  String? _erreur;

  @override
  void initState() {
    super.initState();
    _aller('');
  }

  Future<void> _aller(String chemin) async {
    setState(() => _v = null);
    try {
      final v = await Api.i.get('/api/reglages/dossiers', {'chemin': chemin}) as Map<String, dynamic>;
      setState(() {
        _v = v;
        _erreur = v['identifiant'] == true ? 'Ce partage demande un identifiant : règle-le depuis la page web des réglages du serveur.' : v['erreur'] as String?;
      });
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final v = _v, chemin = '${v?['chemin'] ?? ''}', parent = v?['parent'];
    final dossiers = (v?['dossiers'] as List? ?? []).cast<Map>();
    return AlertDialog(
      title: Text(widget.titre),
      content: SizedBox(
        width: 560,
        height: 460,
        child: v == null
            ? const Center(child: CircularProgressIndicator())
            : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(chemin.isEmpty ? 'Choisis un disque ou un dossier de départ' : chemin, style: const TextStyle(color: Couleurs.texteDoux)),
                if (_erreur != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(_erreur!, style: const TextStyle(color: Couleurs.rouge))),
                const SizedBox(height: 8),
                Expanded(
                  child: ListView(children: [
                    if (parent != null)
                      ListTile(leading: const Icon(Icons.arrow_upward_rounded), title: const Text('Dossier parent'), onTap: () => _aller('$parent')),
                    for (final (i, d) in dossiers.indexed)
                      ListTile(
                        autofocus: i == 0 && parent == null,
                        leading: Icon(d['type'] == 'disque' ? Icons.storage_rounded : d['type'] == 'reseau' || d['type'] == 'partage' ? Icons.lan_outlined : Icons.folder_rounded,
                            color: Couleurs.ambre),
                        title: Text('${d['nom']}'),
                        onTap: () => _aller('${d['chemin']}'),
                      ),
                    if (dossiers.isEmpty && _erreur == null) const Padding(padding: EdgeInsets.all(12), child: Text('Pas de sous-dossier.', style: TextStyle(color: Couleurs.texteFaible))),
                  ]),
                ),
              ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Annuler')),
        FilledButton(onPressed: chemin.isEmpty || _erreur != null ? null : () => Navigator.of(context).pop(chemin), child: const Text('Choisir ce dossier')),
      ],
    );
  }
}

// ---------------------------------------------------------------------------------------------------------------
// Profils et enfants (GET / PUT /api/reglages/enfants, PUT /api/reglages/profils/{id}/photo)

class PageEnfants extends StatefulWidget {
  const PageEnfants({super.key});
  @override
  State<PageEnfants> createState() => _PageEnfantsState();
}

class _PageEnfantsState extends State<PageEnfants> {
  Map<String, dynamic>? _d;
  String? _erreur;

  @override
  void initState() {
    super.initState();
    _charger();
  }

  Future<void> _charger([Map<String, dynamic>? d]) async {
    try {
      final v = d ?? Map<String, dynamic>.from(await Api.i.get('/api/reglages/enfants') as Map);
      setState(() => _d = v);
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  Future<void> _changer(Map<String, dynamic> corps, String ok) async {
    try {
      final r = await Api.i.envoyer('PUT', '/api/reglages/enfants', corps);
      await _charger(r is Map && r['profils'] != null ? Map<String, dynamic>.from(r) : null);
      if (mounted) _dire(context, ok);
    } catch (e) {
      if (mounted) _dire(context, '$e', erreur: true);
    }
  }

  Future<void> _photo(int id) async {
    try {
      final r = await FilePicker.pickFiles(dialogTitle: 'Choisis une photo', type: FileType.image);
      if (r.isEmpty) return;
      final octets = await r.first.readAsBytes();
      final codec = await ui.instantiateImageCodec(octets, targetWidth: 512);
      final image = (await codec.getNextFrame()).image;
      final png = await image.toByteData(format: ui.ImageByteFormat.png);
      await Api.i.envoyerImage('/api/reglages/profils/$id/photo', png!.buffer.asUint8List(), {}, 'PUT');
      await _charger();
      if (mounted) _dire(context, 'Photo enregistrée.');
    } catch (e) {
      if (mounted) _dire(context, 'Photo impossible : $e', erreur: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final d = _d;
    if (d == null) {
      return _Page(
          titre: 'Profils et enfants',
          enfant: _erreur != null ? _Message(icone: Icons.error_outline_rounded, texte: _erreur!) : const Center(child: CircularProgressIndicator()));
    }
    final ages = (d['ages'] as List).cast<Map>();
    final profils = (d['profils'] as List).cast<Map>();
    final titres = (d['titres'] as List? ?? []).cast<Map>();
    const groupes = [
      ('enfants', '👶 Seulement pour les enfants', 'Cachés aux adultes, montrés aux enfants.'),
      ('montrer', '✅ Montrés aux enfants', 'Même si leur âge ne le permet pas.'),
      ('cacher', '🚫 Cachés aux enfants', 'Même si leur âge le permet.'),
    ];
    return _Page(
      titre: 'Profils et enfants',
      enfant: _Bloc(enfants: [
        const Text('L’âge d’un profil décide de ce qu’il voit. Il ne se change qu’ici (ou sur la page web), avec le mot de passe.',
            style: TextStyle(color: Couleurs.texteDoux)),
        const SizedBox(height: 14),
        for (final (i, p) in profils.indexed)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Row(children: [
              SizedBox(width: 52, height: 52, child: AvatarProfil(avatar: '${p['avatar'] ?? ''}', nom: '${p['nom']}', taille: 52)),
              const SizedBox(width: 14),
              Expanded(child: Text('${p['nom']}', style: const TextStyle(fontSize: 17))),
              IconButton(tooltip: 'Changer la photo de ${p['nom']}', icon: const Icon(Icons.photo_camera_outlined), onPressed: () => _photo(p['id'] as int)),
              const SizedBox(width: 6),
              DropdownButton<int>(
                autofocus: i == 0,
                value: (p['age_max'] ?? 0) as int,
                items: [for (final a in ages) DropdownMenuItem(value: a['age'] as int, child: Text('${a['nom']}'))],
                onChanged: (v) => _changer({'profil': p['id'], 'age_max': v ?? 0}, 'Âge enregistré.'),
              ),
            ]),
          ),
        for (final g in groupes) ...[
          const SizedBox(height: 18),
          Text(g.$2, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
          Text(g.$3, style: const TextStyle(color: Couleurs.texteFaible, fontSize: 13)),
          const SizedBox(height: 4),
          if (!titres.any((t) => t['choix'] == g.$1)) const Text('Aucun.', style: TextStyle(color: Couleurs.texteFaible)),
          for (final t in titres.where((t) => t['choix'] == g.$1))
            Row(children: [
              Expanded(child: Text('${t['genre'] == 'serie' ? '📺' : '🎬'} ${t['titre']}${t['annee'] != null && t['annee'] != 0 ? ' (${t['annee']})' : ''}')),
              TextButton(onPressed: () => _changer({'genre': t['genre'], 'id': t['id'], 'choix': ''}, 'Revenu à la règle de l’âge.'), child: const Text('Revenir à la règle de l’âge')),
            ]),
        ],
        const SizedBox(height: 14),
        const Text('Pour ajouter un titre : sur sa fiche, le bouton 🧒 Enfants.', style: TextStyle(color: Couleurs.texteFaible, fontSize: 13)),
      ]),
    );
  }
}

// ---------------------------------------------------------------------------------------------------------------
// Hors de la maison (GET / PUT /api/reglages/internet)

class PageInternet extends StatefulWidget {
  const PageInternet({super.key});
  @override
  State<PageInternet> createState() => _PageInternetState();
}

class _PageInternetState extends State<PageInternet> {
  Map<String, dynamic>? _d;
  List<Map> _profils = [];
  String? _erreur;
  final _adresse = TextEditingController(), _port = TextEditingController(), _nom = TextEditingController(), _mdp = TextEditingController();
  final Set<int> _nouveauxProfils = {};

  @override
  void initState() {
    super.initState();
    _charger();
  }

  @override
  void dispose() {
    for (final c in [_adresse, _port, _nom, _mdp]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _charger([Map<String, dynamic>? d]) async {
    try {
      final v = d ?? Map<String, dynamic>.from(await Api.i.get('/api/reglages/internet') as Map);
      final e = await Api.i.get('/api/reglages/enfants') as Map;
      setState(() {
        _d = v;
        _profils = (e['profils'] as List).cast<Map>();
        _adresse.text = '${v['adresse'] ?? ''}';
        _port.text = '${v['port'] ?? ''}';
      });
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  Future<Map<String, dynamic>?> _envoyer(Map<String, dynamic> corps, String ok) async {
    try {
      final r = Map<String, dynamic>.from(await Api.i.envoyer('PUT', '/api/reglages/internet', corps) as Map);
      if (r['comptes'] != null) await _charger(r);
      if (mounted) _dire(context, ok);
      return r;
    } catch (e) {
      if (mounted) _dire(context, '$e', erreur: true);
      return null;
    }
  }

  Future<void> _porte(bool ouvrir) async {
    final r = await _envoyer(ouvrir ? {'port': _port.text.trim(), 'adresse': _adresse.text.trim()} : {'port': '', 'adresse': ''},
        ouvrir ? 'Enregistré.' : 'Porte internet fermée.');
    if (r != null && r['comptes'] == null && mounted) {
      await _attendreRedemarrage(context);
      await _charger();
    }
  }

  String _nomProfil(int id) => '${(_profils.firstWhere((p) => p['id'] == id, orElse: () => {'nom': '?'}))['nom']}';

  Future<void> _modifierCompte(Map c) async {
    final choisis = (c['profils'] as List).cast<int>().toSet();
    final mdp = TextEditingController();
    final r = await showDialog<String>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, maj) => AlertDialog(
          title: Text('Compte « ${c['nom']} »'),
          content: SizedBox(
            width: 440,
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('Profils permis (aucun coché = tous)', style: TextStyle(color: Couleurs.texteDoux)),
              for (final p in _profils)
                CheckboxListTile(
                  value: choisis.contains(p['id']),
                  title: Text('${p['nom']}'),
                  onChanged: (v) => maj(() => v == true ? choisis.add(p['id'] as int) : choisis.remove(p['id'])),
                ),
              TextField(controller: mdp, obscureText: true, decoration: const InputDecoration(labelText: 'Nouveau mot de passe (facultatif)')),
            ]),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.of(ctx).pop('supprimer'), child: const Text('Supprimer le compte', style: TextStyle(color: Couleurs.rouge))),
            TextButton(onPressed: () => Navigator.of(ctx).pop(), child: const Text('Annuler')),
            FilledButton(onPressed: () => Navigator.of(ctx).pop('ok'), child: const Text('Enregistrer')),
          ],
        ),
      ),
    );
    if (r == 'ok') {
      await _envoyer({'compte': {'id': c['id'], 'mdp': mdp.text, 'profils': choisis.toList()}}, 'Compte enregistré.');
    } else if (r == 'supprimer' && mounted) {
      final sur = await showDialog<bool>(
          context: context,
          builder: (ctx) => AlertDialog(
                title: Text('Supprimer « ${c['nom']} » ?'),
                content: const Text('Ses appareils seront déconnectés.'),
                actions: [
                  TextButton(onPressed: () => Navigator.of(ctx).pop(false), child: const Text('Annuler')),
                  FilledButton(style: FilledButton.styleFrom(backgroundColor: Couleurs.rouge), onPressed: () => Navigator.of(ctx).pop(true), child: const Text('Supprimer')),
                ],
              ));
      if (sur == true) await _envoyer({'supprimer_compte': c['id']}, 'Compte supprimé.');
    }
    mdp.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final d = _d;
    if (d == null) {
      return _Page(
          titre: 'Hors de la maison',
          enfant: _erreur != null ? _Message(icone: Icons.error_outline_rounded, texte: _erreur!) : const Center(child: CircularProgressIndicator()));
    }
    final ouverte = '${d['port'] ?? ''}'.isNotEmpty;
    final comptes = (d['comptes'] as List).cast<Map>(), appareils = (d['appareils'] as List).cast<Map>(), refus = (d['refus'] as List? ?? []).cast<Map>();
    String quand(dynamic t) {
      final x = DateTime.fromMillisecondsSinceEpoch(((t ?? 0) as num).toInt() * 1000);
      String z(int n) => n.toString().padLeft(2, '0');
      return '${z(x.day)}/${z(x.month)} à ${z(x.hour)} h ${z(x.minute)}';
    }

    return _Page(
      titre: 'Hors de la maison (4G, 5G)',
      enfant: _Bloc(enfants: [
        Text(ouverte ? '🟢 Ouverte : ${d['adresse']}' : '⚪ Fermée : Kino ne marche qu’à la maison.', style: const TextStyle(fontSize: 16)),
        const SizedBox(height: 6),
        const Text(
            'Il faut une adresse en https:// qui renvoie vers ce serveur (porte d’entrée HTTPS : Caddy, Nginx Proxy Manager…). Par internet, tout demande un compte, et les paramètres restent fermés.',
            style: TextStyle(color: Couleurs.texteDoux)),
        const SizedBox(height: 12),
        TextField(controller: _adresse, autofocus: true, keyboardType: TextInputType.url, decoration: const InputDecoration(labelText: 'Adresse internet', hintText: 'https://kino.mondomaine.fr')),
        const SizedBox(height: 8),
        TextField(controller: _port, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'Port de la porte internet', hintText: '8099')),
        const SizedBox(height: 10),
        Wrap(spacing: 10, children: [
          FilledButton(onPressed: () => _porte(true), child: Text(ouverte ? 'Enregistrer' : 'Ouvrir la porte internet')),
          if (ouverte) OutlinedButton(onPressed: () => _porte(false), child: const Text('Fermer la porte internet')),
        ]),
        const Divider(height: 40),
        const Text('👤 Comptes', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 17)),
        const Text('Dans Kino Player : 🌍 « Hors de la maison », puis ce nom et ce mot de passe.', style: TextStyle(color: Couleurs.texteDoux)),
        const SizedBox(height: 6),
        if (comptes.isEmpty) const Text('Pas encore de compte.', style: TextStyle(color: Couleurs.texteFaible)),
        for (final c in comptes)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.person_outline_rounded),
            title: Text('${c['nom']}'),
            subtitle: Text((c['profils'] as List).isEmpty ? 'Tous les profils' : 'Profils : ${(c['profils'] as List).map((i) => _nomProfil(i as int)).join(', ')}'),
            trailing: const Icon(Icons.edit_outlined),
            onTap: () => _modifierCompte(c),
          ),
        const SizedBox(height: 10),
        const Text('Nouveau compte', style: TextStyle(fontWeight: FontWeight.w600)),
        TextField(controller: _nom, decoration: const InputDecoration(labelText: 'Nom')),
        TextField(controller: _mdp, obscureText: true, decoration: const InputDecoration(labelText: 'Mot de passe (8 caractères au moins)')),
        const SizedBox(height: 6),
        const Text('Profils permis (aucun coché = tous)', style: TextStyle(color: Couleurs.texteDoux)),
        Wrap(spacing: 8, children: [
          for (final p in _profils)
            FilterChip(
              label: Text('${p['nom']}'),
              selected: _nouveauxProfils.contains(p['id']),
              onSelected: (v) => setState(() => v ? _nouveauxProfils.add(p['id'] as int) : _nouveauxProfils.remove(p['id'])),
            ),
        ]),
        const SizedBox(height: 8),
        Align(
          alignment: Alignment.centerLeft,
          child: FilledButton.icon(
            onPressed: () async {
              final r = await _envoyer({'compte': {'nom': _nom.text.trim(), 'mdp': _mdp.text, 'profils': _nouveauxProfils.toList()}}, 'Compte ajouté.');
              if (r != null) {
                _nom.clear();
                _mdp.clear();
                setState(_nouveauxProfils.clear);
              }
            },
            icon: const Icon(Icons.person_add_alt_1_rounded),
            label: const Text('Ajouter le compte'),
          ),
        ),
        const Divider(height: 40),
        const Text('📱 Appareils connectés', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 17)),
        if (appareils.isEmpty) const Text('Aucun appareil connecté.', style: TextStyle(color: Couleurs.texteFaible)),
        for (final x in appareils)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.devices_rounded),
            title: Text('${x['appareil'] == null || '${x['appareil']}'.isEmpty ? 'Appareil' : x['appareil']} · ${x['compte']}'),
            subtitle: Text('vu le ${quand(x['vu_le'])}${'${x['ip'] ?? ''}'.isNotEmpty ? ' · ${x['ip']}' : ''}'),
            trailing: TextButton(onPressed: () => _envoyer({'oublier_appareil': x['id']}, 'Appareil déconnecté.'), child: const Text('Déconnecter')),
          ),
        if (refus.isNotEmpty) ...[
          const SizedBox(height: 14),
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: Text('⚠️ Connexions refusées récentes (${refus.length})'),
            children: [
              for (final x in refus.take(20))
                Align(
                    alignment: Alignment.centerLeft,
                    child: Text('${quand(x['quand'])} · « ${x['nom']} » depuis ${x['ip']} : ${x['raison']}', style: const TextStyle(color: Couleurs.texteDoux, fontSize: 13))),
            ],
          ),
        ],
      ]),
    );
  }
}

// ---------------------------------------------------------------------------------------------------------------
// Mot de passe des paramètres

class PageMdp extends StatefulWidget {
  const PageMdp({super.key});
  @override
  State<PageMdp> createState() => _PageMdpState();
}

class _PageMdpState extends State<PageMdp> {
  final _a = TextEditingController(), _b = TextEditingController();
  String? _erreur;

  @override
  void dispose() {
    _a.dispose();
    _b.dispose();
    super.dispose();
  }

  Future<void> _changer() async {
    if (_a.text != _b.text) return setState(() => _erreur = 'Les deux mots de passe ne sont pas pareils.');
    try {
      await Api.i.post('/api/reglages/mdp', {'mdp': _a.text});
      if (!mounted) return;
      _dire(context, 'Mot de passe changé.');
      Navigator.of(context).pop();
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  @override
  Widget build(BuildContext context) => _Page(
        titre: 'Mot de passe des paramètres',
        enfant: _Bloc(enfants: [
          const Text('Le même mot de passe sert dans l’appli et sur la page web des réglages. 6 caractères au moins.', style: TextStyle(color: Couleurs.texteDoux)),
          const SizedBox(height: 12),
          TextField(controller: _a, autofocus: true, obscureText: true, decoration: const InputDecoration(labelText: 'Nouveau mot de passe')),
          const SizedBox(height: 8),
          TextField(controller: _b, obscureText: true, decoration: const InputDecoration(labelText: 'Encore une fois'), onSubmitted: (_) => _changer()),
          if (_erreur != null) Padding(padding: const EdgeInsets.only(top: 10), child: Text(_erreur!, style: const TextStyle(color: Couleurs.rouge))),
          const SizedBox(height: 14),
          Align(alignment: Alignment.centerLeft, child: FilledButton(onPressed: _changer, child: const Text('Changer le mot de passe'))),
        ]),
      );
}

// ---------------------------------------------------------------------------------------------------------------
// Petits morceaux communs

void _dire(BuildContext context, String texte, {bool erreur = false}) => ScaffoldMessenger.of(context)
    .showSnackBar(SnackBar(content: Text(texte), backgroundColor: erreur ? Couleurs.rouge : null, duration: Duration(seconds: erreur ? 6 : 3)));

class _Page extends StatelessWidget {
  final String titre;
  final Widget enfant;
  const _Page({required this.titre, required this.enfant});
  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: Couleurs.fond,
        appBar: AppBar(title: Text(titre), backgroundColor: Couleurs.fond),
        body: enfant,
      );
}

/// Une colonne centrée, pas trop large, qu'on fait défiler.
class _Bloc extends StatelessWidget {
  final List<Widget> enfants;
  const _Bloc({required this.enfants});
  @override
  Widget build(BuildContext context) => FocusTraversalGroup(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 12, 20, 40),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 720),
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: enfants),
            ),
          ),
        ),
      );
}

class _Rubrique extends StatelessWidget {
  final IconData icone;
  final String titre, detail;
  final VoidCallback onTap;
  final bool autofocus;
  const _Rubrique({required this.icone, required this.titre, required this.detail, required this.onTap, this.autofocus = false});
  @override
  Widget build(BuildContext context) => Card(
        color: Couleurs.surface,
        margin: const EdgeInsets.only(bottom: 8),
        child: ListTile(
          autofocus: autofocus,
          leading: Icon(icone, color: Couleurs.ambre, size: 28),
          title: Text(titre, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
          subtitle: Text(detail, style: const TextStyle(color: Couleurs.texteDoux)),
          trailing: const Icon(Icons.chevron_right_rounded),
          onTap: onTap,
        ),
      );
}

class _Ligne extends StatelessWidget {
  final String nom, valeur;
  const _Ligne(this.nom, this.valeur);
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          SizedBox(width: 230, child: Text(nom, style: const TextStyle(color: Couleurs.texteDoux))),
          Expanded(child: Text(valeur, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600))),
        ]),
      );
}

class _Message extends StatelessWidget {
  final IconData icone;
  final String texte;
  const _Message({required this.icone, required this.texte});
  @override
  Widget build(BuildContext context) => Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Icon(icone, size: 48, color: Couleurs.texteDoux),
            const SizedBox(height: 14),
            Text(texte, textAlign: TextAlign.center, style: const TextStyle(fontSize: 16, color: Couleurs.texteDoux)),
          ]),
        ),
      );
}
