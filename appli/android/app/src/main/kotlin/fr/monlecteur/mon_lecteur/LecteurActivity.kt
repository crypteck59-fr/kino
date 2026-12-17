package fr.monlecteur.mon_lecteur

import android.app.Activity
import android.app.PendingIntent
import android.app.PictureInPictureParams
import android.app.RemoteAction
import android.content.BroadcastReceiver
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.drawable.Icon
import android.os.Build
import android.util.Rational
import androidx.annotation.RequiresApi
import androidx.core.content.ContextCompat
import androidx.media3.common.VideoSize
import android.content.Intent
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.KeyEvent
import android.view.View
import android.view.WindowManager
import android.graphics.BitmapFactory
import android.widget.ImageView
import android.widget.TextView
import java.net.HttpURLConnection
import java.net.URL
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.MediaItem
import androidx.media3.common.MimeTypes
import androidx.media3.common.PlaybackException
import androidx.media3.exoplayer.ExoPlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.audio.AudioCapabilities
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.DefaultAudioSink
import androidx.media3.exoplayer.util.EventLogger
import android.content.Context
import androidx.media3.ui.PlayerView

/**
 * Le lecteur de la télé : Media3 (ExoPlayer) avec le décodage matériel de la box,
 * HDR et Dolby Vision si l'écran les accepte, son multicanal envoyé tel quel à l'ampli.
 * Commandes de la télécommande : OK = pause / barre, ← → = 10 s, Retour = quitter.
 * Séries : ⏮ / ⏭ dans la barre (à côté des 10 s) = épisode précédent / suivant.
 * Téléphone / tablette : image dans l'image (bouton en haut à droite, ou tout seul en quittant l'appli pendant la lecture).
 */
@OptIn(UnstableApi::class)
class LecteurActivity : Activity() {
    private lateinit var lecteur: ExoPlayer
    private lateinit var joueur: Player // ce que voient la barre et la télécommande (lecteur, ou LecteurConverti)
    private lateinit var vue: PlayerView
    private val minuterie = Handler(Looper.getMainLooper())
    private var fini = false
    private var pistesReglees = false

    // « Fin à 23 h 14 », remis à jour chaque seconde (pause, saut…)
    private val heureFin = object : Runnable {
        override fun run() {
            majHeureFin()
            cacherBarreSiOubliee()
            minuterie.postDelayed(this, 1000)
        }
    }

    // Dernier appui sur la télécommande : la barre se cache 5 s après, si le film tourne.
    private var derniereTouche = 0L

    /** Sécurité : sur certaines box (Freebox Pop), la barre restait affichée pendant la lecture jusqu'à un appui.
     *  Film qui tourne + rien touché depuis 5 s + pas de menu ouvert (sous-titres, réglages) → on la cache. */
    private fun cacherBarreSiOubliee() {
        if (!::joueur.isInitialized || !::vue.isInitialized) return
        if (!vue.isControllerFullyVisible || !joueur.isPlaying || !hasWindowFocus()) return
        if (findViewById<View>(R.id.episode_suivant).visibility == View.VISIBLE) return
        if (android.os.SystemClock.uptimeMillis() - derniereTouche < 5000) return
        vue.hideController()
    }

    // « Passer le générique » : visible pendant le générique de l'épisode
    private fun majGenerique() {
        val b = findViewById<android.widget.Button>(R.id.passer_generique)
        val debut = intent.getLongExtra("introDebut", -1)
        val fin = intent.getLongExtra("introFin", -1)
        if (debut < 0 || fin <= debut || !::joueur.isInitialized) return
        val t = joueur.currentPosition
        val dedans = t >= debut && t < fin - 2000
        if (dedans && !dansPip && b.visibility != android.view.View.VISIBLE) {
            b.visibility = android.view.View.VISIBLE
            b.setOnClickListener {
                joueur.seekTo(fin)
                b.visibility = android.view.View.GONE
            }
            b.requestFocus()
        } else if (!dedans && b.visibility == android.view.View.VISIBLE) {
            b.visibility = android.view.View.GONE
        }
    }

