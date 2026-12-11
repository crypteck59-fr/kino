// Trouver les serveurs Kino de la maison sans taper d'adresse : on envoie « KINO? » en diffusion (UDP, port 8097)
// et chaque serveur répond par son nom et son port (voir serveur/decouverte.go).

import 'dart:async';
import 'dart:convert';
import 'dart:io';

class ServeurTrouve {
  final String nom, adresse, version;
  final bool cle, assistant;
  const ServeurTrouve({required this.nom, required this.adresse, required this.version, required this.cle, required this.assistant});
}

const portDecouverte = 8097;

/// Cherche pendant [duree] ; un même serveur vu par plusieurs cartes réseau n'apparaît qu'une fois
/// (on garde l'adresse de la maison, 192.168… de préférence).
Future<List<ServeurTrouve>> chercherServeurs({Duration duree = const Duration(milliseconds: 2500)}) async {
  final RawDatagramSocket s;
  try {
    s = await RawDatagramSocket.bind(InternetAddress.anyIPv4, 0);
  } catch (_) {
    return [];
  }
  s.broadcastEnabled = true;
  final trouves = <String, ServeurTrouve>{};
  s.listen((e) {
    if (e != RawSocketEvent.read) return;
    final d = s.receive();
    if (d == null) return;
    try {
      final j = jsonDecode(utf8.decode(d.data)) as Map<String, dynamic>;
      if (j['kino'] != 1) return;
      final nom = (j['nom'] ?? 'Kino').toString(), port = (j['port'] ?? '8097').toString();
      final cleNom = '$nom|$port';
      final adresse = 'http://${d.address.address}:$port';
      final deja = trouves[cleNom];
      if (deja != null && deja.adresse.contains('//192.168.')) return;
      trouves[cleNom] = ServeurTrouve(nom: nom, adresse: adresse, version: (j['version'] ?? '').toString(),
          cle: j['cle'] == true, assistant: j['assistant'] == true);
    } catch (_) {}
  });
  // La diffusion générale, plus celle de chaque réseau de l'appareil (certaines box ignorent la première).
  final cibles = <String>{'255.255.255.255'};
  try {
    for (final i in await NetworkInterface.list(type: InternetAddressType.IPv4)) {
      for (final a in i.addresses) {
        final p = a.address.split('.');
        if (p.length == 4 && !a.isLoopback) cibles.add('${p[0]}.${p[1]}.${p[2]}.255');
      }
    }
  } catch (_) {}
  final message = utf8.encode('KINO?');
  final fin = DateTime.now().add(duree);
  for (var essai = 0; essai < 3 && DateTime.now().isBefore(fin); essai++) {
    for (final c in cibles) {
      try {
        s.send(message, InternetAddress(c), portDecouverte);
      } catch (_) {}
    }
    await Future.delayed(const Duration(milliseconds: 500));
  }
  final reste = fin.difference(DateTime.now());
  if (!reste.isNegative) await Future.delayed(reste);
  s.close();
  final l = trouves.values.toList()..sort((a, b) => a.nom.toLowerCase().compareTo(b.nom.toLowerCase()));
  return l;
}
