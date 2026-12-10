// Cadre principal : barre latérale (Accueil, Films, Séries, Sagas, Recherche) + contenu.

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'accueil.dart';
import 'bibliotheque.dart';
import 'profils.dart';
import 'recherche.dart';

class Coquille extends StatefulWidget {
  const Coquille({super.key});
  @override
  State<Coquille> createState() => _CoquilleState();
}

class _CoquilleState extends State<Coquille> {
  int _page = 0;
  // Change à chaque retour sur une page, pour la recharger (progression à jour après une lecture).
  int _version = 0;

  static const _entrees = [
    (Icons.home_rounded, 'Accueil'),
    (Icons.movie_rounded, 'Films'),
    (Icons.live_tv_rounded, 'Séries'),
    (Icons.collections_bookmark_rounded, 'Sagas'),
    (Icons.search_rounded, 'Recherche'),
  ];

  Widget _contenu() {
    final k = ValueKey('$_page-$_version');
    switch (_page) {
      case 1:
        return GrilleFilms(key: k);
      case 2:
        return GrilleSeries(key: k);
      case 3:
        return GrilleSagas(key: k);
      case 4:
        return EcranRecherche(key: k);
      default:
        return EcranAccueil(key: k);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = Api.i.profil!;
    return Scaffold(
      body: Row(children: [
        Container(
          width: 92,
          color: Couleurs.surface,
          child: Column(children: [
            const SizedBox(height: 26),
            const Icon(Icons.movie_filter_rounded, color: Couleurs.ambre, size: 34),
            const SizedBox(height: 30),
            for (final (i, e) in _entrees.indexed) _BoutonNav(
              icone: e.$1,
              texte: e.$2,
              actif: _page == i,
              onTap: () => setState(() {
                _page = i;
                _version++;
              }),
            ),
            const Spacer(),
            Tooltip(
              message: 'Changer de profil',
              child: Carte(
                rayon: 12,
                onTap: () async {
                  await Api.i.choisirProfil(null);
                  if (!context.mounted) return;
                  Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => const EcranProfils()));
                },
                child: AvatarProfil(nom: p.nom, avatar: p.avatar, taille: 46),
              ),
            ),
            const SizedBox(height: 22),
          ]),
        ),
        Expanded(child: _contenu()),
      ]),
    );
  }
}

class _BoutonNav extends StatelessWidget {
  final IconData icone;
  final String texte;
  final bool actif;
  final VoidCallback onTap;
  const _BoutonNav({required this.icone, required this.texte, required this.actif, required this.onTap});

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Material(
          color: actif ? Couleurs.ambre.withValues(alpha: 0.14) : Colors.transparent,
          borderRadius: BorderRadius.circular(12),
          child: InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: onTap,
            child: SizedBox(
              width: 76,
              height: 64,
              child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
                Icon(icone, color: actif ? Couleurs.ambre : Couleurs.texteDoux, size: 26),
                const SizedBox(height: 4),
                Text(texte, style: TextStyle(fontSize: 11.5, color: actif ? Couleurs.ambre : Couleurs.texteDoux)),
              ]),
            ),
          ),
        ),
      );
}

/// Ouvre une page par-dessus (fiche, lecteur) ; au retour, rafraîchit l'écran appelant.
Future<void> ouvrir(BuildContext context, Widget page, [VoidCallback? auRetour]) async {
  await Navigator.of(context).push(PageRouteBuilder(
    pageBuilder: (_, __, ___) => page,
    transitionDuration: const Duration(milliseconds: 220),
    transitionsBuilder: (_, a, __, enfant) => FadeTransition(opacity: a, child: enfant),
  ));
  auRetour?.call();
}
