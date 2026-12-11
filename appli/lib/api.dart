// Liaison avec le serveur du NAS (API JSON) et réglages gardés sur l'appareil.

import 'dart:convert';
import 'dart:io';

import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

class ErreurApi implements Exception {
  final String message;
  final int code;
  ErreurApi(this.message, [this.code = 0]);
  @override
  String toString() => message;
}

/// Profil en cours d'utilisation.
class Profil {
  final int id;
  final String nom;
  final String avatar;
  final bool avecPin;
  final bool enfant;
  final int ageMax; // âge d'un profil enfant (6, 10, 12, 16), 0 = adulte
  Profil.depuis(Map<String, dynamic> m)
      : id = m['id'] as int,
        nom = m['nom'] as String,
        avatar = (m['avatar'] ?? '') as String,
        avecPin = (m['avec_pin'] ?? false) as bool,
        enfant = (m['enfant'] ?? false) as bool,
        ageMax = (m['age_max'] ?? 0) as int;
}

class Api {
  Api._();
  static final Api i = Api._();

  /// Adresse utilisée en ce moment : celle de la maison, ou l'adresse internet quand on est dehors (4G, 5G).
  String base = '';
  String maison = ''; // adresse du serveur sur le réseau de la maison
  String internet = ''; // adresse internet (https://…), si on s'est connecté avec un compte
  String jeton = ''; // jeton du compte (accès hors de la maison)
  String compte = ''; // nom du compte
  String internetPropose = ''; // adresse internet annoncée par le serveur de la maison
  String cle = '';
  /// Session des Paramètres (mot de passe des réglages du serveur) : gardée en mémoire seulement, oubliée en quittant les Paramètres.
  String sessionReglages = '';
  Profil? profil;
  final _client = http.Client();

  static const adresseParDefaut = 'http://192.168.1.23:8097';

  bool get surInternet => internet.isNotEmpty && base == internet;

  Future<void> charger() async {
    final p = await SharedPreferences.getInstance();
    maison = p.getString('serveur') ?? '';
    cle = p.getString('cle') ?? '';
    internet = p.getString('internet') ?? '';
    jeton = p.getString('jeton') ?? '';
    compte = p.getString('compte') ?? '';
    internetPropose = p.getString('internet_propose') ?? '';
    base = maison.isNotEmpty ? maison : (jeton.isNotEmpty ? internet : '');
  }

  Future<void> enregistrer(String adresse, String nouvelleCle) async {
    base = adresse.trim().replaceAll(RegExp(r'/+$'), '');
    if (!base.startsWith('http')) base = 'http://$base';
    maison = base;
    cle = nouvelleCle.trim();
    final p = await SharedPreferences.getInstance();
    await p.setString('serveur', base);
    await p.setString('cle', cle);
  }

  /// Maison ou internet ? On essaie la maison (1,5 s) ; sinon l'adresse internet, si on a un compte.
  /// Renvoie vrai si l'adresse a changé.
  Future<bool> choisirReseau() async {
    final avant = base;
    if (maison.isNotEmpty) {
      try {
        final r = await _client.get(Uri.parse('$maison/api/sante'), headers: _entetes).timeout(const Duration(milliseconds: 1500));
        if (r.statusCode < 500) {
          base = maison;
          _retenirInternet(r);
          return base != avant;
        }
      } catch (_) {}
    }
    if (internet.isNotEmpty && jeton.isNotEmpty) base = internet;
    return base != avant;
  }

  /// Le serveur de la maison annonce son adresse internet : on la propose quand on se connecte pour sortir.
  void _retenirInternet(http.Response r) {
    try {
      final v = jsonDecode(utf8.decode(r.bodyBytes));
      final a = v is Map ? (v['internet'] ?? '') as String : '';
      if (a != internetPropose) {
        internetPropose = a;
        SharedPreferences.getInstance().then((p) => p.setString('internet_propose', a));
      }
    } catch (_) {}
  }

