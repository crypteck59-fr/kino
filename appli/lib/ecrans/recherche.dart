// Recherche dans les titres des films et des séries ; en dessous, ce qui n'est pas sur le NAS
// (TMDB), à demander par Jellyseerr.

import 'dart:async';

import 'package:flutter/material.dart';

import '../api.dart';
import '../demandes.dart';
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
  final _champ = FocusNode();

  @override
  void initState() {
    super.initState();
    // Ouverte par le bouton en haut à droite : le curseur va dans le champ (sinon il partirait dans la barre de gauche).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _champ.requestFocus();
    });
  }
  Timer? _attente;
  Map<String, dynamic>? _resultats;
  List<Map<String, dynamic>> _ailleursFilms = [];
  List<Map<String, dynamic>> _ailleursSeries = [];

  /// Titres trouvés sur TMDB qui ne sont pas sur le NAS (seulement si Jellyseerr est branché).
  Future<void> _chercherAilleurs(String q) async {
    if (!Demandes.i.actif) return;
    Future<List<Map<String, dynamic>>> chercher(String genre) async {
      try {
        final l = await Api.i.get('/api/tmdb/recherche', {'genre': genre, 'q': q, 'affiches': 'grandes'}) as List;
        return l.cast<Map<String, dynamic>>().where((e) => e['present_id'] == null).take(10).toList();
      } catch (_) {
        return [];
      }
    }

    final r = await Future.wait([chercher('film'), chercher('serie')]);
    if (!mounted || _texte.text != q) return;
    setState(() {
      _ailleursFilms = r[0];
      _ailleursSeries = r[1];
    });
    Demandes.i.charger([
      for (final f in r[0]) ('film', (f['tmdb_id'] as num).toInt()),
      for (final f in r[1]) ('serie', (f['tmdb_id'] as num).toInt()),
    ]);
  }

  Widget _ailleurs(String titre, String genre, List<Map<String, dynamic>> l) => ValueListenableBuilder(
        valueListenable: Demandes.i.etats,
        builder: (context, _, __) => Rangee(titre: titre, enfants: [
          for (final e in l)
            Affiche(
              titre: e['titre'],
              sousTitre: (e['annee'] ?? 0) > 0 ? '${e['annee']}' : '',
              image: e['affiche'],
              grise: true,
              texteGrise: Demandes.texte(Demandes.i.etat(genre, (e['tmdb_id'] as num).toInt())) ?? 'Pas sur le NAS',
              onTap: () => Demandes.i.proposer(context,
                  genre: genre, tmdb: (e['tmdb_id'] as num).toInt(), titre: e['titre'], annee: e['annee'] as int?),
            ),
        ]),
      );

  void _changer(String q) {
    _attente?.cancel();
    _attente = Timer(const Duration(milliseconds: 250), () async {
      if (q.trim().length < 2) {
        setState(() {
          _resultats = null;
          _ailleursFilms = [];
          _ailleursSeries = [];
        });
        return;
      }
      try {
        final r = await Api.i.get('/api/recherche', {'q': q}) as Map<String, dynamic>;
        if (mounted && _texte.text == q) setState(() => _resultats = r);
        _chercherAilleurs(q);
      } catch (_) {}
    });
  }

  @override
  void dispose() {
    _champ.dispose();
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
          focusNode: _champ,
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
      if (_ailleursFilms.isNotEmpty) _ailleurs('Films pas sur le NAS', 'film', _ailleursFilms),
      if (_ailleursSeries.isNotEmpty) _ailleurs('Séries pas sur le NAS', 'serie', _ailleursSeries),
    ]);
  }
}
