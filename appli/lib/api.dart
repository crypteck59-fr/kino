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

  String base = '';
  String cle = '';
  Profil? profil;
  final _client = http.Client();

  static const adresseParDefaut = 'http://192.168.1.23:8097';

  Future<void> charger() async {
    final p = await SharedPreferences.getInstance();
    base = p.getString('serveur') ?? '';
    cle = p.getString('cle') ?? '';
  }

  Future<void> enregistrer(String adresse, String nouvelleCle) async {
    base = adresse.trim().replaceAll(RegExp(r'/+$'), '');
    if (!base.startsWith('http')) base = 'http://$base';
    cle = nouvelleCle.trim();
    final p = await SharedPreferences.getInstance();
    await p.setString('serveur', base);
    await p.setString('cle', cle);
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
      };

  Uri uri(String chemin, [Map<String, String>? q]) {
    final params = <String, String>{
      if (profil != null) 'profil': '${profil!.id}',
      ...?q,
    };
    return Uri.parse('$base$chemin').replace(queryParameters: params.isEmpty ? null : params);
  }

  dynamic _lire(http.Response r) {
    final corps = utf8.decode(r.bodyBytes);
    final v = corps.isEmpty ? null : jsonDecode(corps);
    if (r.statusCode >= 400) {
      final msg = v is Map && v['erreur'] != null ? v['erreur'] as String : 'erreur ${r.statusCode}';
      throw ErreurApi(msg, r.statusCode);
    }
    return v;
  }

  Future<dynamic> get(String chemin, [Map<String, String>? q]) async {
    try {
      final r = await _client.get(uri(chemin, q), headers: _entetes).timeout(const Duration(seconds: 15));
      return _lire(r);
    } on SocketException {
      throw ErreurApi('Le serveur ne répond pas ($base).');
    } on HttpException {
      throw ErreurApi('Le serveur ne répond pas ($base).');
    }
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
  Future<dynamic> envoyerImage(String chemin, List<int> octets, [Map<String, String>? q]) async {
    try {
      final req = http.Request('POST', uri(chemin, q ?? {}))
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
    if ((c.startsWith('/api/lecture/') || c.startsWith('/api/photos/')) && cle.isNotEmpty) {
      return '$base$c${c.contains('?') ? '&' : '?'}cle=${Uri.encodeQueryComponent(cle)}';
    }
    return '$base$c';
  }

  /// Adresse de lecture par le serveur (la clé passe dans l'adresse, pour le lecteur).
  String flux(String chemin, [Map<String, String>? q]) {
    final params = <String, String>{...?q, if (cle.isNotEmpty) 'cle': cle};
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
