package tallylamp.core.tune

import kotlinx.coroutines.flow.Flow
import tallylamp.core.wire.Session

/**
 * What shows the picture: one for the life of the app, over Media3 in the app and a stand-in in the tests. The [Tuner] calls it on
 * its own thread, which in the app is the main one.
 *
 * Every time here is the server's: seconds of a film or a recording, and unix seconds of a channel or of a program from the past.
 * A player that counts from the start of its list works that out by itself, from the dates in the list.
 */
interface TunePlayer {
    val reports: Flow<PlayerReport>

    /** Shows something else. The last picture stays on the glass until the first one of this. */
    fun open(media: Media)
    fun play()
    fun pause()

    /** Goes to a place. False when that is not in the list the server gave: not yet, not any more, or never. */
    fun seek(to: Double): Boolean

    /** To the newest there is of a channel. */
    fun toEdge()

    /** Lets go of everything. [keepPicture]: the last picture stays, because words lie over it that say why it stands. */
    fun close(keepPicture: Boolean)

    /**
     * Where it is now; asked every second. Null while nothing is open or it cannot say, such as while it helps itself to a new decoder. A
     * place before the beginning means the same: it is not believed, and the last one that was known stays.
     */
    fun place(): PlayerPlace?
}

/** Something to show. [id] comes back in every report about it, so that a late word about the last one is not taken for this one. */
data class Media(
    val id: Long,
    val session: Session,
    /** Where to begin. Null: where the playlist says (EXT-X-START), which for a channel is the newest that plays without a break. */
    val start: Double?,
    /** False: it shows its first picture and waits. */
    val play: Boolean,
    /** Another picture of this screen played it until now, so what a player begins with is there already. */
    val stocked: Boolean = false,
)

/** [ahead] is seconds ready to play, [dropped] how many pictures were left out since it was opened. */
data class PlayerPlace(val at: Double, val ahead: Double = 0.0, val dropped: Int = 0)

sealed interface PlayerReport {
    val media: Long

    /** The first picture is on the glass. */
    data class Shown(override val media: Long) : PlayerReport

    /** It plays. */
    data class Moves(override val media: Long) : PlayerReport

    /** It would play and has nothing to play. */
    data class Starves(override val media: Long) : PlayerReport

    /** It is where it was sent with [TunePlayer.seek]. */
    data class Arrived(override val media: Long) : PlayerReport

    /**
     * It stands, and not because it was told to with [TunePlayer.pause]. [person]: somebody meant the picture with it, by a media key that
     * went through the system, by voice or from a phone's controls. Otherwise something took the sound, another app for one, and that says
     * nothing about where somebody wants to be.
     */
    data class Stood(override val media: Long, val person: Boolean) : PlayerReport

    /** The same for going on. When it is no person's doing it goes on only if it stood for the same reason. */
    data class WentOn(override val media: Long, val person: Boolean) : PlayerReport

    /** The list has become longer. */
    data class Grew(override val media: Long) : PlayerReport

    /** That was all of it. */
    data class Finished(override val media: Long) : PlayerReport

    /** It gave up, after all the patience that is the player's own. [detail] is for the log. */
    data class Broke(override val media: Long, val why: Broken, val detail: String = "") : PlayerReport
}

enum class Broken {
    /** Nobody answers. */
    NETWORK,

    /** The server says that the session is over: 410. */
    GONE,

    /** The server has nothing to give yet: 503. */
    NOT_READY,

    /** What it wanted next has left the reel: 404. */
    LEFT_BEHIND,

    /** This screen cannot decode it. */
    PICTURE,
}