  /// Connexion avec un compte (nom + mot de passe) pour regarder hors de la maison.
  /// Faite à la maison ou déjà dehors : le jeton reçu sert pour l'adresse internet.
  Future<void> connecterInternet(String adresse, String nom, String mdp, String appareil) async {
    var a = adresse.trim().replaceAll(RegExp(r'/+$'), '');
    if (a.isEmpty) throw ErreurApi('Il faut l’adresse internet (https://…).');
    if (!a.startsWith('http')) a = 'https://$a';
    if (!a.startsWith('https://')) throw ErreurApi('L’adresse internet doit commencer par https://');
    // À la maison, on passe par le serveur de la maison (même compte) ; sinon par l'adresse internet.
    final par = maison.isNotEmpty && base == maison ? maison : a;
    http.Response r;
    try {
      r = await _client
          .post(Uri.parse('$par/api/connexion'),
              headers: {..._entetes, 'Content-Type': 'application/json'}, body: jsonEncode({'nom': nom, 'mdp': mdp, 'appareil': appareil}))
          .timeout(const Duration(seconds: 20));
    } on Exception {
      throw ErreurApi('Pas de réponse de $par.');
    }
    final v = _lire(r) as Map<String, dynamic>;
    internet = ((v['adresse_internet'] ?? '') as String).isNotEmpty ? v['adresse_internet'] as String : a;
    jeton = v['jeton'] as String;
    compte = (v['compte'] ?? nom) as String;
    final p = await SharedPreferences.getInstance();
    await p.setString('internet', internet);
    await p.setString('jeton', jeton);
    await p.setString('compte', compte);
    if (base.isEmpty) base = internet;
  }

  Future<void> deconnecterInternet() async {
    try {
      await envoyer('POST', '/api/deconnexion', const {});
    } catch (_) {}
    final p = await SharedPreferences.getInstance();
    for (final k in ['internet', 'jeton', 'compte']) {
      await p.remove(k);
    }
    if (surInternet) base = maison;
    internet = jeton = compte = '';
  }

  Future<int?> dernierProfil() async =>
      (await SharedPreferences.getInstance()).getInt('profil');

  Future<void> choisirProfil(Profil? p) async {
    profil = p;
    final prefs = await SharedPreferences.getInstance();
    if (p == null) {
      await prefs.remove('profil');
    } else {
      await prefs.setInt('profil', p.id);
    }
  }

  Map<String, String> get _entetes => {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
        if (cle.isNotEmpty) 'X-Cle': cle,
        if (jeton.isNotEmpty) 'X-Jeton': jeton,
        if (sessionReglages.isNotEmpty) 'Cookie': 'kino_reglages=$sessionReglages',
      };

  Uri uri(String chemin, [Map<String, String>? q]) {
    final params = <String, String>{
      if (profil != null) 'profil': '${profil!.id}',
      ...?q,
    };
    return Uri.parse('$base$chemin').replace(queryParameters: params.isEmpty ? null : params);
  }

  dynamic _lire(http.Response r) {
    // Connexion aux Paramètres : le serveur pose sa session dans un cookie, qu'on renvoie ensuite comme un navigateur.
    final sc = r.headers['set-cookie'];
    if (sc != null) {
      final m = RegExp(r'kino_reglages=([^;,]*)').firstMatch(sc);
      if (m != null) sessionReglages = m.group(1)!;
    }
    final corps = utf8.decode(r.bodyBytes);
    final v = corps.isEmpty ? null : jsonDecode(corps);
    if (r.statusCode >= 400) {
      final msg = v is Map && v['erreur'] != null ? v['erreur'] as String : 'erreur ${r.statusCode}';
      throw ErreurApi(msg, r.statusCode);
    }
    return v;
  }

  Future<dynamic> get(String chemin, [Map<String, String>? q, bool reessai = true]) async {
    try {
      final r = await _client.get(uri(chemin, q), headers: _entetes).timeout(const Duration(seconds: 15));
      return _lire(r);
    } on Exception catch (e) {
      if (e is ErreurApi) rethrow;
      // On vient peut-être de quitter la maison (ou d'y rentrer) : on change d'adresse et on réessaie une fois.
      if (reessai && internet.isNotEmpty && await choisirReseau()) return get(chemin, q, false);
      throw ErreurApi('Le serveur ne répond pas ($base).');
    }
  }

