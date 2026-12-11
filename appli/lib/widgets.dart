import 'dart:io';
// Briques d'écran partagées : affiches, rangées, badges, chargement.

import 'dart:ui' as ui;

import 'package:flutter/material.dart';

import 'api.dart';
import 'theme.dart';

/// Image du serveur, avec un fond neutre pendant le chargement ou en cas d'absence.
class ImageReseau extends StatelessWidget {
  final dynamic chemin;
  final BoxFit fit;
  final Widget? secours;
  final Alignment alignement;
  final int? decodage; // largeur de décodage imposée (ex. 32 px : agrandie, l'image paraît floue)
  const ImageReseau(this.chemin, {super.key, this.fit = BoxFit.cover, this.secours, this.alignement = Alignment.center, this.decodage});

  @override
  Widget build(BuildContext context) {
    final url = Api.i.image(chemin);
    final repli = secours ?? Container(color: Couleurs.surfaceHaute);
    if (url.isEmpty) return repli;
    // Image décodée à la taille où elle est affichée (les fonds en très grande taille ne pèsent
    // pas plus que nécessaire en mémoire, surtout sur la télé).
    if (decodage != null) return _image(url, repli, decodage);
    return LayoutBuilder(builder: (context, c) {
      final dpr = MediaQuery.devicePixelRatioOf(context);
      final l = c.maxWidth.isFinite ? (c.maxWidth * dpr).round() : null;
      return _image(url, repli, l);
    });
  }

  Widget _image(String url, Widget repli, int? largeur) {
    return Image.network(
      url,
      fit: fit,
      alignment: alignement,
      cacheWidth: largeur != null && largeur > 0 ? largeur : null,
      gaplessPlayback: true,
      filterQuality: decodage != null ? FilterQuality.medium : FilterQuality.low,
      errorBuilder: (_, __, ___) => repli,
      frameBuilder: (_, enfant, image, synchrone) => synchrone
          ? enfant
          : AnimatedOpacity(
              opacity: image == null ? 0 : 1,
              duration: const Duration(milliseconds: 250),
              child: enfant,
            ),
    );
  }
}

/// Petites étiquettes « 4K · Dolby Vision · Atmos ».
class Badges extends StatelessWidget {
  final Map<String, dynamic>? badges;
  final bool petit;
  const Badges(this.badges, {super.key, this.petit = false});

  @override
  Widget build(BuildContext context) {
    final b = badges ?? const {};
    final l = [b['resolution'], b['hdr'], b['son']].whereType<String>().where((s) => s.isNotEmpty).toList();
    if (l.isEmpty) return const SizedBox.shrink();
    return Wrap(
      spacing: 6,
      runSpacing: 4,
      children: [
        for (final t in l)
          Container(
            padding: EdgeInsets.symmetric(horizontal: petit ? 5 : 8, vertical: petit ? 1 : 3),
            decoration: BoxDecoration(
              color: t == 'Dolby Vision' || t == 'Atmos' ? Couleurs.ambre.withValues(alpha: 0.18) : Colors.black54,
              border: Border.all(color: t == 'Dolby Vision' || t == 'Atmos' ? Couleurs.ambre : Couleurs.ligne),
              borderRadius: BorderRadius.circular(4),
            ),
            child: Text(t,
                style: TextStyle(
                    fontSize: petit ? 10 : 12,
                    fontWeight: FontWeight.w700,
                    color: t == 'Dolby Vision' || t == 'Atmos' ? Couleurs.ambre : Couleurs.texte)),
          ),
      ],
    );
  }
}

/// Carte cliquable avec un léger zoom et un cadre ambré au survol ou au focus.
class Carte extends StatefulWidget {
  final Widget child;
  final VoidCallback? onTap;
  final double rayon;
  final bool autofocus;
  final VoidCallback? onActif; // survol ou focus (le fond prend les couleurs de ce film)
  const Carte({super.key, required this.child, this.onTap, this.rayon = 10, this.autofocus = false, this.onActif});

  @override
  State<Carte> createState() => _CarteState();
}

