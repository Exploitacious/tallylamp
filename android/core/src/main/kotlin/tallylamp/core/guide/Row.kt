package tallylamp.core.guide

/** What a stretch of a row is: a program, a hole in the listings, a channel without any, or not here yet. */
enum class CellKind { PROGRAM, GAP, NO_LISTINGS, LOADING }

/** One stretch of a row. It is filled in place, so that drawing a frame asks for no memory. */
class Cell {
    var start = 0L
    var stop = 0L
    var kind = CellKind.LOADING
    var program: Program? = null

    fun set(start: Long, stop: Long, kind: CellKind, program: Program? = null) {
        this.start = start
        this.stop = stop
        this.kind = kind
        this.program = program
    }
}

/** Shorter holes than this are a provider rounding its times. */
private const val HOLE = 4 * 60L

/**
 * What is known of one channel's listings: its programs in order, none overlapping, and which blocks of
 * time have been read. Built when a page arrives; only read while drawing.
 */
class RowListings private constructor(
    private val programs: Array<Program>,
    private val starts: LongArray,
    private val stops: LongArray,
    private val blocks: LongArray,
) {
    /** The cell that holds [t]. Holes and unread parts are cut off at [lo] and [hi]. */
    fun cellAt(t: Long, lo: Long, hi: Long, out: Cell) {
        var a = 0
        var b = starts.size
        while (a < b) {
            val m = (a + b) ushr 1
            if (starts[m] <= t) a = m + 1 else b = m
        }
        val i = a - 1
        if (i >= 0 && t < stops[i]) {
            out.set(starts[i], stops[i], CellKind.PROGRAM, programs[i])
            return
        }
        var from = if (i >= 0) stops[i] else lo
        var to = if (i + 1 < starts.size) starts[i + 1] else hi
        val block = t.floorDiv(PAGE_SECONDS)
        var p = 0
        var q = blocks.size
        while (p < q) {
            val m = (p + q) ushr 1
            if (blocks[m] < block) p = m + 1 else q = m
        }
        val kind: CellKind
        if (p < blocks.size && blocks[p] == block) {
            var first = p
            while (first > 0 && blocks[first - 1] == blocks[first] - 1) first--
            var last = p
            while (last < blocks.size - 1 && blocks[last + 1] == blocks[last] + 1) last++
            from = maxOf(from, blocks[first] * PAGE_SECONDS)
            to = minOf(to, (blocks[last] + 1) * PAGE_SECONDS)
            kind = if (starts.isEmpty()) CellKind.NO_LISTINGS else CellKind.GAP
        } else {
            if (p > 0) from = maxOf(from, (blocks[p - 1] + 1) * PAGE_SECONDS)
            if (p < blocks.size) to = minOf(to, blocks[p] * PAGE_SECONDS)
            kind = CellKind.LOADING
        }
        // The cell always holds t, also for a t outside the guide: a walk along a row must get on.
        out.set(maxOf(from, minOf(lo, t)), minOf(to, maxOf(hi, t + 1)), kind)
    }

    companion object {
        /**
         * Puts together what the pages say about one channel. [read] are the blocks that were asked for,
         * [lists] their programs, the newest page first: a program two pages tell of is taken from the
         * newer one.
         */
        fun of(read: LongArray, lists: List<List<Program>>): RowListings {
            val all = ArrayList<Program>()
            for (list in lists) for (p in list) if (p.stop > p.start) all.add(p)
            all.sortBy { it.start } // stable: of two with one start the newer page's stays first
            val kept = ArrayList<Program>(all.size)
            val starts = LongArray(all.size)
            val stops = LongArray(all.size)
            var n = 0
            var lastStart = Long.MIN_VALUE
            for (p in all) {
                if (p.start == lastStart) continue
                lastStart = p.start
                var start = p.start
                if (n > 0) {
                    if (p.stop <= stops[n - 1]) continue // inside the one before
                    if (start < stops[n - 1]) start = stops[n - 1]
                    else if (start - stops[n - 1] < HOLE) stops[n - 1] = start
                }
                kept.add(p)
                starts[n] = start
                stops[n] = p.stop
                n++
            }
            val blocks = read.copyOf().also { it.sort() }
            return RowListings(kept.toTypedArray(), starts.copyOf(n), stops.copyOf(n), blocks)
        }
    }
}

/** What the cursor and the drawing read. [GuideStore] is the real one. */
interface Listings {
    /** How many channels the list has; 0 while nobody has said. */
    val total: Int
    val extent: Extent

    fun channel(index: Int): ChannelRow?

    /** The cell of a row that holds [t]. A row that has not come yet is one LOADING cell. */
    fun cellAt(index: Int, t: Long, out: Cell)

    /** The place of a channel among the rows that are here, the nearest to [near] first; -1 when not here. */
    fun indexOfKey(key: String, near: Int): Int

    fun indexOfNumber(number: Int): Int
}
