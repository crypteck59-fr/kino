// Le lecteur (mpv par media_kit). Lecture directe sur le NAS quand c'est possible
// (partage réseau, ISO Blu-ray compris), sinon par le serveur. Reprise, pistes, épisode suivant.

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../api.dart';
import '../essai.dart';
import '../sous_titres.dart';
import '../tele.dart';
import '../theme.dart';
import '../widgets.dart' show heureFin;

/// smb://192.168.1.23/DD Média/Films/x.mkv → \\192.168.1.23\DD Média\Films\x.mkv (Windows)
String? smbVersLocal(String partage) {
  if (!partage.startsWith('smb://')) return null;
  final reste = partage.substring(6);
  if (Platform.isWindows) return r'\\' + reste.replaceAll('/', r'\');
  if (Platform.isLinux) {
    // Partage ouvert dans le gestionnaire de fichiers (GVFS) : /run/user/<uid>/gvfs/smb-share:server=…,share=…/chemin
    final morceaux = reste.split('/');
    if (morceaux.length < 3) return null;
    final uid = Platform.environment['UID'] ?? '1000';
    final dossier = 'smb-share:server=${morceaux[0]},share=${morceaux[1].toLowerCase()}';
    return '/run/user/$uid/gvfs/$dossier/${morceaux.sublist(2).join('/')}';
  }
  return null;
}

class EcranLecteur extends StatefulWidget {
  final int fichierId;
  final bool depuisDebut;
  const EcranLecteur({super.key, required this.fichierId, this.depuisDebut = false});
  @override
  // Sur la télé (Android), la lecture passe par le lecteur natif Media3.
  State<EcranLecteur> createState() => Platform.isAndroid ? _EcranLecteurTele() : _EcranLecteurState();
}

class _EcranLecteurState extends State<EcranLecteur> {
  late final Player _player = Player(
    // libass : mpv dessine lui-même tous les sous-titres (texte, ASS et images PGS des Blu-ray).
    configuration: const PlayerConfiguration(title: 'Kino', bufferSize: 128 * 1024 * 1024, libass: true),
  );
  late final VideoController _video = VideoController(_player);
  final List<StreamSubscription> _abonnements = [];
  Timer? _minuterie;
  Timer? _decompte;

  Map<String, dynamic>? _info;
  String? _erreur;
  String _titre = '';
  String _sousTitre = '';
  String _mode = ''; // « Lecture directe », « Blu-ray », « Par le serveur »…
  bool _pistesChoisies = false;
  int? _suivant;
  int? _precedent;
  int _secondesAvantSuivant = 0;
  Map<String, dynamic>? _intro; // {debut, fin, source} : générique de l'épisode
  bool _boutonIntro = false; // « Passer le générique » affiché
  bool _fini = false;
  bool _pleinEcran = false;
  bool _pret = false; // titre et source connus : la barre peut être dessinée
  bool _imageVue = false; // première image du film affichée : l'écran de chargement s'efface

  /// Plein écran de la fenêtre, en restant sur cette page : le plein écran de media_kit ouvre
  /// une autre page où nos boutons (langue, sous-titres, titre, épisode suivant) disparaissent.
  Future<void> _basculerPleinEcran([bool? voulu]) async {
    if (Platform.isIOS) return; // iPad : l'appli est déjà en plein écran
    final cible = voulu ?? !_pleinEcran;
    if (cible == _pleinEcran) return;
    try {
      await const MethodChannel('com.alexmercerind/media_kit_video').invokeMethod(cible ? 'Utils.EnterNativeFullscreen' : 'Utils.ExitNativeFullscreen');
      if (mounted) setState(() => _pleinEcran = cible);
    } catch (e) {
      debugPrint('plein écran : $e');
    }
  }

  @override
  void initState() {
    super.initState();
    _abonnements.add(
      _player.stream.position.listen((p) {
        final i = _intro;
        final t = p.inMilliseconds / 1000;
        final dedans = i != null && t >= (i['debut'] as num) && t < (i['fin'] as num) - 2;
        if (dedans != _boutonIntro && mounted) setState(() => _boutonIntro = dedans);
      }),
    );
    // iPad : film en vrai plein écran (l'heure et la batterie se cachent, comme dans l'app TV d'Apple).
    if (Platform.isIOS) SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    _demarrer();
  }

  Future<void> _demarrer() async {
    try {
      final info = await Api.i.get('/api/fichiers/${widget.fichierId}') as Map<String, dynamic>;
      final v = info['version'] as Map<String, dynamic>;
      _info = info;
      _suivant = info['suivant'] as int?;
      _intro = info['intro'] as Map<String, dynamic>?;
      if (info['serie'] != null) {
        final s = info['serie'] as Map<String, dynamic>;
        _titre = s['titre'];
        _sousTitre =
            'S${deuxChiffres(v['saison'] ?? 0)}E${deuxChiffres(v['episode'] ?? 0)}'
            '${(s['titre_episode'] ?? '') != '' ? ' · ${s['titre_episode']}' : ''}';
        _precedent = await episodePrecedent(s['id'] as int?, widget.fichierId); // avant _pret : la barre garde son premier dessin
      } else {
        _titre = info['film']?['titre'] ?? v['nom'];
      }
      final prog = v['progression'] as Map<String, dynamic>?;
      final reprise = widget.depuisDebut || prog == null || prog['vu'] == true ? 0.0 : (prog['position'] as num).toDouble();
      final source = await _source(v);
      setState(() => _pret = true);

      _abonnements.add(_player.stream.tracks.listen((_) => _choisirPistes()));
      _abonnements.add(
        _player.stream.width.listen((l) {
          // (essais : « chargement=1 » garde l'écran de chargement pour le voir)
          if ((l ?? 0) > 0 && !_imageVue && mounted && essai['chargement'] != '1') setState(() => _imageVue = true);
        }),
      );
      _abonnements.add(
        _player.stream.completed.listen((fini) {
          if (fini) _finDuFilm();
        }),
      );
      _abonnements.add(_player.stream.error.listen((e) => debugPrint('mpv : $e')));

      await _player.open(Media(source, start: reprise > 5 ? Duration(milliseconds: (reprise * 1000).round()) : null));
      _ajouterExternes((info['sous_titres_externes'] as List? ?? const []).cast<Map<String, dynamic>>());
      _minuterie = Timer.periodic(const Duration(seconds: 15), (_) => _sauver());
      if (essai['pleinecran'] == '1') {
        Future.delayed(const Duration(seconds: 4), () {
          if (mounted) _basculerPleinEcran(true);
        });
      }
    } catch (e) {
      setState(() => _erreur = '$e');
    }
  }

  /// Où lire le fichier : directement sur le partage du NAS, ou par le serveur.
  Future<String> _source(Map<String, dynamic> v) async {
    final natif = _player.platform as NativePlayer;
    String? local;
    final partage = v['partage'] as String?;
    if (partage != null) {
      final chemin = smbVersLocal(partage);
      if (chemin != null && await File(chemin).exists()) local = chemin;
    }
    if (v['iso'] == true) {
      if (local != null) {
        final protocoles = await natif.getProperty('protocol-list');
        if (protocoles.split(',').contains('bd')) {
          // L'ISO est lu comme un disque : film principal, chapitres, toutes les pistes.
          await natif.setProperty('bluray-device', local);
          _mode = 'Blu-ray · lecture directe';
          return 'bd://';
        }
      }
      _mode = 'Blu-ray · par le serveur';
      return Api.i.flux('/api/fichiers/${widget.fichierId}/remux');
    }
    if (local != null) {
      _mode = 'Lecture directe';
      return local;
    }
    _mode = 'Par le serveur';
    return Api.i.flux(v['flux']);
  }

  /// Pistes par défaut : audio en français s'il existe ; sous-titres forcés en VF,
  /// sous-titres français complets en VO.
  /// Sous-titres en plus (ajoutés depuis Kino, ou posés à côté de la vidéo) : ajoutés au lecteur sans les afficher,
  /// puis le choix automatique repasse (des sous-titres français ajoutés servent pour un film en VO).
  final _externesCharges = <String>{};
  Future<void> _ajouterExternes(List<Map<String, dynamic>> l, {bool afficherLeDernier = false}) async {
    if (l.isEmpty) return;
    // mpv n'accepte des sous-titres qu'une fois la vidéo chargée
    if (_player.state.duration == Duration.zero) {
      await _player.stream.duration.firstWhere((d) => d > Duration.zero).timeout(const Duration(seconds: 30), onTimeout: () => Duration.zero);
    }
    if (!mounted) return;
    final natif = _player.platform as NativePlayer;
    var ajoute = false;
    for (final s in l) {
      if (!_externesCharges.add('${s['id']}')) continue;
      final dernier = afficherLeDernier && identical(s, l.last);
      try {
        await natif.command(['sub-add', Api.i.flux(s['url'] as String), dernier ? 'select' : 'auto', '${s['nom']}', '${s['langue'] ?? ''}']);
        ajoute = true;
      } catch (e) {
        debugPrint('sous-titres $e');
      }
    }
    if (ajoute && !afficherLeDernier && _player.state.position < const Duration(seconds: 30)) {
      _pistesChoisies = false; // le choix repasse quand le lecteur aura listé les nouvelles pistes
      Future.delayed(const Duration(seconds: 2), () {
        if (mounted) _choisirPistes();
      });
    }
  }

  /// 📺 : la télé reprend où on en est, et l'ordinateur s'arrête.
  Future<void> _continuerSurTele() async {
    final enLecture = _player.state.playing;
    await _player.pause();
    await _sauver();
    if (!mounted) return;
    final parti = await lancerSurTele(context, fichierId: widget.fichierId, titre: _titre);
    if (!mounted) return;
    if (parti) {
      _quitterApresTele();
    } else if (enLecture) {
      await _player.play();
    }
  }

  void _quitterApresTele() {
    _fini = true; // la position est déjà enregistrée : on ne la réécrit pas en sortant
    Navigator.of(context).maybePop();
  }

  Future<void> _ajouterSousTitres() async {
    final enLecture = _player.state.playing;
    if (enLecture) await _player.pause();
    if (!mounted) return;
    final l = await ajouterSousTitres(context, widget.fichierId);
    if (l != null && l.isNotEmpty) {
      final nouveaux = l.where((s) => !_externesCharges.contains('${s['id']}')).toList();
      await _ajouterExternes(nouveaux, afficherLeDernier: true);
    }
    if (enLecture) await _player.play();
  }

  void _choisirPistes() {
    if (_pistesChoisies || _info == null) return;
    final pistes = _player.state.tracks;
    final audios = pistes.audio.where((t) => t.id != 'auto' && t.id != 'no').toList();
    final sts = pistes.subtitle.where((t) => t.id != 'auto' && t.id != 'no').toList();
    if (audios.isEmpty) return;
    _pistesChoisies = true;
    final analyse = (_info!['version'] as Map)['analyse'] as Map<String, dynamic>?;
    final infosSt = (analyse?['sous_titres'] as List? ?? []).cast<Map<String, dynamic>>();

    bool francais(String? l) => l != null && RegExp(r'^(fr|fre|fra)', caseSensitive: false).hasMatch(l);
    final audioFr = audios.where((t) => francais(t.language)).firstOrNull;
    final audio = audioFr ?? audios.first;
    _player.setAudioTrack(audio);

    // Correspondance avec l'analyse du serveur (même ordre) pour savoir lesquels sont « forcés ».
    bool force(int i) {
      final t = sts[i];
      if (i < infosSt.length && infosSt[i]['force'] == true) return true;
      return (t.title ?? '').toLowerCase().contains('forc');
    }

    SubtitleTrack? choix;
    if (francais(audio.language)) {
      for (var i = 0; i < sts.length; i++) {
        if (francais(sts[i].language) && force(i)) {
          choix = sts[i];
          break;
        }
      }
    } else {
      for (var i = 0; i < sts.length; i++) {
        if (francais(sts[i].language) && !force(i)) {
          choix = sts[i];
          break;
        }
      }
    }
    _player.setSubtitleTrack(choix ?? SubtitleTrack.no());
  }

  Future<void> _sauver() async {
    final pos = _player.state.position.inMilliseconds / 1000;
    final dur = _player.state.duration.inMilliseconds / 1000;
    if (dur > 0 && pos > 5 && !_fini) await Api.i.progression(widget.fichierId, pos, dur);
  }

  void _finDuFilm() {
    if (_fini) return;
    _fini = true;
    final dur = _player.state.duration.inMilliseconds / 1000;
    if (dur > 0) Api.i.progression(widget.fichierId, dur, dur);
    if (_suivant == null) {
      if (mounted) Navigator.of(context).maybePop();
      return;
    }
    setState(() => _secondesAvantSuivant = 10);
    _decompte = Timer.periodic(const Duration(seconds: 1), (t) {
      if (!mounted) return t.cancel();
      setState(() => _secondesAvantSuivant--);
      if (_secondesAvantSuivant <= 0) {
        t.cancel();
        _lireSuivant();
      }
    });
  }

  void _lireSuivant() => _ouvrir(_suivant!, depuisDebut: true);

  /// ⏮ / ⏭ : l'autre épisode, repris où il en était (la position de celui-ci est gardée en sortant).
  void _ouvrir(int fichier, {required bool depuisDebut}) {
    _decompte?.cancel();
    Navigator.of(context).pushReplacement(
      PageRouteBuilder(
        pageBuilder: (_, __, ___) => EcranLecteur(fichierId: fichier, depuisDebut: depuisDebut),
        transitionDuration: Duration.zero,
      ),
    );
  }

  @override
  void dispose() {
    if (Platform.isIOS) SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    _minuterie?.cancel();
    _decompte?.cancel();
    if (_pleinEcran) _basculerPleinEcran(false);
    _sauver();
    for (final a in _abonnements) {
      a.cancel();
    }
    _player.dispose();
    super.dispose();
  }

  // ---------- menus des pistes ----------

  Widget _menuPistes<T>({
    required IconData icone,
    required String infobulle,
    required List<T> pistes,
    required T? actuelle,
    required String Function(T) nom,
    required void Function(T) choisir,
  }) {
    return PopupMenuButton<T>(
      tooltip: infobulle,
      icon: Icon(icone, color: Colors.white),
      color: Couleurs.surface,
      onSelected: choisir,
      itemBuilder: (_) => [
        for (final p in pistes)
          PopupMenuItem<T>(
            value: p,
            child: Row(
              children: [
                SizedBox(width: 26, child: p == actuelle ? const Icon(Icons.check, size: 18, color: Couleurs.ambre) : null),
                Text(nom(p)),
              ],
            ),
          ),
      ],
    );
  }

  String _nomAudio(AudioTrack t, int i) {
    final infos = ((_info?['version'] as Map?)?['analyse']?['audios'] as List?) ?? [];
    if (i < infos.length) return infos[i]['nom'] as String;
    return [t.language, t.title].whereType<String>().join(' · ').ifEmpty('Piste ${i + 1}');
  }

  String _nomSt(SubtitleTrack t, int i) {
    final infos = ((_info?['version'] as Map?)?['analyse']?['sous_titres'] as List?) ?? [];
    if (t.uri || (i >= infos.length && (t.title ?? '') != '')) return t.title!; // ajoutés ou posés à côté de la vidéo
    if (i < infos.length) return infos[i]['nom'] as String;
    return [t.language, t.title].whereType<String>().join(' · ').ifEmpty('Sous-titres ${i + 1}');
  }

  List<Widget> _boutonsBas() => [
    // ⏮ ↺10 ⏯ ↻10 ⏭, comme sur la télé (⏮ ⏭ seulement pour une série, s'il y a un épisode avant / après)
    if (_precedent != null)
      IconButton(
        tooltip: 'Épisode précédent',
        onPressed: () => _ouvrir(_precedent!, depuisDebut: false),
        icon: const Icon(Icons.skip_previous_rounded, color: Colors.white),
      ),
    IconButton(
      tooltip: 'Reculer de 10 s',
      onPressed: () => _sauter(-10),
      icon: const Icon(Icons.replay_10_rounded, color: Colors.white),
    ),
    const MaterialDesktopPlayOrPauseButton(),
    IconButton(
      tooltip: 'Avancer de 10 s',
      onPressed: () => _sauter(10),
      icon: const Icon(Icons.forward_10_rounded, color: Colors.white),
    ),
    if (_suivant != null)
      IconButton(
        tooltip: 'Épisode suivant',
        onPressed: () => _ouvrir(_suivant!, depuisDebut: false),
        icon: const Icon(Icons.skip_next_rounded, color: Colors.white),
      ),
    const MaterialDesktopVolumeButton(),
    const MaterialDesktopPositionIndicator(),
    _FinA(player: _player),
    const Spacer(),
    if (peutLancerSurTele)
      IconButton(
        tooltip: 'Continuer sur la télé',
        icon: const Icon(Icons.tv_rounded, color: Colors.white),
        onPressed: _continuerSurTele,
      ),
    // Menus des pistes : ils lisent l'état du lecteur au moment où ils s'affichent et suivent
    // ses changements (les commandes gardent la barre de leur premier dessin).
    _Ecoute(
      player: _player,
      construire: () {
        final audios = _player.state.tracks.audio.where((t) => t.id != 'auto' && t.id != 'no').toList();
        if (audios.length < 2) return const SizedBox.shrink();
        return _menuPistes<AudioTrack>(
          icone: Icons.audiotrack_rounded,
          infobulle: 'Langue',
          pistes: audios,
          actuelle: _player.state.track.audio,
          nom: (t) => _nomAudio(t, audios.indexOf(t)),
          choisir: _player.setAudioTrack,
        );
      },
    ),
    _Ecoute(
      player: _player,
      construire: () {
        final sts = _player.state.tracks.subtitle.where((t) => t.id != 'auto' && t.id != 'no').toList();
        final ajouter = SubtitleTrack('ajouter', null, null);
        if (sts.isEmpty && !peutGererSousTitres) return const SizedBox.shrink();
        return _menuPistes<SubtitleTrack>(
          icone: Icons.subtitles_rounded,
          infobulle: 'Sous-titres',
          pistes: [SubtitleTrack.no(), ...sts, if (peutGererSousTitres) ajouter],
          actuelle: _player.state.track.subtitle,
          nom: (t) => t.id == 'no'
              ? 'Aucun'
              : t.id == 'ajouter'
              ? '＋ Ajouter un fichier de sous-titres…'
              : _nomSt(t, sts.indexOf(t)),
          choisir: (t) => t.id == 'ajouter' ? _ajouterSousTitres() : _player.setSubtitleTrack(t),
        );
      },
    ),
    if (_info?['serie'] != null) _MarqueGenerique(player: _player, fichierId: widget.fichierId, marque: (intro) => setState(() => _intro = intro)),
    IconButton(
      tooltip: _pleinEcran ? 'Quitter le plein écran' : 'Plein écran',
      onPressed: _basculerPleinEcran,
      icon: Icon(_pleinEcran ? Icons.fullscreen_exit_rounded : Icons.fullscreen_rounded, color: Colors.white),
    ),
  ];

  @override
  Widget build(BuildContext context) {
    if (_erreur != null) {
      return Scaffold(
        backgroundColor: Colors.black,
        body: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.error_outline, size: 48, color: Couleurs.rouge),
              const SizedBox(height: 12),
              Text(_erreur!, style: const TextStyle(color: Couleurs.texteDoux)),
              const SizedBox(height: 16),
              OutlinedButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Retour')),
            ],
          ),
        ),
      );
    }
    final barreHaut = [
      IconButton(
        tooltip: 'Retour',
        onPressed: () => Navigator.of(context).maybePop(),
        icon: const Icon(Icons.arrow_back_rounded, color: Colors.white),
      ),
      const SizedBox(width: 8),
      Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Text(
              _titre,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700, color: Colors.white),
            ),
            if (_sousTitre.isNotEmpty)
              Text(
                _sousTitre,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: Colors.white70),
              ),
          ],
        ),
      ),
      if (_mode.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(right: 12),
          child: Text(_mode, style: const TextStyle(color: Colors.white54, fontSize: 12)),
        ),
    ];
    final theme = MaterialDesktopVideoControlsThemeData(
      topButtonBar: barreHaut,
      bottomButtonBar: _boutonsBas(),
      toggleFullscreenOnDoublePress: false, // le double-clic passe par notre plein écran (voir build)
      visibleOnMount: essai.isNotEmpty, // essais : barre visible pour les captures
      controlsHoverDuration: essai.isNotEmpty ? const Duration(minutes: 5) : const Duration(seconds: 3),
      seekBarPositionColor: Couleurs.ambre,
      seekBarThumbColor: Couleurs.ambre,
      volumeBarActiveColor: Couleurs.ambre,
      volumeBarThumbColor: Couleurs.ambre,
      keyboardShortcuts: {
        const SingleActivator(LogicalKeyboardKey.space): () => _player.playOrPause(),
        const SingleActivator(LogicalKeyboardKey.mediaPlayPause): () => _player.playOrPause(),
        const SingleActivator(LogicalKeyboardKey.arrowRight): () => _sauter(10),
        const SingleActivator(LogicalKeyboardKey.arrowLeft): () => _sauter(-10),
        const SingleActivator(LogicalKeyboardKey.arrowUp): () => _player.setVolume((_player.state.volume + 5).clamp(0, 100)),
        const SingleActivator(LogicalKeyboardKey.arrowDown): () => _player.setVolume((_player.state.volume - 5).clamp(0, 100)),
        const SingleActivator(LogicalKeyboardKey.keyF): _basculerPleinEcran,
        const SingleActivator(LogicalKeyboardKey.escape): () => _pleinEcran ? _basculerPleinEcran(false) : Navigator.of(context).maybePop(),
      },
    );
    // iPad (tactile) : commandes pour le doigt, avec les mêmes boutons (pistes audio, sous-titres…).
    // Marges de l'écran (encoche, barre d'accueil de l'iPad) : rien n'est posé dessous, sinon le
    // geste « retour à l'accueil » vole le glissement de la barre de lecture.
    final bords = MediaQuery.viewPaddingOf(context);
    final tactile = MaterialVideoControlsThemeData(
      topButtonBar: barreHaut,
      bottomButtonBar: _boutonsBas(),
      padding: EdgeInsets.fromLTRB(bords.left + 12, bords.top + 8, bords.right + 12, bords.bottom + 8),
      seekBarMargin: const EdgeInsets.fromLTRB(16, 0, 16, 8),
      bottomButtonBarMargin: const EdgeInsets.fromLTRB(16, 0, 16, 28),
      seekBarHeight: 5,
      seekBarContainerHeight: 44, // zone de toucher plus haute que la barre elle-même
      seekBarThumbSize: 18,
      buttonBarHeight: 64,
      seekBarPositionColor: Couleurs.ambre,
      seekBarThumbColor: Couleurs.ambre,
      seekOnDoubleTap: true,
      visibleOnMount: essai.isNotEmpty,
    );
    return Scaffold(
      backgroundColor: Colors.black,
      body: Stack(
        children: [
          MaterialVideoControlsTheme(
            normal: tactile,
            fullscreen: tactile,
            child: MaterialDesktopVideoControlsTheme(
              normal: theme,
              fullscreen: theme,
              child: GestureDetector(
                onDoubleTap: Platform.isIOS ? null : _basculerPleinEcran,
                // Les commandes de media_kit gardent la barre de leur premier dessin : on attend d'avoir le titre.
                child: Video(
                  controller: _video,
                  controls: !_pret ? NoVideoControls : (Platform.isIOS ? MaterialVideoControls : MaterialDesktopVideoControls),
                  subtitleViewConfiguration: const SubtitleViewConfiguration(visible: false),
                ),
              ),
            ),
          ),
          // Écran de chargement : l'image du film et son titre, jusqu'à la première image (au lieu d'un écran noir).
          IgnorePointer(
            child: AnimatedOpacity(
              opacity: _imageVue ? 0 : 1,
              duration: Duration(milliseconds: MediaQuery.of(context).disableAnimations ? 0 : 300),
              child: _EcranChargement(titre: _titre, sousTitre: _sousTitre, image: Api.i.image(_info?['film']?['fond'] ?? _info?['serie']?['fond'])),
            ),
          ),
          if (_boutonIntro)
            Positioned(
              right: 40,
              bottom: 120,
              child: FilledButton.icon(
                autofocus: true,
                style: FilledButton.styleFrom(
                  backgroundColor: Colors.white,
                  foregroundColor: Colors.black,
                  padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 16),
                  textStyle: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
                ),
                onPressed: () => _player.seek(Duration(milliseconds: (((_intro!['fin'] as num)) * 1000).round())),
                icon: const Icon(Icons.fast_forward_rounded),
                label: const Text('Passer le générique'),
              ),
            ),
          if (_secondesAvantSuivant > 0)
            Positioned(
              right: 40,
              bottom: 110,
              child: Container(
                padding: const EdgeInsets.all(20),
                decoration: BoxDecoration(color: Couleurs.surface.withValues(alpha: 0.95), borderRadius: BorderRadius.circular(14)),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('Épisode suivant dans $_secondesAvantSuivant s', style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
                    const SizedBox(height: 14),
                    Row(
                      children: [
                        FilledButton(autofocus: true, onPressed: _lireSuivant, child: const Text('Lire maintenant')),
                        const SizedBox(width: 10),
                        OutlinedButton(
                          onPressed: () {
                            _decompte?.cancel();
                            Navigator.of(context).maybePop();
                          },
                          child: const Text('Arrêter'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }

  void _sauter(int secondes) {
    final cible = _player.state.position + Duration(seconds: secondes);
    _player.seek(cible < Duration.zero ? Duration.zero : cible);
  }
}

/// Redessine son contenu à chaque changement de pistes du lecteur.
class _Ecoute extends StatefulWidget {
  final Player player;
  final Widget Function() construire;
  const _Ecoute({required this.player, required this.construire});
  @override
  State<_Ecoute> createState() => _EcouteState();
}

class _EcouteState extends State<_Ecoute> {
  final List<StreamSubscription> _abonnements = [];

  @override
  void initState() {
    super.initState();
    void redessiner(_) {
      if (mounted) setState(() {});
    }

    _abonnements
      ..add(widget.player.stream.tracks.listen(redessiner))
      ..add(widget.player.stream.track.listen(redessiner));
  }

  @override
  void dispose() {
    for (final a in _abonnements) {
      a.cancel();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.construire();
}

extension on String {
  String ifEmpty(String autre) => isEmpty ? autre : this;
}

// ---------- Télé (Android TV) : lecteur natif Media3 ----------

const _canal = MethodChannel('kino/lecteur');
int? _fichierEnCours;

/// Début du générique de fin (en s) : le chapitre « Générique de fin / Credits / Ending / ED… » du fichier,
/// sinon les dernières secondes de l'épisode (4 % de sa durée, entre 25 s et 90 s). -1 si inconnu.
double debutGeneriqueFin(Map<String, dynamic>? an, double duree) {
  if (duree < 120) return -1;
  for (final c in (an?['chapitres'] as List? ?? const [])) {
    final t = '${c['titre'] ?? ''}'.toLowerCase().trim();
    final d = ((c['debut'] ?? 0) as num).toDouble();
    final fin =
        t.contains('credit') ||
        t.contains('ending') ||
        t.contains('outro') ||
        t.contains('générique de fin') ||
        t.contains('generique de fin') ||
        t.contains('générique fin') ||
        t == 'ed' ||
        t == 'end';
    if (fin && d > duree * 0.6 && d < duree - 5) return d;
  }
  return duree - (duree * 0.04).clamp(25, 90);
}

/// Le fichier de l'épisode d'avant (le premier présent sur le NAS), d'après la fiche de la série ; null s'il n'y en a pas.
Future<int?> episodePrecedent(int? serie, int fichier) async {
  if (serie == null) return null;
  try {
    final s = await Api.i.get('/api/series/$serie') as Map<String, dynamic>;
    final ids = [
      for (final sa in (s['saisons'] as List).cast<Map<String, dynamic>>())
        if (sa['numero'] != 0)
          for (final e in (sa['episodes'] as List).cast<Map<String, dynamic>>())
            if (e['etat'] == 'present' && (e['versions'] as List? ?? const []).isNotEmpty)
              [for (final v in e['versions'] as List) v['id'] as int],
    ];
    final i = ids.indexWhere((l) => l.contains(fichier));
    return i > 0 ? ids[i - 1].first : null;
  } catch (_) {
    return null; // pas grave : pas de bouton ⏮
  }
}

/// Position envoyée par le lecteur natif toutes les 15 s (reprise si la box s'éteint).
void _ecouterLecteurNatif() {
  _canal.setMethodCallHandler((appel) async {
    if (appel.method == 'position' && _fichierEnCours != null) {
      final a = appel.arguments as Map;
      await Api.i.progression(_fichierEnCours!, (a['position'] as num) / 1000, (a['duree'] as num) / 1000);
    }
    return null;
  });
}

class _EcranLecteurTele extends State<EcranLecteur> {
  String? _erreur;
  int? _suivant;
  int? _precedent;
  int _secondes = 0;
  Timer? _decompte;

  @override
  void initState() {
    super.initState();
    _lire();
  }

  Future<void> _lire() async {
    try {
      final info = await Api.i.get('/api/fichiers/${widget.fichierId}') as Map<String, dynamic>;
      final v = info['version'] as Map<String, dynamic>;
      _suivant = info['suivant'] as int?;
      var titre = info['film']?['titre'] ?? v['nom'] ?? '';
      var sousTitre = '';
      if (info['serie'] != null) {
        final s = info['serie'] as Map<String, dynamic>;
        titre = s['titre'];
        sousTitre =
            'S${deuxChiffres(v['saison'] ?? 0)}E${deuxChiffres(v['episode'] ?? 0)}'
            '${(s['titre_episode'] ?? '') != '' ? ' · ${s['titre_episode']}' : ''}';
        _precedent = await episodePrecedent(s['id'] as int?, widget.fichierId);
      }
      final prog = v['progression'] as Map<String, dynamic>?;
      final reprise = widget.depuisDebut || prog == null || prog['vu'] == true ? 0.0 : (prog['position'] as num).toDouble();
      final url = v['iso'] == true ? Api.i.flux('/api/fichiers/${widget.fichierId}/remux') : Api.i.flux(v['flux']);
      // Son que cette box n'arrive pas à envoyer tel quel (DTS, TrueHD… vers une télé reliée en optique) :
      // le serveur le convertit en Dolby Digital 5.1 ; l'image reste intacte. Les ISO passent aussi par là
      // (on peut alors avancer / reculer dans le film).
      final an = v['analyse'] as Map<String, dynamic>?;
      final duree = ((an?['duree'] ?? 0) as num).toDouble();
      final refuses = (await _canal.invokeListMethod<String>('sonsRefuses') ?? const <String>[]).toSet();
      final codecs = [for (final p in (an?['audios'] as List? ?? const [])) '${p['codec']}'];
      final convertirSon = !refuses.contains('ac3') && codecs.any(refuses.contains);
      String? converti;
      if (duree > 0 && (convertirSon || v['iso'] == true)) {
        converti = Api.i.flux('/api/fichiers/${widget.fichierId}/remux', {if (convertirSon) 'son': 'ac3'});
      }

      _ecouterLecteurNatif();
      _fichierEnCours = widget.fichierId;
      EcouteTele.i.lecture(sousTitre.isEmpty ? '$titre' : '$titre · ${sousTitre.split(' · ').first}');
      final r = await _canal.invokeMapMethod<String, dynamic>('lire', {
        'url': url,
        'converti': converti,
        'duree': (duree * 1000).round(),
        'debut': reprise > 5 ? (reprise * 1000).round() : 0,
        'introDebut': ((info['intro']?['debut'] ?? -1) as num) * 1000 ~/ 1,
        'introFin': ((info['intro']?['fin'] ?? -1) as num) * 1000 ~/ 1,
        'generiqueFin': _suivant == null ? -1 : (debutGeneriqueFin(an, duree) * 1000).round(),
        'precedent': _precedent != null,
        'suivant': _suivant != null,
        'titre': titre,
        'sousTitre': sousTitre,
        'image': Api.i.image(info['film']?['fond'] ?? info['serie']?['fond']),
        'sousTitres': jsonEncode([
          for (final s in (info['sous_titres_externes'] as List? ?? const []))
            {'url': Api.i.flux(s['url'] as String), 'langue': s['langue'] ?? '', 'nom': s['nom'], 'format': s['format']},
        ]),
      });
      _fichierEnCours = null;
      EcouteTele.i.lecture(null);
      if (!mounted || r == null) return;
      final pos = (r['position'] as num? ?? 0) / 1000;
      final dur = (r['duree'] as num? ?? 0) / 1000;
      if (r['erreur'] != null) {
        setState(() => _erreur = 'Lecture impossible : ${r['erreur']}');
        return;
      }
      if (r['fini'] == true) {
        if (dur > 0) await Api.i.progression(widget.fichierId, dur, dur);
        if (_suivant == null) return _quitter();
        if (r['suivantTout'] == true) return _lireSuivant(); // déjà proposé au générique de fin
        setState(() => _secondes = 10);
        _decompte = Timer.periodic(const Duration(seconds: 1), (t) {
          if (!mounted) return t.cancel();
          setState(() => _secondes--);
          if (_secondes <= 0) _lireSuivant();
        });
        return;
      }
      if (dur > 0 && pos > 5) await Api.i.progression(widget.fichierId, pos, dur);
      // ⏮ / ⏭ de la barre du lecteur : on ouvre l'autre épisode (repris où il en était, sinon au début)
      final aller = r['aller'] == 'precedent' ? _precedent : r['aller'] == 'suivant' ? _suivant : null;
      if (aller != null) return _ouvrir(aller, depuisDebut: false);
      _quitter();
    } catch (e) {
      if (mounted) setState(() => _erreur = '$e');
    }
  }

  void _quitter() {
    if (mounted) Navigator.of(context).maybePop();
  }

  void _lireSuivant() => _ouvrir(_suivant!, depuisDebut: true);

  void _ouvrir(int fichier, {required bool depuisDebut}) {
    _decompte?.cancel();
    Navigator.of(context).pushReplacement(
      PageRouteBuilder(
        pageBuilder: (_, __, ___) => EcranLecteur(fichierId: fichier, depuisDebut: depuisDebut),
        transitionDuration: Duration.zero,
      ),
    );
  }

  @override
  void dispose() {
    _decompte?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    Widget contenu;
    if (_erreur != null) {
      contenu = Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.error_outline, size: 48, color: Couleurs.rouge),
          const SizedBox(height: 12),
          Text(
            _erreur!,
            textAlign: TextAlign.center,
            style: const TextStyle(color: Couleurs.texteDoux),
          ),
          const SizedBox(height: 16),
          OutlinedButton(autofocus: true, onPressed: _quitter, child: const Text('Retour')),
        ],
      );
    } else if (_secondes > 0) {
      contenu = Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('Épisode suivant dans $_secondes s', style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w700)),
          const SizedBox(height: 18),
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              FilledButton(autofocus: true, onPressed: _lireSuivant, child: const Text('Lire maintenant')),
              const SizedBox(width: 12),
              OutlinedButton(
                onPressed: () {
                  _decompte?.cancel();
                  _quitter();
                },
                child: const Text('Arrêter'),
              ),
            ],
          ),
        ],
      );
    } else {
      contenu = const CircularProgressIndicator(color: Couleurs.ambre);
    }
    return Scaffold(
      backgroundColor: Colors.black,
      body: Center(child: contenu),
    );
  }
}

/// « · fin à 23 h 14 » à côté du temps : recalculé chaque seconde (pause, saut, vitesse).
class _FinA extends StatefulWidget {
  final Player player;
  const _FinA({required this.player});

  @override
  State<_FinA> createState() => _FinAState();
}

class _FinAState extends State<_FinA> {
  Timer? _t;

  @override
  void initState() {
    super.initState();
    _t = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted) setState(() {});
    });
  }

  @override
  void dispose() {
    _t?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.player.state;
    if (s.duration.inSeconds <= 0) return const SizedBox.shrink();
    final reste = (s.duration - s.position).inMilliseconds / 1000 / (s.rate > 0 ? s.rate : 1);
    return Padding(
      padding: const EdgeInsets.only(left: 10),
      child: Text('·  ${heureFin(reste)}', style: const TextStyle(color: Colors.white70, fontSize: 14)),
    );
  }
}

