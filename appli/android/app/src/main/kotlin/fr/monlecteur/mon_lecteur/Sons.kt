package fr.monlecteur.mon_lecteur

import android.content.Context
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.audio.AudioCapabilities

/**
 * Formats de son que cet appareil n'arrive pas à envoyer tels quels (retenus après un échec).
 * Ils sont alors décodés par la box ; et l'appli demande au serveur de convertir le son
 * en Dolby Digital quand c'est possible (« dts », « truehd »… → « ac3 »).
 */
@OptIn(UnstableApi::class)
object Sons {
    private const val CLE = "sons_refuses"

    // famille d'encodages → nom (celui de ffprobe, que l'appli connaît)
    private val familles = mapOf(
        "dts" to listOf(C.ENCODING_DTS, C.ENCODING_DTS_HD, C.ENCODING_DTS_UHD_P2),
        "truehd" to listOf(C.ENCODING_DOLBY_TRUEHD),
        "eac3" to listOf(C.ENCODING_E_AC3, C.ENCODING_E_AC3_JOC),
        "ac3" to listOf(C.ENCODING_AC3),
        "ac4" to listOf(C.ENCODING_AC4),
    )

    fun refuses(ctx: Context): Set<String> {
        val p = ctx.getSharedPreferences("lecteur", Context.MODE_PRIVATE)
        val l = p.getStringSet(CLE, emptySet())!!.toMutableSet()
        if (p.getBoolean("son_decode", false)) l.add("dts") // ancienne version (0.5.4)
        return l
    }

    /** Retient le format qui vient d'échouer ; false s'il était déjà refusé (rien à réessayer). */
    fun refuser(ctx: Context, format: Format): Boolean {
        val enc = MimeTypes.getEncoding(format.sampleMimeType ?: return false, format.codecs)
        val nom = familles.entries.firstOrNull { enc in it.value }?.key ?: return false
        val l = refuses(ctx)
        if (nom in l) return false
        ctx.getSharedPreferences("lecteur", Context.MODE_PRIVATE).edit()
            .putStringSet(CLE, l + nom).remove("son_decode").apply()
        return true
    }

    /**
     * Dernier recours, quand la sortie refuse encore un son sans qu'on sache lequel : tout sera décodé
     * par la box (« pcm » dans la liste). false si c'était déjà le cas (rien à réessayer).
     */
    fun toutDecoder(ctx: Context): Boolean {
        val l = refuses(ctx)
        if (TOUT in l) return false
        ctx.getSharedPreferences("lecteur", Context.MODE_PRIVATE).edit()
            .putStringSet(CLE, l + TOUT).remove("son_decode").apply()
        return true
    }

    private const val TOUT = "pcm"

    @Suppress("DEPRECATION")
    fun capacites(ctx: Context, refuses: Set<String>): AudioCapabilities {
        val sortie = AudioCapabilities.getCapabilities(ctx)
        if (TOUT in refuses) return AudioCapabilities(intArrayOf(C.ENCODING_PCM_16BIT), sortie.maxChannelCount)
        val interdits = refuses.flatMap { familles[it] ?: emptyList() }.toSet()
        val gardes = (familles.values.flatten() + C.ENCODING_PCM_16BIT)
            .filter { it == C.ENCODING_PCM_16BIT || (sortie.supportsEncoding(it) && it !in interdits) }
        return AudioCapabilities(gardes.toIntArray(), sortie.maxChannelCount)
    }
}
