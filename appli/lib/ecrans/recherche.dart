// Recherche dans les titres des films et des séries.

import 'dart:async';

import 'package:flutter/material.dart';

import '../api.dart';
import '../theme.dart';
import '../widgets.dart';
import 'coquille.dart';
import 'fiche_film.dart';
import 'fiche_serie.dart';

class EcranRecherche extends StatefulWidget {
  const EcranRecherche({super.key});
  @override
  State<EcranRecherche> createState() => _EcranRechercheState();
}

class _EcranRechercheState extends State<EcranRecherche> {
  final _texte = TextEditingController();
  Timer? _attente;
  Map<String, dynamic>? _resultats;

  void _changer(String q) {
    _attente?.cancel();
    _attente = Timer(const Duration(milliseconds: 250), () async {
      if (q.trim().length < 2) {
        setState(() => _resultats = null);
        return;
      }
      try {
        final r = await Api.i.get('/api/recherche', {'q': q}) as Map<String, dynamic>;
        if (mounted && _texte.text == q) setState(() => _resultats = r);
      } catch (_) {}
    });
  }

  @override
  void dispose() {
    _attente?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final films = (_resultats?['films'] as List?)?.cast<Map<String, dynamic>>() ?? [];
    final series = (_resultats?['series'] as List?)?.cast<Map<String, dynamic>>() ?? [];
    return ListView(padding: const EdgeInsets.only(bottom: 40), children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(40, 34, 40, 0),
        child: TextField(
          controller: _texte,
          autofocus: true,
          style: const TextStyle(fontSize: 22),
          decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Un film, une série…'),
          onChanged: _changer,
        ),
      ),
      if (_resultats != null && films.isEmpty && series.isEmpty)
        const Padding(
          padding: EdgeInsets.all(60),
          child: Center(child: Text('Rien trouvé sur le NAS.', style: TextStyle(color: Couleurs.texteDoux))),
        ),
      Rangee(titre: 'Films', enfants: [
        for (final f in films)
          Affiche(
            titre: f['titre'],
            sousTitre: '${f['annee'] ?? ''}',
            image: f['affiche'],
            badges: f['badges'],
            vu: f['vu'] == true,
            onTap: () => ouvrir(context, FicheFilm(id: f['id'])),
          ),
      ]),
      Rangee(titre: 'Séries', enfants: [
        for (final s in series)
          Affiche(
            titre: s['titre'],
            sousTitre: '${s['saisons']} saison${s['saisons'] > 1 ? 's' : ''}',
            image: s['affiche'],
            onTap: () => ouvrir(context, FicheSerie(id: s['id'])),
          ),
      ]),
    ]);
  }
}