/// Marquer le générique d'une série : on appuie au début du générique, puis à sa fin.
/// Kino s'en souvient pour toute la saison (« Passer le générique » apparaît sur les autres épisodes).
class _MarqueGenerique extends StatefulWidget {
  final Player player;
  final int fichierId;
  final void Function(Map<String, dynamic>? intro) marque;
  const _MarqueGenerique({required this.player, required this.fichierId, required this.marque});

  @override
  State<_MarqueGenerique> createState() => _MarqueGeneriqueState();
}

class _MarqueGeneriqueState extends State<_MarqueGenerique> {
  double? _debut;

  Future<void> _appuyer() async {
    final messager = ScaffoldMessenger.of(context);
    final t = widget.player.state.position.inMilliseconds / 1000;
    if (_debut == null || t <= _debut! + 2) {
      setState(() => _debut = t);
      messager.showSnackBar(
        const SnackBar(content: Text('Début du générique noté. Appuie à nouveau sur le drapeau quand le générique est fini.'), duration: Duration(seconds: 6)),
      );
      return;
    }
    final debut = _debut!;
    setState(() => _debut = null);
    try {
      final r = await Api.i.post('/api/fichiers/${widget.fichierId}/intro', {'debut': debut, 'fin': t});
      widget.marque({'debut': debut, 'fin': t, 'source': 'saison'});
      messager.showSnackBar(SnackBar(content: Text('${(r as Map)['message']}')));
    } catch (e) {
      messager.showSnackBar(SnackBar(content: Text('Impossible : $e')));
    }
  }

