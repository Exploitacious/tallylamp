package tallylamp.player

/**
 * When the first picture of a channel begins to move. Most senders give the first ten seconds at once, and then it moves as soon as they are here. A few give theirs as it plays, or slower
 * than that for the first seconds: a picture that moves at once would stand still again two seconds later, which is what people notice. So it stands a little longer in the beginning, for as long
 * as it takes until what is still missing by then is here, and then goes on without a break.
 *
 * Asked on the player's own thread, told from the main one.
 */
internal class Beginning(private val now: () -> Long) {
    private var waits = false
    private var since = NEVER
    private var had = 0L

    // It comes in pieces, and right after one it looks as if it came twice as fast. So the last one is counted by half.
    private var seen = 0L
    private var grew = 0L
    private var before = 0L

    /** It comes in slower than it plays: every little helps, and the clock may run a trace slower for a while. */
    @get:Synchronized
    var slow = false
        private set

    /** Something else is on from here. */
    @Synchronized
    fun opens() {
        waits = true
        since = NEVER
        seen = 0
        slow = false
    }

    /** Somebody went somewhere, or it is nothing that comes in as it plays: it moves as soon as it can. */
    @Synchronized
    fun over() {
        waits = false
        slow = false
    }

    /** Whether [aheadUs], which is here and not played, carries it through. */
    @Synchronized
    fun enough(aheadUs: Long): Boolean {
        if (!waits) return true
        if (aheadUs <= 0) return false
        val t = now()
        if (since == NEVER) since = t
        val waited = t - since
        // The house had something in stock when it was asked, and that is here in no time. How fast the rest comes is seen only after it.
        if (waited < A_LOOK) had = aheadUs
        if (aheadUs > seen) {
            if (t - grew > ONE_PIECE) before = seen
            grew = t
            seen = aheadUs
        }
        // Seconds that come in with every second.
        val rate = if (waited > A_LOOK) (aheadUs - had - (aheadUs - maxOf(before, had)) / 2) / 1000.0 / (waited - A_LOOK) else 0.0
        // It has to last until the end of the slow beginning, and over the longest gap between two pieces.
        val need = ((1 - rate).coerceIn(0.0, 1.0) * (SLOW_FOR - waited).coerceAtLeast(0)).toLong() * 1000 + A_PIECE
        val quick = aheadUs >= PLENTY && waited < STOCKED || waited >= A_MOMENT && aheadUs >= ENOUGH && rate >= 2
        val begins = quick || waited >= A_WHILE && aheadUs >= need || waited >= MOST
        if (begins) {
            waits = false
            slow = !quick && rate < 1.1
        }
        return begins
    }

    companion object {
        private const val NEVER = Long.MIN_VALUE

        /** Microseconds: what no slow sender has here so soon, and as much as the longest usual piece has. */
        private const val PLENTY = 4_000_000L

        /** The same once it is seen that it comes twice as fast as it plays. */
        private const val ENOUGH = 2_500_000L
        private const val A_MOMENT = 800L // ms, or one piece says too much
        private const val A_PIECE = 2_000_000L

        /** Milliseconds: until what the house had in stock is here, for a small picture and for a large one; how long a slow beginning lasts; and how long a first picture stands at the very most. */
        private const val A_LOOK = 300L
        private const val STOCKED = 1200L

        /** So long it takes to say how fast something comes that comes in pieces of a second or two. */
        private const val A_WHILE = 1500L

        /** What comes in with less than this between it belongs to one piece. */
        private const val ONE_PIECE = 200L
        private const val SLOW_FOR = 8000L
        private const val MOST = 5000L

        /** Slower than this is heard in music, and slower than nothing is not heard at all. */
        const val A_TRACE = 0.97f

        /** Seconds in hand with which it has caught up. */
        const val CAUGHT_UP = 5.0
    }
}