  /// Attente longue (la télé qui attend qu'on lui demande un film) : le serveur répond au bout de 25 s au plus.
  Future<dynamic> attendre(String chemin, Map<String, String> q) async {
    final r = await _client.get(uri(chemin, q), headers: _entetes).timeout(const Duration(seconds: 40));
    return _lire(r);
  }

  Future<dynamic> envoyer(String methode, String chemin, Object corps) async {
    try {
      final req = http.Request(methode, uri(chemin, {}))
        ..headers.addAll(_entetes)
        ..body = jsonEncode(corps);
      // Le scan demandé par « Actualiser » peut prendre plus longtemps.
      final delai = chemin.contains('attendre=1') ? const Duration(minutes: 5) : const Duration(seconds: 15);
      final r = await http.Response.fromStream(await _client.send(req).timeout(delai));
      return _lire(r);
    } on SocketException {
      throw ErreurApi('Le serveur ne répond pas ($base).');
    }
  }

  Future<dynamic> post(String chemin, Object corps) => envoyer('POST', chemin, corps);

  /// Envoi d'une image (photo de profil) : les octets tels quels dans le corps.
  Future<dynamic> envoyerImage(String chemin, List<int> octets, [Map<String, String>? q, String methode = 'POST']) async {
    try {
      final req = http.Request(methode, uri(chemin, q ?? {}))
        ..headers.addAll({..._entetes, 'Content-Type': 'application/octet-stream'})
        ..bodyBytes = octets;
      final r = await http.Response.fromStream(await _client.send(req).timeout(const Duration(seconds: 60)));
      return _lire(r);
    } on SocketException {
      throw ErreurApi('Le serveur ne répond pas ($base).');
    }
  }

  /// Adresse complète d'une image (les affiches ne demandent pas la clé ; les pages des BD, si).
  String image(dynamic chemin) {
    if (chemin == null || chemin == '') return '';
    final c = '$chemin';
    if (c.startsWith('http')) return c;
    // Dehors, tout passe par le compte (jeton dans l'adresse : les images et le lecteur ne savent pas ajouter d'en-tête).
    if (surInternet && c.startsWith('/api/')) return '$base$c${c.contains('?') ? '&' : '?'}jeton=$jeton';
    if ((c.startsWith('/api/lecture/') || c.startsWith('/api/photos/')) && cle.isNotEmpty) {
      return '$base$c${c.contains('?') ? '&' : '?'}cle=${Uri.encodeQueryComponent(cle)}';
    }
    return '$base$c';
  }

  /// Adresse de lecture par le serveur (la clé passe dans l'adresse, pour le lecteur).
  String flux(String chemin, [Map<String, String>? q]) {
    final params = <String, String>{...?q, if (cle.isNotEmpty && !surInternet) 'cle': cle, if (surInternet) 'jeton': jeton};
    return Uri.parse('$base$chemin').replace(queryParameters: params.isEmpty ? null : params).toString();
  }

  /// Enregistre où on en est (appelé pendant la lecture).
  Future<void> progression(int fichier, double position, double duree) async {
    if (profil == null) return;
    try {
      await post('/api/progression', {
        'profil_id': profil!.id,
        'fichier_id': fichier,
        'position': position,
        'duree': duree,
      });
    } catch (_) {
      // Pas grave : on réessaiera au prochain passage.
    }
  }
}

/// « 1 h 52 », « 47 min »
String duree(num secondes) {
  final s = secondes.round();
  final h = s ~/ 3600;
  final m = (s % 3600) ~/ 60;
  if (h > 0) return '$h h ${m.toString().padLeft(2, '0')}';
  return '$m min';
}

/// « 1:02:13 »
String horloge(num secondes) {
  final s = secondes.round();
  final h = s ~/ 3600;
  final m = (s % 3600) ~/ 60;
  final r = s % 60;
  final mm = m.toString().padLeft(h > 0 ? 2 : 1, '0');
  final rr = r.toString().padLeft(2, '0');
  return h > 0 ? '$h:$mm:$rr' : '$mm:$rr';
}

String deuxChiffres(int n) => n.toString().padLeft(2, '0');