class _CarteState extends State<Carte> {
  bool actif = false;

  @override
  Widget build(BuildContext context) {
    final reduit = MediaQuery.of(context).disableAnimations;
    return FocusableActionDetector(
      autofocus: widget.autofocus,
      mouseCursor: widget.onTap == null ? MouseCursor.defer : SystemMouseCursors.click,
      onShowHoverHighlight: (v) {
        setState(() => actif = v);
        if (v) widget.onActif?.call();
      },
      onShowFocusHighlight: (v) {
        setState(() => actif = v);
        if (v) widget.onActif?.call();
        if (v) Scrollable.ensureVisible(context, alignment: 0.5, duration: const Duration(milliseconds: 200));
      },
      actions: {
        ActivateIntent: CallbackAction<ActivateIntent>(onInvoke: (_) {
          widget.onTap?.call();
          return null;
        }),
      },
      child: GestureDetector(
        onTap: widget.onTap,
        child: AnimatedScale(
          scale: actif && !reduit ? 1.04 : 1,
          duration: const Duration(milliseconds: 160),
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(widget.rayon + 3),
              border: Border.all(color: actif ? Couleurs.ambre : Colors.transparent, width: 3),
              boxShadow: actif ? [BoxShadow(color: Couleurs.ambre.withValues(alpha: 0.25), blurRadius: 18)] : null,
            ),
            child: ClipRRect(borderRadius: BorderRadius.circular(widget.rayon), child: widget.child),
          ),
        ),
      ),
    );
  }
}

/// Barre d'avancement fine en bas d'une affiche.
class BarreAvance extends StatelessWidget {
  final double avance;
  const BarreAvance(this.avance, {super.key});
  @override
  Widget build(BuildContext context) => LinearProgressIndicator(
        value: avance.clamp(0, 1),
        minHeight: 4,
        backgroundColor: Colors.black54,
        color: Couleurs.ambre,
      );
}

/// Affiche verticale d'un film, d'une série ou d'une saga, dans une carte en verre.
class Affiche extends StatelessWidget {
  final String titre;
  final String? sousTitre;
  final dynamic image;
  final dynamic fond; // grande image du film : devient le fond quand la carte est survolée
  final Map<String, dynamic>? badges;
  final bool vu;
  final double avance;
  final bool grise; // film d'une saga absent du NAS
  final VoidCallback? onTap;
  final double largeur;
  final String? pastille; // ex. « 3 à voir »
  final String texteGrise; // affiché sur une carte grisée

  const Affiche({
    super.key,
    required this.titre,
    this.sousTitre,
    this.image,
    this.fond,
    this.badges,
    this.vu = false,
    this.avance = 0,
    this.grise = false,
    this.onTap,
    this.largeur = 180,
    this.pastille,
    this.texteGrise = 'Pas sur le NAS',
  });

