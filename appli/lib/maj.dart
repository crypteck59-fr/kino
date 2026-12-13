// Mises à jour de l'appli. Kino demande au serveur s'il a une version plus récente
// (installateur Windows ou APK de la télé rangés sur le NAS) et propose de l'installer.
//
// Plus tard (Kino pour d'autres que la maison) : donner une adresse publique ici, et toutes
// les copies de Kino iront y chercher leurs mises à jour, quel que soit leur serveur.

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

import 'api.dart';
import 'essai.dart';
import 'tele.dart';
import 'theme.dart';
import 'version.dart';

const String? adresseMajPublique = null; // null = le serveur auquel l'appli est connectée

bool _dejaVerifie = false;
String? _dejaProposee; // version déjà proposée (on ne la repropose pas toutes les heures)
Timer? _minuterie;

/// « 0.10.2 » > « 0.9.7 »
bool plusRecente(String a, String b) {
  final x = a.split('.').map((e) => int.tryParse(e) ?? 0).toList();
  final y = b.split('.').map((e) => int.tryParse(e) ?? 0).toList();
  for (var i = 0; i < 3; i++) {
    final p = i < x.length ? x[i] : 0, q = i < y.length ? y[i] : 0;
    if (p != q) return p > q;
  }
  return false;
}

String get _plateforme => Platform.isAndroid
    ? 'android'
    : Platform.isWindows
    ? 'windows'
    : Platform.isIOS
    ? 'ios'
    : 'linux';

/// La mise à jour disponible pour cet appareil, ou null : le bouton « Mise à jour » de la barre (avec sa pastille) l'écoute.
/// {version, fichier} = prête sur le serveur, installable d'un toucher ; {version, page} = sortie sur le site seulement.
final majDispo = ValueNotifier<Map<String, dynamic>?>(null);

/// Le bouton « Mise à jour » : installe tout de suite, ou explique où la prendre (iPad, serveur pas encore à jour).
Future<void> lancerMaj(BuildContext context) async {
  final m = majDispo.value;
  if (m == null) return;
  if (m['fichier'] != null) return installerMaj(context, m);
  final ipad = Platform.isIOS;
  await showDialog(
    context: context,
    builder: (c) => AlertDialog(
      title: Text('Kino ${m['version']} est sorti'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            ipad
                ? 'Sur iPad, la nouvelle version s’installe depuis l’ordinateur (Sideloadly), comme la première fois. Les fichiers sont sur la page Kino de La Veillée :'
                : 'Ton serveur Kino n’a pas encore cette version pour cet appareil. Installe d’abord Kino Serveur ${m['version']}, puis l’appli se mettra à jour toute seule. Les fichiers sont sur la page Kino de La Veillée :',
          ),
          const SizedBox(height: 8),
          SelectableText('${m['page'] ?? 'https://beta.la-veillee.fr/kino'}', style: const TextStyle(color: Couleurs.ambre)),
        ],
      ),
      actions: [TextButton(autofocus: true, onPressed: () => Navigator.of(c).pop(), child: const Text('Compris'))],
    ),
  );
}

/// À appeler une fois l'appli ouverte : propose la mise à jour s'il y en a une.
Future<void> verifierMaj(BuildContext context) async {
  if (_dejaVerifie || essai.isNotEmpty) return;
  _dejaVerifie = true;
  // Kino reste souvent ouvert des jours : on regarde aussi toutes les heures.
  _minuterie ??= Timer.periodic(const Duration(hours: 1), (_) {
    if (context.mounted) _chercher(context);
  });
  await _chercher(context);
}

Future<void> _chercher(BuildContext context) async {
  // pas de fichier sur le serveur pour cet appareil (iPad, serveur pas à jour) : on regarde quand même le site de La Veillée
  Future<void> parLeSite() async {
    final s = await versionDuSite();
    if (s != null && plusRecente(s['version']!, versionAppli)) majDispo.value = {'version': s['version'], 'page': s['page']};
  }

  try {
    final m = await Api.i.get('/api/maj') as Map<String, dynamic>;
    final p = m[_plateforme] as Map<String, dynamic>?;
    if (p == null || !plusRecente('${p['version']}', versionAppli)) return await parLeSite();
    majDispo.value = p;
    if (!context.mounted) return;
    if (_dejaProposee == '${p['version']}') return;
    _dejaProposee = '${p['version']}';
    final url = Api.i.flux('/api/maj/fichier/${Uri.encodeComponent('${p['fichier']}')}');
    // Télé : un bandeau en bas ne se joint pas à la télécommande. Une fenêtre, avec « Mettre à jour » déjà sélectionné :
    // il suffit d'appuyer sur OK (puis sur « Installer », la confirmation qu'Android demande toujours).
    if (surTele) {
      final oui = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text('Kino ${p['version']} est prêt'),
          content: Text('Tu as la $versionAppli. Appuie sur OK pour mettre à jour.', style: const TextStyle(fontSize: 18)),
          actions: [
            TextButton(onPressed: () => Navigator.of(c).pop(false), child: const Text('Plus tard')),
            FilledButton.icon(
              autofocus: true,
              onPressed: () => Navigator.of(c).pop(true),
              icon: const Icon(Icons.system_update_alt_rounded),
              label: const Text('Mettre à jour'),
            ),
          ],
        ),
      );
      if (oui == true && context.mounted) await _installer(context, url, '${p['version']}');
      return;
    }
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        duration: const Duration(seconds: 12), // ensuite, le bouton « Mise à jour » de la barre reste là
        content: Text('Kino ${p['version']} est disponible (vous avez la $versionAppli).'),
        action: SnackBarAction(label: 'Mettre à jour', textColor: Couleurs.ambre, onPressed: () => _installer(context, url, '${p['version']}')),
      ),
    );
  } catch (_) {
    // serveur ancien ou injoignable : le site dit au moins s'il y a du nouveau
    try {
      await parLeSite();
    } catch (_) {}
  }
}

