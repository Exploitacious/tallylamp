package tallylamp.core.remind

import kotlinx.serialization.Serializable
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Then
import tallylamp.core.wire.Line
import tallylamp.core.wire.Reminder
import tallylamp.core.words.Say

/** What somebody did about a reminder on this TV. The house does not know of it: it has the reminder until its program begins. */
@Serializable
enum class Did {
    /** Not now, or it was watched. It is over. */
    DONE,

    /** They were told, and want to be told once more as it begins. */
    AGAIN,

    /** It was on the screen, and nobody said a word. */
    SHOWN,
}

/** What the box keeps, so that it rings also when the app was closed or the box has just started: the list of whoever is on this screen, and what was done about it. */
@Serializable
data class Remembered(val person: String = "", val list: List<Kept> = emptyList(), val did: Map<String, Did> = emptyMap()) {
    /** [Reminder] with the name and the look of its channel, which nobody can look up in the middle of the night. */
    @Serializable
    data class Kept(val key: String, val channel: String, val start: Long, val title: String, val before: Int, val channelName: String = "", val logo: String = "", val plate: String = "", val hue: String = "") {
        val at get() = start - before * 60L
    }

    /** The house's list is the truth, with one exception: it drops a reminder as its program begins, which is just when it matters here. */
    fun with(person: String, now: Long, there: List<Kept>): Remembered {
        val had = if (person == this.person) list.filter { h -> h.start <= now && now - h.start < LATE && there.none { it.key == h.key } } else emptyList()
        val all = (had + there).sortedBy { it.start }
        return Remembered(person, all, if (person == this.person) did.filterKeys { key -> all.any { it.key == key } } else emptyMap())
    }

    fun did(key: String, what: Did) = copy(did = did + (key to what))
}

/** A reminder is of no use when its program has been on for longer than this, in seconds. */
const val LATE = 10 * 60L

/** A card for the screen. It leaves at [until]; when nobody has said anything by then, the channel changes if [switches], and [then] is what is noted about it. */
data class Due(val of: Remembered.Kept, val until: Long, val switches: Boolean, val then: Did)

/**
 * When a TV has to say something about what somebody wants to be reminded of. A card comes so many minutes before and stays for a while. When the TV may change the channel by itself it does that
 * as the program begins and not minutes before: then a second card stands there for the last seconds, in which it can be stopped. A box that was asleep or off at the moment tells it as soon as it
 * is back, for as long as that is of use.
 */
class Reminding(settings: Settings, private val has: Remembered) {
    private val stays = settings[All.Recordings.seconds].toLong()
    private val switches = settings[All.Recordings.then] == Then.SWITCH

    /** From when on the next card of it is due; null when there is none any more. */
    private fun from(r: Remembered.Kept): Long? = when (has.did[r.key]) {
        null -> r.at
        Did.SHOWN -> if (switches) r.start - stays else null
        Did.AGAIN -> if (switches) r.start - stays else r.start
        Did.DONE -> null
    }

    /** What to put on the screen now. Of two the one that begins first goes first. */
    fun due(now: Long): Due? {
        val r = has.list.filter { r -> now < r.start + LATE && from(r)?.let { now >= it } == true }.minByOrNull { it.start } ?: return null
        val second = has.did[r.key] != null
        val until = if (second && switches && r.start - now > stays / 3) r.start else now + stays
        val last = second || until >= r.start
        return Due(r, until, switches && last, if (last || !switches) Did.DONE else Did.SHOWN)
    }

    /** When to look again. */
    fun next(now: Long): Long? = has.list.mapNotNull(::from).filter { it > now }.minOrNull()
}

/**
 * Whether the TV may change to [channel] by itself without stopping anybody: the line is free, or nobody is on it but this screen, or it shows that channel already. Where the house cannot see
 * who else is on it, it may: that is how it always is there.
 */
fun mayChange(line: Line?, screen: String, channel: String): Boolean = when {
    line == null || line.state != "busy" -> line != null
    line.card?.key == channel -> true
    else -> line.use == "fetch" || line.mine && line.viewers.isNotEmpty() && line.viewers.all { it.screen == screen }
}

/**
 * What somebody is told when the house has taken their reminder: the moment it really alerts them. One that is nearer than its warning alerts them at once, and saying "5 minutes before" would promise a moment that is gone.
 */
fun alertSays(title: String, start: Long, before: Int, now: Long, says: Say): String {
    val at = start - before * 60L
    return when {
        start <= now -> "$title is starting now."
        before == 0 -> "You'll be reminded at ${says.on(start, now)}, when $title starts."
        at <= now -> "$title starts in ${Say.span(start - now)}, so you're reminded right away."
        else -> "You'll be reminded at ${says.on(at, now)}, ${Say.span(before * 60L)} before $title."
    }
}

/** "Harbor Derby starts in 5 minutes". */
fun says(title: String, start: Long, now: Long): String = when {
    start - now >= 45 -> "$title starts in ${Say.span(start - now)}"
    now - start < 60 -> "$title starts now"
    else -> "$title has started"
}
