package tallylamp.core.pictures

import java.time.OffsetDateTime
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import tallylamp.core.house.HouseClient
import tallylamp.core.house.orNull
import tallylamp.core.settings.Corner
import tallylamp.core.watch.Way
import tallylamp.core.wire.Beside
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

/** What can be done with one picture among several, or with the small one in a corner. */
enum class PictureDo {
    /** Alone on the whole screen; Back leads to the others again. */
    FULL,

    /** The small one and the large one change places. */
    SWAP,
    SOUND, SOUND_GOES, PAUSE, LIVE, LARGER, SMALLER, MOVE, CHANGE, SIDE_BY_SIDE, ADD, CLOSE,
}

data class PictureEntry(val does: PictureDo, val label: String, val note: String = "")

/** How things stand with the one a menu is about. */
data class PictureNow(
    /** How many there are. */
    val of: Int,
    val hasSound: Boolean,
    val paused: Boolean,
    /** It is a channel, and behind what is on now. */
    val behind: Boolean = false,
    /** On the page of several: it is the large one among small ones. In the corner: the larger of the two sizes. */
    val large: Boolean = false,
    /** The sound goes along with the ring. */
    val follows: Boolean = false,
)

object PictureMenu {
    /** Of a picture among several. */
    fun tile(p: PictureNow): List<PictureEntry> = listOfNotNull(
        PictureEntry(PictureDo.FULL, "Full screen", if (p.of > 1) "Back returns here" else ""),
        PictureEntry(PictureDo.SOUND, "Audio from this one").takeIf { !p.hasSound },
        PictureEntry(PictureDo.SOUND_GOES, if (p.follows) "Keep audio where it is" else "Audio follows the highlight").takeIf { p.of > 1 },
        PictureEntry(PictureDo.PAUSE, if (p.paused) "Resume" else "Pause"),
        PictureEntry(PictureDo.LIVE, "Back to live").takeIf { p.behind },
        (if (p.large) PictureEntry(PictureDo.SMALLER, "Make all the same size") else PictureEntry(PictureDo.LARGER, "Larger", "The others move to the side")).takeIf { p.of > 1 },
        PictureEntry(PictureDo.CHANGE, "Show something else"),
        PictureEntry(PictureDo.ADD, "Add a picture").takeIf { p.of < Tiles.MOST },
        PictureEntry(PictureDo.CLOSE, "Close this one").takeIf { p.of > 1 },
    )

    /** Of the small one over the full picture. */
    fun corner(p: PictureNow): List<PictureEntry> = listOf(
        PictureEntry(PictureDo.SWAP, "Swap with the main picture"),
        PictureEntry(PictureDo.SOUND, if (p.hasSound) "Audio from the main picture" else "Audio from this one"),
        PictureEntry(PictureDo.PAUSE, if (p.paused) "Resume" else "Pause"),
        if (p.large) PictureEntry(PictureDo.SMALLER, "Smaller") else PictureEntry(PictureDo.LARGER, "Larger"),
        PictureEntry(PictureDo.MOVE, "Move to another corner", "The arrow buttons do this too"),
        PictureEntry(PictureDo.CHANGE, "Show something else"),
        PictureEntry(PictureDo.SIDE_BY_SIDE, "Multiview", "Up to four side by side"),
        PictureEntry(PictureDo.FULL, "Watch only this one", "The main picture stops"),
        PictureEntry(PictureDo.CLOSE, "Close"),
    )
}

/** The corners the small picture can stand in, clockwise. */
val CORNERS = listOf(Corner.TOP_LEFT, Corner.TOP_RIGHT, Corner.BOTTOM_RIGHT, Corner.BOTTOM_LEFT)

/** To the corner an arrow points to. The same one when it stands there already. */
fun Corner.moved(way: Way): Corner {
    val left = this == Corner.TOP_LEFT || this == Corner.BOTTOM_LEFT
    val top = this == Corner.TOP_LEFT || this == Corner.TOP_RIGHT
    val toLeft = if (way == Way.LEFT) true else if (way == Way.RIGHT) false else left
    val toTop = if (way == Way.UP) true else if (way == Way.DOWN) false else top
    return if (toTop) if (toLeft) Corner.TOP_LEFT else Corner.TOP_RIGHT else if (toLeft) Corner.BOTTOM_LEFT else Corner.BOTTOM_RIGHT
}

/**
 * What can stand beside, with its hours on this screen's clock: the server writes them on the household's, and sends the moments too (docs/API.md, "Times in sentences"). [says] and [now] are this screen's.
 */
