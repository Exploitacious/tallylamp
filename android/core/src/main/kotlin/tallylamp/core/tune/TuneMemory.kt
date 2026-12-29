package tallylamp.core.tune

import kotlinx.serialization.Serializable
import tallylamp.core.wire.Beat
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target

/**
 * What the box itself remembers about playing, for each person who uses it: a few hundred bytes. It is written when something in it
 * has changed: with every channel, with what somebody does about a film until the house has heard it, and every 5 s while a program from
 * the past plays, because its place is kept nowhere else, or while the house is away.
 *
 * A write has to be whole or not at all (a new file, then a rename): the power may go at any moment. It must not hold up the caller. When
 * several come at once, only the newest counts.
 */
interface TuneMemory {
    fun read(who: String): Remembered?
    fun write(who: String, it: Remembered)
}

@Serializable
data class Remembered(
    val left: Left? = null,
    /** The last channel that was on, also when it was stopped: what the app comes up on. */
    val last: Card? = null,
    val previous: Card? = null,
    /** Newest first. */
    val recents: List<Card> = emptyList(),
    /** What was said about places and nobody heard, oldest first. */
    val unheard: List<Unheard> = emptyList(),
) {
    /** As it is written down. A channel that a PIN has opened says what is on; the box comes up before the house can say that it is locked again, and by then it says nothing. */
    internal fun plain(): Remembered {
        fun Card.plain() = if (lock.isEmpty() || on == null) this else copy(on = null)
        return copy(left = left?.let { it.copy(card = it.card.plain()) }, last = last?.plain(), previous = previous?.plain(), recents = recents.map { it.plain() })
    }
}

/** What was on when the app was left, went to sleep, or was ended by the system. */
@Serializable
data class Left(
    /** For a film without a second: that is the house's to know, and somebody may have watched on in another room. */
    val target: Target,
    val card: Card,
    /**
     * A channel that runs on without us: it always comes back. [Target.start] is set when they were watching from before; for a while that is
     * where it comes back, and later it is at now.
     */
    val live: Boolean,
    val paused: Boolean = false,
    /** When somebody last did something about a place on this screen. */
    val acted: Dated? = null,
    /** When this was written. */
    val at: Dated,
    /** Second of a film. It counts only where the house has no place: that keeps none of somebody who went to a scene and stopped there at once. */
    val pos: Double = 0.0,
)

/** The last word about a film that the house has not heard: where it was, and what they did. See [LastWords]. */
@Serializable
data class Unheard(
    val session: String,
    val beat: Beat,
    /** When it was said. */
    val at: Dated,
    /** When somebody had last done something about the place. */
    val acted: Dated? = null,
)

class MemoryOfNothing : TuneMemory {
    val people = HashMap<String, Remembered>()
    override fun read(who: String) = people[who]
    override fun write(who: String, it: Remembered) {
        people[who] = it
    }
}
