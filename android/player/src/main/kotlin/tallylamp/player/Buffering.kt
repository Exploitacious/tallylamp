package tallylamp.player

/**
 * How much to keep in memory. A box has a gigabyte free at best, and the pieces live in the app's own heap,
 * so channels are held at 64 MB. They seldom get there: there is only as much as has been on air. A film
 * is counted in bytes alone, because a minute of one can be ten times the size of a minute of another.
 *
 * Several pictures share what there is: half of the heap for all of them, whatever somebody has chosen, because the guide, the pages and their posters live in the other half. [panes]: small ones there
 * are beside the main one now. Those have a fixed size, and the main one gives way for them.
 */
internal class Buffering(private val heap: Long, private val pane: Boolean = false, private val panes: () -> Int = { 0 }) {
    var live = true
    var ready = Ready.NORMAL

    // However much somebody wants to have ready, it never takes more than half of what the app may use. A small one has what it needs to go on, and no more of it for who likes a lot.
    val most: Int
        get() = if (pane) (SMALL * minOf(1.0, ready.memory)).toInt()
        else ((if (live) 64L * MB else (heap / 3).coerceIn(32L * MB, 112L * MB)) * ready.memory).toLong().coerceAtMost(maxOf(SMALL, heap / 2 - panes() * SMALL)).toInt()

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
        const val SMALL = 20L * MB
        const val BACK_US = 30_000_000L

        /** This much is always fetched, or a picture of enormous size would never begin. */
        const val LEAST_US = 1_000_000L
    }
}
