package tallylamp.core.tune

import kotlinx.serialization.Serializable

/** Two clocks: one for how long something takes, and one for what is written down and read again after the box was off. */
interface TuneClock {
    /** Milliseconds that only ever go forward, also while the box sleeps. On Android: SystemClock.elapsedRealtime, and no other. */
    val now: Long

    /**
     * Unix milliseconds. Nothing in here goes by them where it can help it: somebody can set that clock, and a box that was without power
     * comes up with any time at all, until it hears the right one minutes later.
     */
    val wall: Long

    object System : TuneClock {
        override val now get() = java.lang.System.nanoTime() / 1_000_000
        override val wall get() = java.lang.System.currentTimeMillis()
    }
}

/** When something was, in unix milliseconds, as it is written down. [house]: by the clock of the house, and not by the box's own. */
@Serializable
data class Dated(val unix: Long, val house: Boolean = false)

/**
 * What time it is by the house, as soon as it has said so. A pause from yesterday must not become one from a moment ago because the box
 * believes it is still yesterday: it would count for more than what somebody has done elsewhere since.
 */
internal class HouseTime(private val clock: TuneClock) {
    private var ahead: Long? = null // of [TuneClock.now]

    val sure get() = ahead != null

    fun told(seconds: Long) {
        ahead = seconds * 1000 - clock.now
    }

    val unix: Long get() = ahead?.let { it + clock.now } ?: clock.wall

    /** A moment by [TuneClock.now], to be written down. */
    fun date(at: Long) = Dated(unix - (clock.now - at), sure)

    /**
     * The same way back. What the house dated is a guess until it has said what time it is now. The box's own dates go by its own clock, and
     * nobody knows when that was, which is null, when that clock now says a time before them.
     */
    fun then(d: Dated): Long? {
        val since = (if (d.house) unix else clock.wall) - d.unix
        return if (since < 0 && !d.house) null else clock.now - maxOf(0L, since)
    }
}