  Future<void> _oublier() async {
    setState(() => _debut = null);
    try {
      await Api.i.envoyer('DELETE', '/api/fichiers/${widget.fichierId}/intro', const {});
      widget.marque(null);
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Générique oublié')));
    } catch (_) {}
  }

  @override
  Widget build(BuildContext context) {
    final enCours = _debut != null;
    return GestureDetector(
      onLongPress: _oublier,
      child: IconButton(
        tooltip: enCours ? 'Appuie ici à la fin du générique' : "Marquer le générique (appui long : l'oublier)",
        onPressed: _appuyer,
        icon: Icon(enCours ? Icons.flag_circle_rounded : Icons.outlined_flag_rounded, color: enCours ? Couleurs.ambre : Colors.white),
      ),
    );
  }
}

/// Écran de chargement d'un film : son image en fond (assombrie), son titre et une roue qui tourne.
class _EcranChargement extends StatelessWidget {
  final String titre, sousTitre, image;
  const _EcranChargement({required this.titre, required this.sousTitre, required this.image});

  @override
  Widget build(BuildContext context) => Container(
    color: Couleurs.fond,
    child: Stack(
      fit: StackFit.expand,
      children: [
        if (image.isNotEmpty)
          Image.network(
            image,
            fit: BoxFit.cover,
            errorBuilder: (_, _, _) => const SizedBox.shrink(),
            frameBuilder: (_, enfant, image, synchrone) =>
                AnimatedOpacity(opacity: synchrone || image != null ? 1 : 0, duration: const Duration(milliseconds: 300), child: enfant),
          ),
        Container(color: Colors.black.withValues(alpha: 0.6)),
        Center(
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 48),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  titre,
                  textAlign: TextAlign.center,
                  style: const TextStyle(fontSize: 40, fontWeight: FontWeight.w800, color: Colors.white),
                ),
                if (sousTitre.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Text(
                      sousTitre,
                      textAlign: TextAlign.center,
                      style: const TextStyle(fontSize: 20, color: Colors.white70),
                    ),
                  ),
                const SizedBox(height: 28),
                const SizedBox(width: 40, height: 40, child: CircularProgressIndicator(color: Couleurs.ambre, strokeWidth: 3.5)),
                const SizedBox(height: 12),
                const Text('Chargement…', style: TextStyle(fontSize: 16, color: Colors.white70)),
              ],
            ),
          ),
        ),
      ],
    ),
  );
}
