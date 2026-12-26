package tallylamp.player

/**
 * How much to keep in memory. A box has a gigabyte free at best, and the pieces live in the app's own heap,
 * so channels are held at 64 MB. They seldom get there: there is only as much as has been on air. A film
 * is counted in bytes alone, because a minute of one can be ten times the size of a minute of another.
 */
internal class Buffering(private val heap: Long, private val pane: Boolean = false) {
    var live = true
    var ready = Ready.NORMAL

    // However much somebody wants to have ready, it never takes more than half of what the app may use.
    val most: Int get() = ((if (pane) 20L * MB else if (live) 64L * MB else (heap / 3).coerceIn(32L * MB, 112L * MB)) * ready.memory).toLong().coerceAtMost(maxOf(20L * MB, heap / 2)).toInt()

    fun more(bytes: Int, aheadUs: Long): Boolean =
        aheadUs < LEAST_US || bytes < most && aheadUs < if (live) 120_000_000 else 600_000_000

    /** The first pieces of a channel are 0.8 to 1 s long, so less than half of one is enough to begin with. */
    fun enough(aheadUs: Long, ranDry: Boolean, speed: Float): Boolean =
        aheadUs / speed >= if (ranDry) 1_500_000 * ready.afterDry else 350_000.0

    private companion object {
        const val MB = 1024 * 1024

        /** This much is always fetched, or a picture of enormous size would never begin. */
        const val LEAST_US = 1_000_000L
    }
}
