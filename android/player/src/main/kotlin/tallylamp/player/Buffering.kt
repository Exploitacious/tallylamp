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

    private var held = 0
    private var ahead = 0L

    /**
     * How much of what was played stays, when [playedUs] of it is there now: half a minute, and never more than a third of the memory. What a second of it weighs is told by all that is there.
     */
    fun keepsUs(playedUs: Long): Long {
        if (pane) return 0
        val seconds = (ahead + playedUs) / 1e6
        val weighs = if (seconds > 1) held / seconds else return playedUs.coerceAtMost(BACK_US)
        return if (weighs <= 0) BACK_US else (most / 3 / weighs * 1e6).toLong().coerceAtMost(BACK_US)
    }

    fun more(bytes: Int, aheadUs: Long): Boolean {
        held = bytes
        ahead = aheadUs
        return aheadUs < LEAST_US || bytes < most && aheadUs < if (live) 120_000_000 else 600_000_000
    }

    /** The first pieces of a channel are 0.8 to 1 s long, so less than half of one is enough to begin with. */
    fun enough(aheadUs: Long, ranDry: Boolean, speed: Float): Boolean =
        aheadUs / speed >= if (ranDry) 1_500_000 * ready.afterDry else 350_000.0

    private companion object {
        const val MB = 1024 * 1024
        const val BACK_US = 30_000_000L

        /** This much is always fetched, or a picture of enormous size would never begin. */
        const val LEAST_US = 1_000_000L
    }
}
