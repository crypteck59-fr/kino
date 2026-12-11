package fr.monlecteur.mon_lecteur

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.Format
import androidx.media3.common.Label
import androidx.media3.common.Player
import androidx.media3.common.TrackGroup
import androidx.media3.common.TrackSelectionOverride
import androidx.media3.common.TrackSelectionParameters
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import java.util.Locale

/**
 * Donne aux sous-titres des noms clairs dans le menu de la télé : « Français · Forcés »,
 * « Français · Complets », « Anglais · Complets SDH ». Les pistes renommées sont des copies : quand
 * on en choisit une, le choix est reporté sur la vraie piste du lecteur.
 */
@OptIn(UnstableApi::class)
class NomsPistes(base: Player) : ForwardingPlayer(base) {
    private var source: Tracks? = null
    private var renommees: Tracks = Tracks.EMPTY
    private val vraies = HashMap<TrackGroup, TrackGroup>()

    override fun getCurrentTracks(): Tracks {
        val t = super.getCurrentTracks()
        if (t !== source) {
            source = t
            vraies.clear()
            renommees = Tracks(t.groups.map { g ->
                if (g.type != C.TRACK_TYPE_TEXT) return@map g
                val orig = g.mediaTrackGroup
                val formats = Array(orig.length) { renommer(orig.getFormat(it)) }
                val copie = TrackGroup(orig.id, *formats)
                vraies[copie] = orig
                Tracks.Group(copie, g.isAdaptiveSupported,
                    IntArray(g.length) { g.getTrackSupport(it) }, BooleanArray(g.length) { g.isTrackSelected(it) })
            })
        }
        return renommees
    }

    override fun setTrackSelectionParameters(parameters: TrackSelectionParameters) {
        if (parameters.overrides.keys.none { vraies.containsKey(it) }) return super.setTrackSelectionParameters(parameters)
        val b = parameters.buildUpon().clearOverrides()
        for (o in parameters.overrides.values) {
            b.addOverride(TrackSelectionOverride(vraies[o.mediaTrackGroup] ?: o.mediaTrackGroup, o.trackIndices))
        }
        super.setTrackSelectionParameters(b.build())
    }

    companion object {
        fun nom(f: Format): String {
            val code = f.language
            var langue = if (code.isNullOrBlank() || code == "und") "" else
                Locale.forLanguageTag(code).getDisplayLanguage(Locale.FRENCH).replaceFirstChar { it.titlecase(Locale.FRENCH) }
            if (langue.isBlank() || langue.equals(code, true)) langue = if (code.isNullOrBlank() || code == "und") "Langue inconnue" else code
            val mots = (f.label ?: "").lowercase(Locale.ROOT).split(Regex("""[^\p{L}\p{N}]+""")).filter { it.isNotEmpty() }
            var force = f.selectionFlags and C.SELECTION_FLAG_FORCED != 0
            var sdh = f.roleFlags and (C.ROLE_FLAG_CAPTION or C.ROLE_FLAG_DESCRIBES_MUSIC_AND_SOUND) != 0
            val reste = mutableListOf<String>()
            val banals = setOf("full", "subs", "subtitles", "sous", "titres", "pour", "et", "default", "french", "francais",
                "français", "english", "anglais", "france", "pgs", "srt", "ass", "fr", "en", "fre", "fra", "eng", langue.lowercase(Locale.FRENCH))
            for (m in mots) when {
                m.startsWith("forc") -> force = true
                m == "sdh" || m == "cc" || m.startsWith("malentend") || m == "sourds" || m == "hearing" || m == "impaired" -> sdh = true
                m.startsWith("complet") || m in banals -> {}
                else -> reste += m
            }
            var n = "$langue · " + when {
                force -> "Forcés"
                sdh -> "Complets SDH"
                else -> "Complets"
            }
            if (reste.isNotEmpty()) {
                val r = reste.joinToString(" ")
                n += " · " + if (r.length <= 4) r.uppercase(Locale.FRENCH) else r.replaceFirstChar { it.titlecase(Locale.FRENCH) }
            }
            return n
        }

        private fun renommer(f: Format): Format {
            val n = nom(f)
            return f.buildUpon().setLanguage(null).setRoleFlags(0).setLabels(listOf(Label(null, n))).setLabel(n).build()
        }
    }
}
