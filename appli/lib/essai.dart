// Porte d'essai (pour les vérifications automatiques) : la variable KINO_ESSAI ouvre
// directement un écran au lancement, ex. KINO_ESSAI="serveur=http://localhost:8097;profil=1;film=12".
// Sans cette variable, l'appli se comporte normalement.

import 'dart:io';

final Map<String, String> essai = {
  for (final morceau in (Platform.environment['KINO_ESSAI'] ?? '').split(';'))
    if (morceau.contains('=')) morceau.substring(0, morceau.indexOf('=')): morceau.substring(morceau.indexOf('=') + 1),
};

int? essaiNombre(String cle) => int.tryParse(essai[cle] ?? '');