/// Pour les Paramètres : la version que le serveur propose pour cet appareil ({version, fichier}), ou null.
Future<Map<String, dynamic>?> majDuServeur() async {
  try {
    final m = await Api.i.get('/api/maj') as Map<String, dynamic>;
    return m[_plateforme] as Map<String, dynamic>?;
  } catch (_) {
    return null;
  }
}

Future<void> installerMaj(BuildContext context, Map<String, dynamic> p) =>
    _installer(context, Api.i.flux('/api/maj/fichier/${Uri.encodeComponent('${p['fichier']}')}'), '${p['version']}');

/// Les adresses du site de La Veillée, où sont publiées les versions de Kino (page « Kino » des membres).
const sitesVeillee = ['https://beta.la-veillee.fr', 'https://la-veillee.fr'];

/// La dernière version de Kino publiée sur le site de La Veillée : {version, page}, ou null si le site ne répond pas.
Future<Map<String, String>?> versionDuSite() async {
  for (final site in essai['site'] != null ? [essai['site']!] : sitesVeillee) {
    try {
      final r = await http.get(Uri.parse('$site/kino/version')).timeout(const Duration(seconds: 6));
      if (r.statusCode != 200) continue;
      final v = jsonDecode(utf8.decode(r.bodyBytes));
      if (v is Map && v['version'] is String) return {'version': v['version'] as String, 'page': '$site${v['page'] ?? '/kino'}'};
    } catch (_) {}
  }
  return null;
}

Future<void> _installer(BuildContext context, String url, String version) async {
  final avance = ValueNotifier<double?>(null);
  final message = ValueNotifier<String>('Téléchargement de Kino $version…');
  showDialog(
    context: context,
    barrierDismissible: false,
    builder: (_) => AlertDialog(
      title: const Text('Mise à jour'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ValueListenableBuilder(valueListenable: message, builder: (_, m, __) => Text(m)),
          const SizedBox(height: 16),
          ValueListenableBuilder(
            valueListenable: avance,
            builder: (_, v, __) => LinearProgressIndicator(value: v, color: Couleurs.ambre),
          ),
        ],
      ),
    ),
  );
  try {
    if (Platform.isAndroid) {
      // La télé télécharge l'APK elle-même puis ouvre l'installeur d'Android (« Installer ? »).
      final r = await const MethodChannel('kino/lecteur').invokeMethod<String>('installerMaj', {'url': url});
      if (context.mounted) Navigator.of(context).pop();
      if (r == 'autorisation' && context.mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(const SnackBar(content: Text('Autorisez Kino à installer des applis (écran ouvert), puis revenez et relancez la mise à jour.')));
        _dejaProposee = null; // reproposée à la prochaine vérification
      }
      return;
    }
    // Windows : installateur téléchargé dans le dossier temporaire, lancé en silencieux ;
    // il remplace Kino et le rouvre tout seul.
    final rep = await http.Client().send(http.Request('GET', Uri.parse(url)));
    if (rep.statusCode != 200) throw 'le serveur répond ${rep.statusCode}';
    final total = rep.contentLength ?? 0;
    final fichier = File('${Directory.systemTemp.path}${Platform.pathSeparator}Kino-maj-$version.exe');
    final sortie = fichier.openWrite();
    var recu = 0;
    await for (final morceau in rep.stream) {
      sortie.add(morceau);
      recu += morceau.length;
      if (total > 0) avance.value = recu / total;
    }
    await sortie.close();
    message.value = 'Installation… Kino va se rouvrir tout seul.';
    avance.value = null;
    await Process.start(fichier.path, ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/CLOSEAPPLICATIONS'], mode: ProcessStartMode.detached);
    await Future.delayed(const Duration(milliseconds: 600));
    exit(0);
  } catch (e) {
    if (context.mounted) {
      Navigator.of(context).pop();
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Mise à jour impossible : $e')));
    }
  }
}
