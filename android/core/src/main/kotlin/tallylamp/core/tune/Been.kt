package tallylamp.core.tune

import kotlinx.coroutines.Job
import tallylamp.core.wire.Card

/** How they came to a channel, which decides whether it is worth coming back to. */
internal enum class By { PICK, PASSING, PREVIOUS }

/** The channels somebody has been on: the one before this, the recent ones, and the last. */
internal class Been(private val desk: Desk, private val settings: () -> TuneSettings, private val changed: () -> Unit) {
    var previous: Card?
        get() = trail.firstOrNull()
        set(it) {
            if (it != null) trail = (listOf(it) + trail.filter { c -> c.key != it.key }).take(TRAIL)
        }

    /** The last ones somebody was on, newest first. More than one, for whoever comes back to the last of them by another way than its key: a look at the next channel, and back. */
    private var trail: List<Card> = emptyList()
    var recents: List<Card> = emptyList()
        private set

    /** Also after it was stopped. */
    var last: Card? = null
        private set
    private var counting: Pair<String, Job>? = null // the channel that is on, until it counts
    private var counted: String? = null

    fun read(it: Remembered?) {
        stopCounting()
        trail = listOfNotNull(it?.previous)
        recents = it?.recents.orEmpty()
        last = it?.last
    }

    /** From one thing to another. [stood]: the one that is left had a picture, and was not only passed with the arrows. */
    fun leaves(old: Card, stood: Boolean, to: By) {
        if (isChannel(old) && (stood || counted == old.key || to == By.PREVIOUS)) previous = old
    }

    fun on(card: Card) {
        if (counting?.first != card.key) stopCounting()
        if (card.kind == "channel") last = card // a game is over tomorrow
    }

    /** It has a picture. */
    fun count(card: Card) {
        if (!isChannel(card) || counting?.first == card.key || counted == card.key) return
        stopCounting()
        counting = card.key to desk.later(settings().countsAfter) {
            counting = null
            counted = card.key
            recents = (listOf(card) + recents.filter { it.key != card.key }).take(settings().recents)
            changed()
        }
    }

    fun stopCounting() {
        counting?.second?.cancel()
        counting = null
        counted = null
    }

    /** The one to go back to from [here]. Where nobody knows any more which that was, one that was on for a while. */
    fun before(here: String?): Card? = trail.firstOrNull { it.key != here } ?: recents.firstOrNull { it.key != here }

    /** Channels of which one may be in a list, for somebody who is somewhere else: the last first. */
    val all get() = (listOfNotNull(last) + trail + recents).distinctBy { it.key }

    /** Everything that is remembered of a channel, said anew by [how]. */
    fun veil(how: (Card) -> Card) {
        trail = trail.map(how)
        recents = recents.map(how)
        last = last?.let(how)
    }

    fun forget(key: String) {
        recents = recents.filter { it.key != key }
        changed()
    }

    private companion object {
        const val TRAIL = 4
    }
}

internal fun isChannel(c: Card) = c.kind == "channel" || c.kind == "event"