  @override
  Widget build(BuildContext context) {
    final visuel = ClipRRect(
      borderRadius: BorderRadius.circular(14),
      child: AspectRatio(
        aspectRatio: 2 / 3,
        child: Stack(fit: StackFit.expand, children: [
          ImageReseau(image, secours: _SansAffiche(titre)),
          if (badges != null) Positioned(left: 6, top: 6, right: 6, child: Badges(badges, petit: true)),
          if (vu)
            const Positioned(
              right: 6,
              bottom: 8,
              child: CircleAvatar(radius: 12, backgroundColor: Couleurs.ambre, child: Icon(Icons.check, size: 16, color: Colors.black)),
            ),
          if (pastille != null)
            Positioned(
              right: 6,
              bottom: 8,
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                decoration: BoxDecoration(color: Couleurs.ambre, borderRadius: BorderRadius.circular(20)),
                child: Text(pastille!, style: const TextStyle(color: Colors.black, fontSize: 11, fontWeight: FontWeight.w700)),
              ),
            ),
          if (avance > 0 && !vu) Positioned(left: 0, right: 0, bottom: 0, child: BarreAvance(avance)),
          if (grise) Container(color: Colors.black.withValues(alpha: 0.62)),
          if (grise)
            Center(
              child: Padding(
                padding: const EdgeInsets.all(8),
                child: Text(texteGrise, textAlign: TextAlign.center, style: const TextStyle(color: Couleurs.texteDoux, fontWeight: FontWeight.w600)),
              ),
            ),
        ]),
      ),
    );
    return SizedBox(
      width: largeur,
      child: Carte(
        rayon: 20,
        onTap: onTap,
        onActif: () {
          final f = fond ?? image;
          if (f != null && f != '') ambiance.value = f;
        },
        child: Container(
          padding: const EdgeInsets.all(8),
          decoration: BoxDecoration(
            color: Colors.white.withValues(alpha: 0.07),
            border: Border.all(color: Colors.white.withValues(alpha: 0.10)),
            borderRadius: BorderRadius.circular(20),
          ),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
            visuel,
            const SizedBox(height: 9),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 4),
              child: Text(titre,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontWeight: FontWeight.w700, color: grise ? Couleurs.texteFaible : Couleurs.texte)),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(4, 1, 4, 3),
              child: Text(sousTitre ?? '',
                  maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: Couleurs.texteDoux)),
            ),
          ]),
        ),
      ),
    );
  }
}

class _SansAffiche extends StatelessWidget {
  final String titre;
  const _SansAffiche(this.titre);
  @override
  Widget build(BuildContext context) => Container(
        decoration: const BoxDecoration(
          gradient: LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [Color(0xFF2A2D38), Color(0xFF15171D)]),
        ),
        padding: const EdgeInsets.all(12),
        alignment: Alignment.center,
        child: Text(titre,
            textAlign: TextAlign.center,
            maxLines: 5,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: Couleurs.texteDoux)),
      );
}

/// Rangée horizontale avec titre (accueil, sagas…).
class Rangee extends StatelessWidget {
  final String titre;
  final List<Widget> enfants;
  final double hauteur;
  const Rangee({super.key, required this.titre, required this.enfants, this.hauteur = 350});

  @override
  Widget build(BuildContext context) {
    if (enfants.isEmpty) return const SizedBox.shrink();
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(40, 26, 40, 12),
        child: Text(titre, style: const TextStyle(fontSize: 21, fontWeight: FontWeight.w700)),
      ),
      SizedBox(
        height: hauteur,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(horizontal: 37, vertical: 4),
          itemCount: enfants.length,
          separatorBuilder: (_, __) => const SizedBox(width: 18),
          itemBuilder: (_, i) => enfants[i],
        ),
      ),
    ]);
  }
}

/// Charge des données et gère attente / erreur / nouvel essai.
class Chargeur<T> extends StatefulWidget {
  final Future<T> Function() charger;
  final Widget Function(BuildContext, T, VoidCallback recharger) construire;
  const Chargeur({super.key, required this.charger, required this.construire});

  @override
  State<Chargeur<T>> createState() => _ChargeurState<T>();
}

class _ChargeurState<T> extends State<Chargeur<T>> {
  late Future<T> _avenir;

  @override
  void initState() {
    super.initState();
    _avenir = widget.charger();
  }

  void recharger() => setState(() => _avenir = widget.charger());

  @override
  Widget build(BuildContext context) => FutureBuilder<T>(
        future: _avenir,
        builder: (context, s) {
          if (s.hasError) return MessageErreur('${s.error}', onReessayer: recharger);
          if (!s.hasData) return const Center(child: CircularProgressIndicator());
          return widget.construire(context, s.data as T, recharger);
        },
      );
}

class MessageErreur extends StatelessWidget {
  final String message;
  final VoidCallback? onReessayer;
  const MessageErreur(this.message, {super.key, this.onReessayer});
  @override
  Widget build(BuildContext context) => Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Icon(Icons.cloud_off, size: 48, color: Couleurs.texteFaible),
          const SizedBox(height: 12),
          Text(message, textAlign: TextAlign.center, style: const TextStyle(color: Couleurs.texteDoux)),
          if (onReessayer != null) ...[
            const SizedBox(height: 16),
            OutlinedButton.icon(onPressed: onReessayer, icon: const Icon(Icons.refresh), label: const Text('Réessayer')),
          ],
        ]),
      );
}

