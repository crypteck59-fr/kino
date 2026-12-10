package fr.monlecteur.mon_lecteur

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.SinglePeriodTimeline

/**
 * Film converti à la volée par le serveur (son en Dolby Digital, ou ISO) : le flux arrive d'un
 * bout à l'autre sans possibilité de sauter dedans. Ce lecteur fait comme si : il annonce la durée
 * du film, et pour « aller à 42 min » il redemande le flux au serveur à partir de 42 min
 * (`&debut=`), en décalant l'heure affichée d'autant.
 */
@OptIn(UnstableApi::class)
class LecteurConverti(
    private val interne: ExoPlayer,
    private val adresse: String, // sans « debut »
    private val dureeMs: Long,
) : ForwardingPlayer(interne) {
    private var decalage = 0L

    fun ouvrir(depuisMs: Long) {
        decalage = depuisMs.coerceIn(0, maxOf(0, dureeMs - 1000))
        val sep = if (adresse.contains('?')) "&" else "?"
        val url = if (decalage > 0) "$adresse${sep}debut=${decalage / 1000.0}" else adresse
        interne.setMediaItem(MediaItem.fromUri(url))
        interne.prepare()
    }

    override fun getDuration() = dureeMs
    override fun getContentDuration() = dureeMs
    override fun getCurrentPosition() = (decalage + interne.currentPosition).coerceAtMost(dureeMs)
    override fun getContentPosition() = currentPosition
    override fun getBufferedPosition() = (decalage + interne.bufferedPosition).coerceAtMost(dureeMs)
    override fun getContentBufferedPosition() = bufferedPosition
    override fun isCurrentMediaItemSeekable() = true
    override fun isCurrentMediaItemLive() = false
    override fun isCurrentMediaItemDynamic() = false

    override fun getCurrentTimeline(): Timeline =
        SinglePeriodTimeline(dureeMs * 1000, true, false, false, null, interne.currentMediaItem ?: MediaItem.EMPTY)

    override fun getAvailableCommands(): Player.Commands = super.getAvailableCommands().buildUpon()
        .addAll(
            Player.COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM, Player.COMMAND_SEEK_BACK, Player.COMMAND_SEEK_FORWARD,
            Player.COMMAND_GET_TIMELINE, Player.COMMAND_SEEK_TO_DEFAULT_POSITION,
        ).build()

    override fun isCommandAvailable(command: Int) = availableCommands.contains(command)

    override fun seekTo(positionMs: Long) = ouvrir(positionMs)
    override fun seekTo(mediaItemIndex: Int, positionMs: Long) = ouvrir(positionMs)
    override fun seekToDefaultPosition() = ouvrir(0)
    override fun seekToDefaultPosition(mediaItemIndex: Int) = ouvrir(0)
    override fun seekBack() = ouvrir(currentPosition - interne.seekBackIncrement)
    override fun seekForward() = ouvrir(currentPosition + interne.seekForwardIncrement)

    companion object {
        const val INCONNU = C.TIME_UNSET
    }
}