fun Beside.written(says: Say, now: Long): Beside = copy(rows = rows.map { r -> r.copy(cards = r.cards.map { it.copy(sub = says.written(it.subTimed, it.sub, now)) }) })

/**
 * Whether [c] can stand beside what is on, as the house has said of it ([Beside]): it is among what that offers, or it is a channel and one may still come in. So nothing is offered that would be refused.
 * What is on already is not put beside itself. What is locked can stand there as anywhere: the pad asks for the PIN.
 */
fun standsBeside(b: Beside?, c: Card, on: Set<String>): Target? {
    if (b == null || b.full.isNotEmpty() || c.key in on) return null
    val start = c.play?.start ?: 0L
    val there = b.rows.flatMap { it.cards }.mapNotNull { x -> x.play }
    // A stretch on the disk holds many programs: one of them is there when all of it is.
    there.firstOrNull { it.key == (c.play?.key ?: c.key) && (start == 0L && it.start == 0L || start > 0 && start >= it.start - EARLY && (c.play?.stop ?: 0) in 1..it.stop + EARLY) }?.let { return if (start > 0) c.play else it }
    return if (b.free && c.kind == "channel" && start == 0L) c.play ?: Target(c.key) else null
}

/** Seconds that a disk may lack of a beginning or an end without anybody minding. */
private const val EARLY = 60L

/** A picture of the last set: what it showed, what that is called, and whether it was the one that was heard or the large one. */
data class Kept(val target: Target, val title: String, val kind: String = "", val heard: Boolean = false, val large: Boolean = false)

/** The last set of pictures as this TV keeps it for each person: one line of text for each. */
object LastSet {
    fun write(all: List<Kept>): List<String> = all.map { k ->
        val marks = (if (k.heard) "h" else "") + (if (k.large) "l" else "")
        listOf(k.target.key, "${k.target.start}", "${k.target.stop}", k.target.source, k.kind, k.title, marks).joinToString("|") { it.replace("%", "%25").replace("|", "%7C") }
    }

    /** What cannot be read is as if it had never been there. */
    fun read(lines: List<String>): List<Kept> = lines.mapNotNull { line ->
        val p = line.split('|').map { it.replace("%7C", "|").replace("%25", "%") }
        if (p.size != 7 || p[0].isEmpty()) return@mapNotNull null
        Kept(Target(p[0], start = p[1].toLongOrNull() ?: return@mapNotNull null, stop = p[2].toLongOrNull() ?: return@mapNotNull null, source = p[3]), p[5], p[4], 'h' in p[6], 'l' in p[6])
    }

    /** A line for each: in one sentence a long set is cut off, and then nobody knows what comes back. */
    fun say(all: List<Kept>): String = all.map { it.title }.filter { it.isNotEmpty() }.joinToString("\n")

    /**
     * What of a kept set may be named to whoever is on the screen now, and can still be played, as the house says at this moment: not what is gone, not for them or locked, and not what it does not
     * say. With fewer than two left there is no set. [now] is in unix seconds.
     */
    suspend fun there(all: List<Kept>, house: HouseClient, now: Long): List<Kept> = coroutineScope {
        all.map { async { there(it, house, now) } }.awaitAll().filterNotNull().takeIf { it.size > 1 }.orEmpty()
    }

    private suspend fun there(k: Kept, house: HouseClient, now: Long): Kept? {
        val key = k.target.key
        val card = when (key.substringBefore(':')) {
            "c" -> house.channel(key).orNull()?.takeIf { it.has(k.target, now) }?.card
            "e" -> return k.takeIf { house.games(on = "now").orNull()?.events.orEmpty().any { it.key == key } } // one that is on locked channels alone is not listed
            "r" -> house.recordings().orNull()?.firstOrNull { it.card.key == key }?.card
            else -> house.title(key.substringBefore('/')).orNull()?.card
        }
        if (card == null || card.lock == LockShut) return null
        return if (card.kind == "channel") k.copy(title = card.title) else k // as it is called now
    }

    /** Whether the hours of it that were kept are still to be had: on the disk, or from the provider's catch-up. */
    private fun ChannelDetail.has(t: Target, now: Long): Boolean {
        fun unix(at: String) = OffsetDateTime.parse(at).toEpochSecond()
        return t.start == 0L || t.start > now - channel.catchup * 86_400L || reel.any { unix(it.to) > t.start && (t.stop == 0L || unix(it.from) < t.stop) }
    }
}