/// Avatar rond d'un profil (initiale sur couleur, ou émoji choisi).
class AvatarProfil extends StatelessWidget {
  final String nom;
  final String avatar;
  final double taille;
  const AvatarProfil({super.key, required this.nom, this.avatar = '', this.taille = 120});
  @override
  Widget build(BuildContext context) {
    final initiale = nom.isEmpty ? '?' : nom.characters.first.toUpperCase();
    // Photo envoyée ou affiche de la bibliothèque.
    if (avatar.startsWith('/')) {
      return ClipRRect(
        borderRadius: BorderRadius.circular(taille * 0.22),
        child: Image.network(
          Api.i.image(avatar),
          width: taille,
          height: taille,
          fit: BoxFit.cover,
          cacheWidth: (taille * 2).round(),
          errorBuilder: (_, __, ___) => AvatarProfil(nom: nom, taille: taille),
        ),
      );
    }
    final texte = avatar.isNotEmpty ? avatar : initiale;
    return Container(
      width: taille,
      height: taille,
      alignment: Alignment.center,
      decoration: BoxDecoration(color: couleurAvatar(nom), borderRadius: BorderRadius.circular(taille * 0.22)),
      child: Text(texte, style: TextStyle(fontSize: taille * 0.45, fontWeight: FontWeight.w800, color: Colors.black87)),
    );
  }
}

// ---------- verre dépoli ----------

/// Image du film affichée en grand, très floutée, derrière toute l'appli.
final ambiance = ValueNotifier<dynamic>(null);

/// Une petite version de l'image suffit pour un fond flou (plus rapide).
String petiteImage(dynamic chemin) =>
    chemin == null ? '' : '$chemin'.replaceFirst(RegExp(r'/api/image/(w\d+|original)/'), '/api/image/w300/');

/// Mode léger : sur la télé (petit processeur graphique), aucun flou calculé en direct.
/// Les fonds flous viennent d'une image minuscule agrandie (aussi doux, presque gratuit).
final bool modeLeger = Platform.isAndroid;

/// Panneau en verre : flou de ce qui est derrière, voile blanc léger, fin liseré.
class Verre extends StatelessWidget {
  final Widget child;
  final double rayon;
  final EdgeInsetsGeometry? padding;
  final double opacite;
  final bool flou;
  const Verre({super.key, required this.child, this.rayon = 24, this.padding, this.opacite = 0.09, this.flou = true});

  @override
  Widget build(BuildContext context) {
    final interieur = Container(
      padding: padding,
      decoration: BoxDecoration(
        // mode léger (télé) : pas de flou en direct, un voile sombre plus couvrant à la place
        color: modeLeger && flou ? const Color(0xFF1C2029).withValues(alpha: 0.78) : Colors.white.withValues(alpha: opacite),
        border: Border.all(color: Colors.white.withValues(alpha: 0.14)),
        borderRadius: BorderRadius.circular(rayon),
      ),
      child: child,
    );
    return ClipRRect(
      borderRadius: BorderRadius.circular(rayon),
      child: flou && !modeLeger ? BackdropFilter(filter: ui.ImageFilter.blur(sigmaX: 28, sigmaY: 28), child: interieur) : interieur,
    );
  }
}

/// Fond flou aux couleurs d'un film (fondu quand il change).
class FondFlou extends StatelessWidget {
  final dynamic image;
  const FondFlou(this.image, {super.key});