    // « Épisode suivant dans 10 s » : dès le générique de fin (chapitre du fichier, sinon les dernières secondes).
    // OK = tout de suite ; Retour = regarder le générique ; à 0 l'épisode suivant démarre.
    private var suivantRefuse = false
    private var suivantSecondes = 10
    private var suivantAuto = false

    private fun majSuivant() {
        val b = findViewById<android.widget.Button>(R.id.episode_suivant)
        val debut = intent.getLongExtra("generiqueFin", -1)
        if (debut <= 0 || !::joueur.isInitialized || fini || dansPip) return
        val t = joueur.currentPosition
        if (t < debut - 3000) { suivantRefuse = false; suivantSecondes = 10 } // revenu avant le générique
        val dedans = t >= debut && !suivantRefuse
        if (dedans && b.visibility != View.VISIBLE) {
            b.visibility = View.VISIBLE
            b.setOnClickListener { suivantAuto = true; terminer(true, null) }
            findViewById<View>(R.id.passer_generique).visibility = View.GONE
            vue.hideController()
            b.requestFocus()
        } else if (!dedans && b.visibility == View.VISIBLE) {
            b.visibility = View.GONE
        }
        if (b.visibility == View.VISIBLE) {
            if (joueur.isPlaying) suivantSecondes--
            if (suivantSecondes <= 0) { suivantAuto = true; terminer(true, null); return }
            b.text = "Épisode suivant dans $suivantSecondes s  ⏭"
        }
    }

    private fun majHeureFin() {
        majGenerique()
        majSuivant()
        val vueFin = findViewById<TextView>(R.id.fin)
        if (!::joueur.isInitialized || joueur.duration <= 0) { vueFin.text = ""; return }
        val vitesse = joueur.playbackParameters.speed.takeIf { it > 0f } ?: 1f
        val reste = ((joueur.duration - joueur.currentPosition) / vitesse).toLong()
        val fin = java.util.Calendar.getInstance().apply { add(java.util.Calendar.MILLISECOND, reste.toInt()) }
        vueFin.text = String.format(java.util.Locale.FRANCE, "Fin à %d h %02d",
            fin.get(java.util.Calendar.HOUR_OF_DAY), fin.get(java.util.Calendar.MINUTE))
    }

    private val signaler = object : Runnable {
        override fun run() {
            envoyerPosition()
            minuterie.postDelayed(this, 15_000)
        }
    }

    companion object {
        /** Le lecteur ouvert, pour l'arrêter quand un autre film arrive de l'ordinateur. */
        var actuelle: LecteurActivity? = null
        private const val ACTION_PIP = "fr.monlecteur.mon_lecteur.PIP"
    }

    // ---------- image dans l'image (téléphone, tablette ; pas la télé) ----------

    private var dansPip = false
    private var arrete = false

