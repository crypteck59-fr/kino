// « Distribution » : les acteurs d'un film ou d'une série, avec leur rôle (d'après TMDB).

import 'package:flutter/material.dart';

import 'api.dart';
import 'theme.dart';
import 'widgets.dart';

class Distribution extends StatefulWidget {
  final String genre; // film | serie
  final int id;
  const Distribution({super.key, required this.genre, required this.id});

  @override
  State<Distribution> createState() => _DistributionState();
}

class _DistributionState extends State<Distribution> {
  List<Map<String, dynamic>> _acteurs = const [];

  @override
  void initState() {
    super.initState();
    _charger();
  }

  Future<void> _charger() async {
    try {
      final l = await Api.i.get('/api/${widget.genre == 'film' ? 'films' : 'series'}/${widget.id}/acteurs') as List;
      if (mounted) setState(() => _acteurs = l.cast<Map<String, dynamic>>());
    } catch (_) {
      // pas de distribution (TMDB injoignable, fiche non identifiée) : la section reste cachée
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_acteurs.isEmpty) return const SizedBox.shrink();
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      const Padding(
        padding: EdgeInsets.fromLTRB(26, 26, 26, 4),
        child: Text('Distribution', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800)),
      ),
      SizedBox(
        height: 228,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(26, 10, 26, 10),
          itemCount: _acteurs.length,
          separatorBuilder: (_, __) => const SizedBox(width: 18),
          itemBuilder: (_, i) => _Acteur(a: _acteurs[i]),
        ),
      ),
    ]);
  }
}

class _Acteur extends StatefulWidget {
  final Map<String, dynamic> a;
  const _Acteur({required this.a});

  @override
  State<_Acteur> createState() => _ActeurState();
}

class _ActeurState extends State<_Acteur> {
  bool _focus = false; // la télécommande peut parcourir la rangée

  @override
  Widget build(BuildContext context) {
    final a = widget.a;
    final ep = (a['episodes'] ?? 0) as int;
    final role = '${a['role'] ?? ''}';
    return Focus(
      onFocusChange: (v) {
        setState(() => _focus = v);
        if (v) Scrollable.ensureVisible(context, alignment: 0.5, duration: const Duration(milliseconds: 200));
      },
      child: Semantics(
        label: '${a['nom']}${role.isNotEmpty ? ', rôle : $role' : ''}',
        child: SizedBox(
          width: 118,
          child: Column(children: [
            AnimatedContainer(
              duration: const Duration(milliseconds: 150),
              width: 112,
              height: 112,
              padding: const EdgeInsets.all(3),
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                border: Border.all(color: _focus ? Couleurs.ambre : Colors.white.withValues(alpha: 0.14), width: _focus ? 3 : 1),
              ),
              child: ClipOval(
                child: ImageReseau(
                  a['photo'],
                  alignement: const Alignment(0, -0.4),
                  secours: Container(
                    color: Couleurs.surfaceHaute,
                    alignment: Alignment.center,
                    child: const Icon(Icons.person_rounded, size: 52, color: Couleurs.texteFaible),
                  ),
                ),
              ),
            ),
            const SizedBox(height: 8),
            Text('${a['nom']}',
                maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13.5)),
            if (role.isNotEmpty)
              Text(role,
                  maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: Couleurs.texteDoux, fontSize: 12.5)),
            if (ep > 0)
              Text('$ep épisode${ep > 1 ? 's' : ''}', style: const TextStyle(color: Couleurs.texteFaible, fontSize: 11.5)),
          ]),
        ),
      ),
    );
  }
}