  @override
  Widget build(BuildContext context) {
    final url = petiteImage(image);
    return Stack(fit: StackFit.expand, children: [
      const DecoratedBox(
        decoration: BoxDecoration(
          gradient: LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [Color(0xFF1A1E2A), Color(0xFF0B0C10)]),
        ),
      ),
      AnimatedSwitcher(
        duration: Duration(milliseconds: MediaQuery.of(context).disableAnimations ? 0 : 700),
        child: url.isEmpty
            ? const SizedBox.expand(key: ValueKey('vide'))
            : SizedBox.expand(
                key: ValueKey(url),
                child: modeLeger
                    ? ImageReseau(url, decodage: 24)
                    : ImageFiltered(
                        imageFilter: ui.ImageFilter.blur(sigmaX: 60, sigmaY: 60, tileMode: TileMode.decal),
                        child: Transform.scale(scale: 1.25, child: ImageReseau(url)),
                      ),
              ),
      ),
      Container(color: Colors.black.withValues(alpha: 0.42)),
    ]);
  }
}

/// Le fond flou qui suit le film survolé.
class FondAmbiance extends StatelessWidget {
  const FondAmbiance({super.key});
  @override
  Widget build(BuildContext context) =>
      ValueListenableBuilder(valueListenable: ambiance, builder: (_, v, __) => FondFlou(v));
}

/// Bouton rond en verre (retour…).
class BoutonVerre extends StatelessWidget {
  final IconData icone;
  final String infobulle;
  final VoidCallback onPressed;
  const BoutonVerre({super.key, required this.icone, required this.infobulle, required this.onPressed});
  @override
  Widget build(BuildContext context) => Verre(
        rayon: 30,
        child: IconButton(tooltip: infobulle, onPressed: onPressed, icon: Icon(icone, color: Colors.white)),
      );
}

/// Hauteur du grand bandeau d'une fiche : suit la largeur de la fenêtre (une image de fond
/// est en 16/9 : trop basse, on n'en voit qu'une bande), sans dépasser 70 % de la hauteur.
double hauteurBandeau(BuildContext context) {
  final t = MediaQuery.sizeOf(context);
  // 0.45 × largeur : l'image en 16/9 occupe ~80 % du bandeau, le reste accueille le titre.
  return (t.width * 0.45).clamp(480.0, t.height * 0.72 < 480 ? 480.0 : t.height * 0.72);
}

/// Image de fond d'un bandeau, montrée EN ENTIER : calée à droite, son bord gauche fondu dans
/// une version floue d'elle-même qui remplit le reste (là où se posent le titre et les boutons).
class FondEntier extends StatelessWidget {
  final dynamic chemin;
  const FondEntier(this.chemin, {super.key});

  @override
  Widget build(BuildContext context) {
    final petite = petiteImage(chemin);
    return Stack(fit: StackFit.expand, children: [
      Container(color: Couleurs.surfaceHaute),
      if (petite.isNotEmpty && modeLeger) ImageReseau(petite, decodage: 32),
      if (petite.isNotEmpty && !modeLeger)
        ImageFiltered(
          imageFilter: ui.ImageFilter.blur(sigmaX: 40, sigmaY: 40, tileMode: TileMode.clamp),
          child: Transform.scale(scale: 1.2, child: ImageReseau(petite)),
        ),
      Container(color: Colors.black.withValues(alpha: 0.30)),
      // L'image entière (les fonds TMDB sont en 16/9), collée à droite, aussi grande que le bandeau
      // le permet ; seul son bord gauche se fond dans le flou, sous le titre et les boutons.
      Align(
        alignment: Alignment.centerRight,
        child: AspectRatio(
          aspectRatio: 16 / 9,
          child: ShaderMask(
            blendMode: BlendMode.dstIn,
            shaderCallback: (r) => const LinearGradient(
              colors: [Colors.transparent, Colors.white],
              stops: [0.0, 0.30],
            ).createShader(r),
            child: ImageReseau(chemin, secours: const SizedBox.shrink()),
          ),
        ),
      ),
    ]);
  }
}

/// « fin à 23 h 14 » : l'heure à laquelle le film se termine si on le lance (ou reprend) maintenant.
String heureFin(double secondesRestantes) {
  final fin = DateTime.now().add(Duration(seconds: secondesRestantes.round()));
  return 'fin à ${fin.hour} h ${fin.minute.toString().padLeft(2, '0')}';
}