    private val pipPossible by lazy {
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            packageManager.hasSystemFeature(PackageManager.FEATURE_PICTURE_IN_PICTURE) &&
            !packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK)
    }

    /** Boutons de la petite fenêtre : ↺ 10 s, lecture / pause, ↻ 10 s. */
    private val recepteurPip = object : BroadcastReceiver() {
        override fun onReceive(c: Context, i: Intent) {
            if (!::joueur.isInitialized) return
            when (i.getIntExtra("quoi", 0)) {
                1 -> joueur.seekBack()
                2 -> lecteur.playWhenReady = !lecteur.playWhenReady
                3 -> joueur.seekForward()
            }
            majPip()
        }
    }

    @RequiresApi(Build.VERSION_CODES.O)
    private fun actionPip(quoi: Int, icone: Int, nom: String) = RemoteAction(
        Icon.createWithResource(this, icone), nom, nom,
        PendingIntent.getBroadcast(this, quoi, Intent(ACTION_PIP).setPackage(packageName).putExtra("quoi", quoi),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))

    @RequiresApi(Build.VERSION_CODES.O)
    private fun paramsPip(): PictureInPictureParams {
        val b = PictureInPictureParams.Builder()
        val v = if (::joueur.isInitialized) joueur.videoSize else VideoSize.UNKNOWN
        if (v.width > 0 && v.height > 0) {
            // Android refuse au-delà de 2,39:1 (et en dessous de 1:2,39)
            val r = v.width * v.pixelWidthHeightRatio / v.height
            b.setAspectRatio(when {
                r > 2.39f -> Rational(239, 100)
                r < 1 / 2.39f -> Rational(100, 239)
                else -> Rational((v.width * v.pixelWidthHeightRatio).toInt(), v.height)
            })
        }
        val joue = ::lecteur.isInitialized && lecteur.playWhenReady
        b.setActions(listOf(
            actionPip(1, R.drawable.pip_recul, "Reculer de 10 s"),
            if (joue) actionPip(2, R.drawable.pip_pause, "Pause") else actionPip(2, R.drawable.pip_lecture, "Lecture"),
            actionPip(3, R.drawable.pip_avance, "Avancer de 10 s"),
        ))
        // Android 12 et plus : passe tout seul en petite fenêtre quand on quitte l'appli pendant la lecture
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) b.setAutoEnterEnabled(joue && !fini).setSeamlessResizeEnabled(true)
        return b.build()
    }

    private fun majPip() {
        if (pipPossible && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !fini) setPictureInPictureParams(paramsPip())
    }

    private fun entrerPip() {
        if (pipPossible && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !fini) enterPictureInPictureMode(paramsPip())
    }

    // Android 8 à 11 : bouton Accueil pendant la lecture → petite fenêtre
    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S && ::lecteur.isInitialized && lecteur.playWhenReady) entrerPip()
    }

    override fun onPictureInPictureModeChanged(enPip: Boolean, config: Configuration) {
        super.onPictureInPictureModeChanged(enPip, config)
        dansPip = enPip
        if (enPip) {
            // Rien par-dessus l'image dans la petite fenêtre
            vue.hideController()
            vue.useController = false
            for (id in intArrayOf(R.id.entete, R.id.bouton_pip, R.id.passer_generique, R.id.episode_suivant))
                findViewById<View>(id).visibility = View.GONE
        } else {
            vue.useController = true
            // Petite fenêtre fermée (glissée / croix) : le film s'arrête, la position est gardée
            if (arrete) terminer(false, null)
        }
    }

    override fun onStart() {
        super.onStart()
        arrete = false
    }

    override fun onStop() {
        super.onStop()
        arrete = true
        if (dansPip) terminer(false, null) // fenêtre fermée, ou écran verrouillé pendant la petite fenêtre
    }

    fun arreterDeLoin() = runOnUiThread { terminer(false, null) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        actuelle = this
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        setContentView(R.layout.lecteur)
        vue = findViewById(R.id.vue)
        findViewById<TextView>(R.id.titre).text = intent.getStringExtra("titre")
        findViewById<TextView>(R.id.sous_titre).apply {
            val s = intent.getStringExtra("sousTitre") ?: ""
            text = s
            visibility = if (s.isEmpty()) View.GONE else View.VISIBLE
        }

        // Son : la box l'envoie tel quel à la télé / l'ampli s'ils l'annoncent (DTS, Atmos…).
        // Certaines box l'annoncent sans y arriver (Freebox Pop + DTS) : on retient le format refusé
        // (voir Sons) et on relance au même endroit ; ce format sera décodé par la box désormais.
        findViewById<View>(R.id.bouton_pip).setOnClickListener { entrerPip() }
        if (pipPossible) ContextCompat.registerReceiver(this, recepteurPip, IntentFilter(ACTION_PIP), ContextCompat.RECEIVER_NOT_EXPORTED)

        montrerChargement()
        creerLecteur(intent.getLongExtra("debut", 0))
        minuterie.postDelayed(signaler, 15_000)
        minuterie.post(heureFin)
    }

    /** Écran de chargement : titre tout de suite, image du film dès qu'elle arrive (en fond, sans bloquer). */
    private fun montrerChargement() {
        val titre = intent.getStringExtra("titre") ?: ""
        val sous = intent.getStringExtra("sousTitre") ?: ""
        findViewById<TextView>(R.id.chargement_titre).text = titre
        findViewById<TextView>(R.id.chargement_sous_titre).apply {
            text = sous
            visibility = if (sous.isEmpty()) View.GONE else View.VISIBLE
        }
        val adresse = intent.getStringExtra("image") ?: return
        Thread {
            try {
                val cx = URL(adresse).openConnection() as HttpURLConnection
                cx.connectTimeout = 3000
                cx.readTimeout = 5000
                val image = cx.inputStream.use { BitmapFactory.decodeStream(it) }
                cx.disconnect()
                if (image != null) runOnUiThread {
                    findViewById<ImageView>(R.id.chargement_image).apply {
                        setImageBitmap(image)
                        animate().alpha(1f).setDuration(300).start()
                    }
                }
            } catch (_: Exception) {
                // pas d'image : le titre suffit
            }
        }.start()
    }

    private fun cacherChargement() {
        val v = findViewById<View>(R.id.chargement)
        if (v.visibility != View.VISIBLE) return
        v.animate().alpha(0f).setDuration(250).withEndAction { v.visibility = View.GONE }.start()
    }

    private fun creerLecteur(debut: Long) {
        val refuses = Sons.refuses(this)
        // Décodeurs de la box d'abord ; sinon FFmpeg décode le son (DTS, TrueHD…).
        val rendus = object : DefaultRenderersFactory(this) {
            @Suppress("DEPRECATION")
            override fun buildAudioSink(context: Context, enableFloatOutput: Boolean, enableAudioOutputPlaybackParams: Boolean): AudioSink? =
                if (refuses.isEmpty()) super.buildAudioSink(context, enableFloatOutput, enableAudioOutputPlaybackParams)
                // Sans « context » : sinon Media3 relit ce que la sortie HDMI prétend accepter (DTS…)
                // et ignore nos capacités. Ici : ce qu'annonce la sortie, moins les formats refusés.
                else DefaultAudioSink.Builder()
                    .setAudioCapabilities(Sons.capacites(context, refuses))
                    .setEnableFloatOutput(enableFloatOutput)
                    .setEnableAudioTrackPlaybackParams(enableAudioOutputPlaybackParams)
                    .build()
        }
            .setEnableDecoderFallback(true)
            .setExtensionRendererMode(DefaultRenderersFactory.EXTENSION_RENDERER_MODE_ON)
        // Démarrage plus rapide : on lance l'image dès 1 s de film en réserve (2,5 s par défaut),
        // 2 s après une coupure ; la réserve continue ensuite de se remplir jusqu'à 50 s comme avant.
        val reserve = DefaultLoadControl.Builder()
            .setBufferDurationsMs(DefaultLoadControl.DEFAULT_MIN_BUFFER_MS, DefaultLoadControl.DEFAULT_MAX_BUFFER_MS, 1_000, 2_000)
            .build()
        lecteur = ExoPlayer.Builder(this, rendus)
            .setLoadControl(reserve)
            .setSeekBackIncrementMs(10_000)
            .setSeekForwardIncrementMs(10_000)
            .build()
        // Audio en français s'il existe ; les sous-titres « forcés » de la même langue suivent tout seuls.
        lecteur.trackSelectionParameters = lecteur.trackSelectionParameters.buildUpon()
            .setPreferredAudioLanguage("fr")
            .build()
        // Journal (adb logcat -s EventLogger) : pour savoir quel décodeur la box a pris.
        lecteur.addAnalyticsListener(EventLogger())
        vue.player = lecteur
        vue.setShowSubtitleButton(true)
        vue.setShowFastForwardButton(true)
        vue.setShowRewindButton(true)
        vue.setShowNextButton(intent.getBooleanExtra("suivant", false))
        vue.setShowPreviousButton(intent.getBooleanExtra("precedent", false))
        vue.setControllerVisibilityListener(PlayerView.ControllerVisibilityListener { v ->
            findViewById<View>(R.id.entete).visibility = v
            findViewById<View>(R.id.bouton_pip).visibility = if (pipPossible) v else View.GONE
        })

        lecteur.addListener(object : Player.Listener {
            override fun onTracksChanged(tracks: Tracks) = reglerSousTitres(tracks)
            // Le film tourne vraiment (pas seulement sa première image, souvent noire) : on retire l'écran de chargement.
            override fun onIsPlayingChanged(joue: Boolean) { if (joue) cacherChargement(); majPip() }
            override fun onVideoSizeChanged(taille: VideoSize) = majPip()
            override fun onPlaybackStateChanged(etat: Int) {
                if (etat == Player.STATE_ENDED) terminer(true, null)
            }
            override fun onPlayerError(e: PlaybackException) {
                val sonRate = e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_INIT_FAILED ||
                    e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_WRITE_FAILED
                // Le format du son en panne : celui du lecteur, sinon celui de l'erreur (le lecteur ne le
                // connaît pas toujours encore quand la sortie refuse dès le départ, ex. Freebox Pop + AC3).
                val format = lecteur.audioFormat ?: (e as? ExoPlaybackException)?.rendererFormat
                val relancer = sonRate && (
                    (format != null && Sons.refuser(this@LecteurActivity, format)) ||
                    Sons.toutDecoder(this@LecteurActivity) // dernier recours : plus rien d'envoyé tel quel
                )
                if (relancer) {
                    val ou = joueur.currentPosition
                    lecteur.release()
                    pistesReglees = false
                    creerLecteur(ou)
                    return
                }
                terminer(false, e.errorCodeName + " : " + (e.message ?: ""))
            }
        })

        val converti = intent.getStringExtra("converti")
        val duree = intent.getLongExtra("duree", 0)
        if (converti != null && duree > 0) {
            val c = LecteurConverti(lecteur, converti, duree, sousTitres())
            joueur = c
            vue.player = c
            c.ouvrir(debut)
        } else {
            joueur = lecteur
            lecteur.setMediaItem(
                MediaItem.Builder().setUri(intent.getStringExtra("url") ?: "").setSubtitleConfigurations(sousTitres()).build(), debut)
            lecteur.prepare()
        }
        vue.player = Episodes(NomsPistes(joueur)) // noms clairs des sous-titres ; ⏮ ⏭ = autre épisode
        lecteur.playWhenReady = true
    }

    /** Les sous-titres en plus (ajoutés depuis l'appli, ou posés à côté du film) : [{url, langue, nom, format}] en JSON. */
    private fun sousTitres(): List<MediaItem.SubtitleConfiguration> {
        val texte = intent.getStringExtra("sousTitres") ?: return emptyList()
        return try {
            val l = org.json.JSONArray(texte)
            (0 until l.length()).map { i ->
                val s = l.getJSONObject(i)
                MediaItem.SubtitleConfiguration.Builder(android.net.Uri.parse(s.getString("url")))
                    .setMimeType(when (s.optString("format")) {
                        "vtt" -> MimeTypes.TEXT_VTT
                        "ass" -> MimeTypes.TEXT_SSA
                        else -> MimeTypes.APPLICATION_SUBRIP
                    })
                    .setLanguage(s.optString("langue").ifBlank { null })
                    .setLabel(s.optString("nom"))
                    .setId("externe-$i")
                    .build()
            }
        } catch (e: Exception) {
            emptyList()
        }
    }

    /** VO : sous-titres français complets. VF : on laisse Media3 prendre les « forcés » français. */
    private fun reglerSousTitres(pistes: Tracks) {
        if (pistesReglees) return
        val audio = pistes.groups.firstOrNull { it.type == C.TRACK_TYPE_AUDIO && it.isSelected } ?: return
        pistesReglees = true
        val langue = (0 until audio.length).firstOrNull { audio.isTrackSelected(it) }
            ?.let { audio.getTrackFormat(it).language } ?: return
        if (!langue.startsWith("fr")) {
            lecteur.trackSelectionParameters = lecteur.trackSelectionParameters.buildUpon()
                .setPreferredTextLanguage("fr")
                .build()
        }
    }

    /** ⏮ / ⏭ de la barre (et touches précédent / suivant de la télécommande) : on quitte en disant
     *  à l'appli quel épisode ouvrir ; la position de celui-ci est gardée. */
    private inner class Episodes(base: Player) : ForwardingPlayer(base) {
        private val precedent = intent.getBooleanExtra("precedent", false)
        private val suivant = intent.getBooleanExtra("suivant", false)
        override fun getAvailableCommands(): Player.Commands = super.getAvailableCommands().buildUpon()
            .addIf(Player.COMMAND_SEEK_TO_PREVIOUS, precedent)
            .addIf(Player.COMMAND_SEEK_TO_NEXT, suivant)
            .build()
        override fun isCommandAvailable(command: Int) = availableCommands.contains(command)
        override fun seekToPrevious() { if (precedent) aller("precedent") else super.seekToPrevious() }
        override fun seekToNext() { if (suivant) aller("suivant") else super.seekToNext() }
    }

    private var allerVers: String? = null

    private fun aller(ou: String) {
        allerVers = ou
        terminer(false, null)
    }

    private fun envoyerPosition() {
        val d = joueur.duration
        if (d <= 0 || fini) return
        MainActivity.canal?.invokeMethod("position", mapOf("position" to joueur.currentPosition, "duree" to d))
    }

    private fun terminer(auBout: Boolean, erreur: String?) {
        if (fini) return
        fini = true
        val r = Intent()
        r.putExtra("position", joueur.currentPosition)
        r.putExtra("duree", if (joueur.duration > 0) joueur.duration else 0L)
        r.putExtra("fini", auBout)
        r.putExtra("suivantTout", suivantAuto)
        r.putExtra("jeton", intent.getLongExtra("jeton", 0))
        if (erreur != null) r.putExtra("erreur", erreur)
        allerVers?.let { r.putExtra("aller", it) }
        setResult(RESULT_OK, r)
        finish()
    }

    // Téléphone / tablette : un appui au doigt compte aussi (sinon la barre se cachait en moins d'une seconde)
    override fun dispatchTouchEvent(event: android.view.MotionEvent): Boolean {
        derniereTouche = android.os.SystemClock.uptimeMillis()
        return super.dispatchTouchEvent(event)
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        derniereTouche = android.os.SystemClock.uptimeMillis()
        if (event.action == KeyEvent.ACTION_DOWN && !vue.isControllerFullyVisible) {
            when (event.keyCode) {
                // Barre cachée : ← → avancent / reculent tout de suite, OK met en pause et montre la barre.
                KeyEvent.KEYCODE_DPAD_LEFT -> { joueur.seekBack(); vue.showController(); return true }
                KeyEvent.KEYCODE_DPAD_RIGHT -> { joueur.seekForward(); vue.showController(); return true }
                KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER -> {
                    lecteur.playWhenReady = !lecteur.playWhenReady
                    vue.showController()
                    return true
                }
            }
        }
        return super.dispatchKeyEvent(event)
    }

    @Deprecated("Retour = quitter le film")
    override fun onBackPressed() {
        val suivant = findViewById<View>(R.id.episode_suivant)
        if (suivant.visibility == View.VISIBLE) { suivantRefuse = true; suivant.visibility = View.GONE; return }
        if (vue.isControllerFullyVisible) { vue.hideController(); return }
        terminer(false, null)
    }

    override fun onPause() {
        super.onPause()
        // En petite fenêtre, le film continue
        val pip = Build.VERSION.SDK_INT >= Build.VERSION_CODES.N && isInPictureInPictureMode
        if (!pip) lecteur.pause()
        envoyerPosition()
    }

    override fun onDestroy() {
        if (actuelle === this) actuelle = null
        minuterie.removeCallbacks(signaler)
        minuterie.removeCallbacks(heureFin)
        if (pipPossible) try { unregisterReceiver(recepteurPip) } catch (_: Exception) {}
        if (!fini) terminer(false, null)
        lecteur.release()
        super.onDestroy()
    }
}
