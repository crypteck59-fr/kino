package fr.monlecteur.mon_lecteur

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.KeyEvent
import android.view.View
import android.view.WindowManager
import android.widget.TextView
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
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
 */
@OptIn(UnstableApi::class)
class LecteurActivity : Activity() {
    private lateinit var lecteur: ExoPlayer
    private lateinit var vue: PlayerView
    private val minuterie = Handler(Looper.getMainLooper())
    private var fini = false
    private var pistesReglees = false

    private val signaler = object : Runnable {
        override fun run() {
            envoyerPosition()
            minuterie.postDelayed(this, 15_000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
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
        // Certaines box l'annoncent sans y arriver (Freebox Pop + DTS) : on retient alors
        // « décoder le son nous-mêmes » et on relance au même endroit.
        val prefs = getSharedPreferences("lecteur", MODE_PRIVATE)
        creerLecteur(!prefs.getBoolean("son_decode", false), intent.getLongExtra("debut", 0))
        minuterie.postDelayed(signaler, 15_000)
    }

    private fun creerLecteur(passthrough: Boolean, debut: Long) {
        // Décodeurs de la box d'abord ; sinon FFmpeg décode le son (DTS, TrueHD…).
        val rendus = object : DefaultRenderersFactory(this) {
            @Suppress("DEPRECATION")
            override fun buildAudioSink(context: Context, enableFloatOutput: Boolean, enableAudioOutputPlaybackParams: Boolean): AudioSink? =
                if (passthrough) super.buildAudioSink(context, enableFloatOutput, enableAudioOutputPlaybackParams)
                // Sans « context » : sinon Media3 relit ce que la sortie HDMI prétend accepter (DTS…)
                // et ignore nos capacités. Ici : PCM seulement, Android mélange en stéréo si besoin.
                else DefaultAudioSink.Builder()
                    .setAudioCapabilities(AudioCapabilities.DEFAULT_AUDIO_CAPABILITIES)
                    .setEnableFloatOutput(enableFloatOutput)
                    .setEnableAudioTrackPlaybackParams(enableAudioOutputPlaybackParams)
                    .build()
        }
            .setEnableDecoderFallback(true)
            .setExtensionRendererMode(DefaultRenderersFactory.EXTENSION_RENDERER_MODE_ON)
        lecteur = ExoPlayer.Builder(this, rendus)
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
        vue.setShowNextButton(false)
        vue.setShowPreviousButton(false)
        vue.setControllerVisibilityListener(PlayerView.ControllerVisibilityListener { v ->
            findViewById<View>(R.id.entete).visibility = v
        })

        lecteur.addListener(object : Player.Listener {
            override fun onTracksChanged(tracks: Tracks) = reglerSousTitres(tracks)
            override fun onPlaybackStateChanged(etat: Int) {
                if (etat == Player.STATE_ENDED) terminer(true, null)
            }
            override fun onPlayerError(e: PlaybackException) {
                val sonRate = e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_INIT_FAILED ||
                    e.errorCode == PlaybackException.ERROR_CODE_AUDIO_TRACK_WRITE_FAILED
                if (sonRate && passthrough) {
                    getSharedPreferences("lecteur", MODE_PRIVATE).edit().putBoolean("son_decode", true).apply()
                    val ou = lecteur.currentPosition
                    lecteur.release()
                    pistesReglees = false
                    creerLecteur(false, ou)
                    return
                }
                terminer(false, e.errorCodeName + " : " + (e.message ?: ""))
            }
        })

        lecteur.setMediaItem(MediaItem.fromUri(intent.getStringExtra("url") ?: ""), debut)
        lecteur.prepare()
        lecteur.playWhenReady = true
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

    private fun envoyerPosition() {
        val d = lecteur.duration
        if (d <= 0 || fini) return
        MainActivity.canal?.invokeMethod("position", mapOf("position" to lecteur.currentPosition, "duree" to d))
    }

    private fun terminer(auBout: Boolean, erreur: String?) {
        if (fini) return
        fini = true
        val r = Intent()
        r.putExtra("position", lecteur.currentPosition)
        r.putExtra("duree", if (lecteur.duration > 0) lecteur.duration else 0L)
        r.putExtra("fini", auBout)
        if (erreur != null) r.putExtra("erreur", erreur)
        setResult(RESULT_OK, r)
        finish()
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.action == KeyEvent.ACTION_DOWN && !vue.isControllerFullyVisible) {
            when (event.keyCode) {
                // Barre cachée : ← → avancent / reculent tout de suite, OK met en pause et montre la barre.
                KeyEvent.KEYCODE_DPAD_LEFT -> { lecteur.seekBack(); vue.showController(); return true }
                KeyEvent.KEYCODE_DPAD_RIGHT -> { lecteur.seekForward(); vue.showController(); return true }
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
        if (vue.isControllerFullyVisible) { vue.hideController(); return }
        terminer(false, null)
    }

    override fun onPause() {
        super.onPause()
        lecteur.pause()
        envoyerPosition()
    }

    override fun onDestroy() {
        minuterie.removeCallbacks(signaler)
        if (!fini) terminer(false, null)
        lecteur.release()
        super.onDestroy()
    }
}
