package tallylamp.core.guide

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlin.math.abs

/** A snapshot keeps this much time on both sides of now, in blocks. */
private const val SNAP_BEFORE = 1
private const val SNAP_AFTER = 2
private const val SNAP_PAGES = 24

/** A list may change a few times in a row while the house is reading its sources. */
private const val RESTLESS = 4

/** One page: [PAGE_ROWS] rows from row [rows] * PAGE_ROWS, for block [block] of the time. */
private data class PageKey(val rows: Int, val block: Long)

private class Held(
    val block: Long,
    var channels: List<ChannelRow>,
    var programs: List<List<Program>>,
    var version: Long,
    /** Read from the file or asked before a change: shown, and asked for again when wanted. */
    var stale: Boolean,
    var fetched: Long,
    var used: Long,
)

private class Group {
    val pages = ArrayList<Held>(4)
    val channels = arrayOfNulls<ChannelRow>(PAGE_ROWS)
    val rows = arrayOfNulls<RowListings>(PAGE_ROWS)

    fun of(block: Long): Held? {
        for (i in pages.indices) if (pages[i].block == block) return pages[i]
        return null
    }

    fun build() {
        pages.sortByDescending { it.fetched }
        for (i in 0 until PAGE_ROWS) {
            // The newest page says which channel is in this place; older ones count where they agree.
            val channel = pages.firstNotNullOfOrNull { it.channels.getOrNull(i) }
            channels[i] = channel
            rows[i] = channel?.let {
                val agree = pages.filter { p -> p.channels.getOrNull(i)?.key == channel.key }
                RowListings.of(
                    LongArray(agree.size) { k -> agree[k].block },
                    agree.map { p -> p.programs.getOrNull(i) ?: emptyList() },
                )
            }
        }
    }
}

/**
 * The guide of one list, in pages of 30 channels by 4 hours. It holds what has arrived, asks for what can
 * be seen and then for what the movement is heading to, one request for a page, calls back requests nobody
 * waits for anymore, and drops the pages used longest ago. Nothing that is here is taken away to be asked
 * again: an old page stays on screen until its successor has come.
 *
 * Confined to one thread: call it from the thread that [coroutines] runs on (the main thread in the app).
 * A frame's worth of calls ([look], [channel], [cellAt]) allocates nothing while the view stays on the same
 * pages.
 */
class GuideStore(
    val scope: String,
    private val source: GuideSource,
    private val coroutines: CoroutineScope,
    private val clock: Clock,
    private val wall: WallClock,
    /** Pages kept: 120 are about 900 channels for a whole evening. */
    private val keep: Int = 120,
    private val atOnce: Int = 3,
    private val retryMillis: Long = 4_000,
) : Listings {
    override var total = 0
        private set

    /** What the server last said the whole guide holds; 0 while it has not said. */
    private var first = 0L
    private var last = 0L

    /** [reach] as worked out for the half hour of the clock [reachHalf]. */
    private var reach = Extent(0, 0)
    private var reachHalf = Long.MIN_VALUE

    /**
     * How far the grid goes. It goes by the clock whenever it is read, not only when a page arrives: the app stays in
     * memory for days, and a box may learn the time after it started. A reach kept from the last page would in the end lie
     * behind the present, and nothing past it is ever asked for.
     */
    override val extent: Extent
        get() {
            val half = clock.now().floorDiv(HALF_HOUR)
            if (half != reachHalf) measure(half)
            return reach
        }

    /** The list is known: from the server, or from the file. */
    var ready = false
        private set

    /** Rises whenever anything that is drawn may have changed. */
    var revision = 0
        private set

    /** Why the last request failed; null once one has worked again. */
    var problem: Throwable? = null
        private set

    var onChange: (() -> Unit)? = null

    /** The list goes round: near one end the other one is asked for as well, so that it is there when somebody goes over. */
    var around = false

    val pageCount: Int get() = held
    val asking: Int get() = flights.size

    private val groups = ArrayList<Group?>()
    private var held = 0
    private var tick = 0L
    private var arrivals = 0L
    private var version = 0L
    private val flights = HashMap<PageKey, Job>()
    private var resting: Job? = null
    private var planning = false

    /** Answers in a row of which each named another state of the list. */
    private var restless = 0
    private var again = false

    // What was last looked at.
    private var row0 = 0
    private var row1 = 0
    private var t0 = 0L
    private var t1 = 0L
    private var dx = 0
    private var dy = 0
    private var looked = false
    private val seen = LongArray(12) { Long.MIN_VALUE }

    // ---- reading ----

    /** Nothing past the end of the list is read, also while an older, longer page still holds it. */
    private fun group(index: Int): Group? = if (index < 0 || index >= total) null else groups.getOrNull(index / PAGE_ROWS)

    override fun channel(index: Int): ChannelRow? = group(index)?.channels?.get(index % PAGE_ROWS)

    override fun cellAt(index: Int, t: Long, out: Cell) {
        val row = group(index)?.rows?.get(index % PAGE_ROWS)
        if (row == null) out.set(minOf(extent.from, t), maxOf(extent.to, t + 1), CellKind.LOADING)
        else row.cellAt(t, extent.from, extent.to, out)
    }

    override fun indexOfKey(key: String, near: Int): Int {
        var best = -1
        for (g in groups.indices) {
            val group = groups[g] ?: continue
            for (i in 0 until PAGE_ROWS) {
                val at = g * PAGE_ROWS + i
                if (at >= total || group.channels[i]?.key != key) continue
                if (best < 0 || abs(at - near) < abs(best - near)) best = at
            }
        }
        return best
    }

    override fun indexOfNumber(number: Int): Int {
        for (g in groups.indices) {
            val group = groups[g] ?: continue
            for (i in 0 until PAGE_ROWS) {
                val at = g * PAGE_ROWS + i
                if (at < total && group.channels[i]?.number == number) return at
            }
        }
        return -1
    }

    /**
     * The place of a channel number: among the rows that are here, else as the source tells it; null when
     * neither knows. Go there with [GuideCursor.toChannel]: the row reads as loading until [look] has brought
     * its page. Throws what the source throws.
     */
    suspend fun locate(number: Int): Int? {
        val here = indexOfNumber(number)
        if (here >= 0) return here
        val told = source.indexOf(scope, number)?.takeIf { it >= 0 } ?: return null
        // The source knows a longer list than the last page did. Without this the cursor would stop at the old last row.
        if (told >= total) {
            total = told + 1
            expire() // the list has changed: what is here is asked again, also the short page at its old end
            changed()
        }
        return told
    }

    // ---- asking ----

    /**
     * Says what is on screen: rows from [row0] until [row1], the time from [t0] until [t1], and which way
     * people are moving (-1, 0 or 1). Cheap enough for every frame.
     */
    fun look(row0: Int, row1: Int, t0: Long, t1: Long, dx: Int = 0, dy: Int = 0) {
        this.row0 = maxOf(0, row0)
        this.row1 = maxOf(this.row0 + 1, row1)
        this.t0 = t0
        this.t1 = maxOf(t0 + 1, t1)
        this.dx = dx
        this.dy = dy
        looked = true
        touch()
        val tall = this.row1 - this.row0
        val wide = this.t1 - this.t0
        var changed = see(0, (this.row0 / PAGE_ROWS).toLong())
        changed = see(1, ((this.row1 - 1) / PAGE_ROWS).toLong()) or changed
        changed = see(2, ((this.row0 - tall) / PAGE_ROWS).toLong()) or changed
        changed = see(3, ((this.row1 + tall - 1) / PAGE_ROWS).toLong()) or changed
        changed = see(4, t0.floorDiv(PAGE_SECONDS)) or changed
        changed = see(5, (this.t1 - 1).floorDiv(PAGE_SECONDS)) or changed
        changed = see(6, (t0 - wide).floorDiv(PAGE_SECONDS)) or changed
        changed = see(7, (this.t1 + wide - 1).floorDiv(PAGE_SECONDS)) or changed
        changed = see(8, dx.toLong()) or changed
        changed = see(9, dy.toLong()) or changed
        // The clock moves the reach: the same view may then hold pages that could not be asked for before.
        val far = extent
        changed = see(10, far.from) or changed
        changed = see(11, far.to) or changed
        if (changed) plan()
    }

    private fun see(i: Int, value: Long): Boolean {
        if (seen[i] == value) return false
        seen[i] = value
        return true
    }

    /** Marks what is in sight as used now. */
    private fun touch() {
        var r = row0 / PAGE_ROWS
        val lastRows = (row1 - 1) / PAGE_ROWS
        val lastBlock = (t1 - 1).floorDiv(PAGE_SECONDS)
        while (r <= lastRows) {
            val group = groups.getOrNull(r)
            if (group != null) {
                for (i in group.pages.indices) {
                    val page = group.pages[i]
                    if (page.block >= t0.floorDiv(PAGE_SECONDS) && page.block <= lastBlock) page.used = ++tick
                }
            }
            r++
        }
    }

    /** The pages wanted now, each with how much it is wanted: 0 is on screen. */
    private fun wanted(): LinkedHashMap<PageKey, Int> {
        val out = LinkedHashMap<PageKey, Int>()
        val tall = row1 - row0
        val wide = t1 - t0
        val most = if (ready) total else Int.MAX_VALUE
        fun add(r0: Int, r1: Int, from: Long, to: Long, rank: Int) {
            val firstRow = maxOf(0, r0)
            val lastRow = minOf(most, r1) - 1
            val a = maxOf(extent.from, from)
            val b = minOf(extent.to, to)
            if (lastRow < firstRow || b <= a) return
            for (r in firstRow / PAGE_ROWS..lastRow / PAGE_ROWS) {
                for (block in a.floorDiv(PAGE_SECONDS)..(b - 1).floorDiv(PAGE_SECONDS)) {
                    val key = PageKey(r, block)
                    if (key !in out) out[key] = rank
                }
            }
        }
        add(row0, row1, t0, t1, 0)
        if (!ready) return out // one question first: it says how many there are
        if (dy > 0) add(row1, row1 + tall, t0, t1, 1)
        if (dy < 0) add(row0 - tall, row0, t0, t1, 1)
        if (dx > 0) add(row0, row1, t1, t1 + wide, 1)
        if (dx < 0) add(row0, row1, t0 - wide, t0, 1)
        add(row0 - tall, row1 + tall, t0, t1, 2)
        add(row0, row1, t0 - wide / 2, t1 + wide, 2)
        if (around && row0 < tall) add(total - tall, total, t0, t1, 3)
        if (around && row1 + tall > total) add(0, tall, t0, t1, 3)
        return out
    }

    private fun missing(key: PageKey): Boolean {
        val page = groups.getOrNull(key.rows)?.of(key.block) ?: return true
        return page.stale || page.version != version
    }

    private fun plan() {
        if (planning) {
            again = true
            return
        }
        planning = true
        try {
            do {
                again = false
                planOnce()
            } while (again)
        } finally {
            planning = false
        }
    }

    private fun planOnce() {
        if (!looked) return
        val wanted = wanted()
        val flying = flights.entries.iterator()
        while (flying.hasNext()) {
            val (key, job) = flying.next()
            if (key !in wanted) {
                flying.remove()
                job.cancel()
            }
        }
        if (resting != null) return
        val next = wanted.entries.filter { it.key !in flights && missing(it.key) }.sortedBy { it.value }
        for ((key, rank) in next) {
            // What is on screen does not queue behind what was asked for ahead of it.
            if (rank > 0 && flights.size >= atOnce) break
            ask(key)
        }
    }

    private fun ask(key: PageKey) {
        val job = coroutines.launch(start = CoroutineStart.LAZY) {
            try {
                val from = key.block * PAGE_SECONDS
                val page = source.page(
                    PageRequest(scope, key.rows * PAGE_ROWS, PAGE_ROWS, from, from + PAGE_SECONDS),
                )
                ensureActive()
                // An answer for other rows would leave these missing, and they would be asked again at once, for ever.
                check(page.offset == key.rows * PAGE_ROWS || key.rows * PAGE_ROWS >= page.total) {
                    "asked for rows from ${key.rows * PAGE_ROWS}, answered from ${page.offset}"
                }
                flights.remove(key)
                problem = null
                take(key, page)
            } catch (e: Exception) {
                ensureActive() // called back by us: nothing failed
                // A source's own time limit also arrives as a cancellation; while we are not cancelled it is a failure.
                flights.remove(key)
                problem = e
                rest()
                changed()
            }
            plan()
        }
        flights[key] = job
        job.start()
    }

    private fun rest(millis: Long = retryMillis) {
        if (resting != null) return
        val job = coroutines.launch(start = CoroutineStart.LAZY) {
            delay(millis)
            resting = null
            plan()
        }
        resting = job
        job.start()
    }

    /** Asks again at once after a failure. */
    fun retry() {
        resting?.cancel()
        resting = null
        problem = null
        plan()
    }

    /** What a PIN had opened has shut again: those channels stay where they are and lose what was told of them, at once. Everything is asked anew. */
    fun shut() {
        var had = false
        for (g in groups) {
            val pages = g?.pages ?: continue
            for (p in pages) {
                if (p.channels.none { it.lock == ChannelRow.OPEN }) continue
                p.programs = p.channels.indices.map { i -> if (p.channels[i].lock == ChannelRow.OPEN) emptyList() else p.programs.getOrNull(i).orEmpty() }
                p.channels = p.channels.map { if (it.lock == ChannelRow.OPEN) it.copy(lock = ChannelRow.SHUT) else it }
                had = true
            }
            g.build()
        }
        expire()
        if (had) changed()
    }

    /** What is here is old (the server said the guide changed): it stays, and what is in sight is asked again. */
    fun expire() {
        for (g in groups) g?.pages?.forEach { it.stale = true }
        for (job in flights.values) job.cancel() // asked before the change
        flights.clear()
        if (total == 0) ready = false
        plan()
    }

    /** Nobody looks at the guide anymore: what was asked for is called back. What is here stays. */
    fun close() {
        for (job in flights.values) job.cancel()
        flights.clear()
        resting?.cancel()
        resting = null
        looked = false
        seen.fill(Long.MIN_VALUE)
    }

    // ---- how far it reaches ----

    private fun measure(half: Long) {
        reachHalf = half
        val start = half * HALF_HOUR
        val next = wall.extent(start, first, last)
        // Once somebody sees the grid its start stays where it is: moving it would move everything. A start further back
        // than the guide ever goes is left over from a clock that was wrong.
        val from = if (ready && reach.from >= wall.oldest(start)) minOf(reach.from, next.from) else next.from
        // The end as the end of this half hour would have it, so that it is never short of what now needs while it is kept.
        reach = Extent(from, wall.extent(start + HALF_HOUR, first, last).to)
    }

    // ---- arriving ----

    private fun changed() {
        revision++
        onChange?.invoke()
    }

    private fun take(key: PageKey, page: GuidePage) {
        // Each makes the ones before it old, so that they are asked for again. A house whose list never comes to rest is asked now and then, and not as fast as it can answer.
        restless = if (ready && page.version != version) restless + 1 else 0
        if (restless > RESTLESS) rest(retryMillis * (restless - RESTLESS).coerceAtMost(8))
        version = page.version
        size(maxOf(0, page.total)) // there is no list of less than nothing, whatever somebody says
        if (page.first > 0 || page.last > 0) {
            first = page.first
            last = page.last
            measure(clock.now().floorDiv(HALF_HOUR))
        }
        ready = true
        // Past the end of the list the server answers from the end, with nothing. An empty page inside the list
        // is kept all the same: it was answered, and is not asked again.
        if (key.rows * PAGE_ROWS < page.total) put(key, page.channels, page.rows, page.version, stale = false)
        changed()
    }

    private fun size(next: Int) {
        if (next < total) {
            val keepGroups = (next + PAGE_ROWS - 1) / PAGE_ROWS
            while (groups.size > keepGroups) {
                held -= groups.removeAt(groups.size - 1)?.pages?.size ?: 0
            }
        }
        total = next
    }

    private fun put(key: PageKey, channels: List<ChannelRow>, programs: List<List<Program>>, of: Long, stale: Boolean) {
        while (groups.size <= key.rows) groups.add(null)
        val group = groups[key.rows] ?: Group().also { groups[key.rows] = it }
        var page = group.of(key.block)
        if (page == null) {
            page = Held(key.block, channels, programs, of, stale, ++arrivals, ++tick)
            group.pages.add(page)
            held++
        } else {
            page.channels = channels
            page.programs = programs
            page.version = of
            page.stale = stale
            page.fetched = ++arrivals
            page.used = ++tick
        }
        var moved = false
        for (i in channels.indices) {
            val before = group.channels.getOrNull(i)
            if (before != null && before.key != channels[i].key) moved = true
        }
        group.build()
        // The list itself changed: old pages elsewhere may hold channels in places they have left.
        if (moved) dropOld(key.rows)
        trim()
    }

    private fun dropOld(except: Int) {
        val visible = row0 / PAGE_ROWS..(row1 - 1) / PAGE_ROWS
        for (g in groups.indices) {
            val group = groups[g] ?: continue
            if (g == except || g in visible) continue
            val before = group.pages.size
            group.pages.removeAll { it.version != version }
            held -= before - group.pages.size
            if (group.pages.isEmpty()) groups[g] = null else if (group.pages.size != before) group.build()
        }
    }

    private fun trim() {
        while (held > keep) {
            var from = -1
            var oldest: Held? = null
            for (g in groups.indices) {
                val pages = groups[g]?.pages ?: continue
                for (i in pages.indices) {
                    if (oldest == null || pages[i].used < oldest.used) {
                        oldest = pages[i]
                        from = g
                    }
                }
            }
            val group = groups[from] ?: return
            group.pages.remove(oldest)
            held--
            if (group.pages.isEmpty()) groups[from] = null else group.build()
        }
    }

    // ---- the file ----

    /** The pages around now, the ones used last first, for [GuideFile] to write. */
    fun snapshot(): GuideSnapshot {
        val now = clock.now()
        val block = now.floorDiv(PAGE_SECONDS)
        val pages = ArrayList<Pair<Int, Held>>()
        for (g in groups.indices) {
            for (p in groups[g]?.pages ?: continue) {
                if (p.block >= block - SNAP_BEFORE && p.block <= block + SNAP_AFTER) pages.add(g to p)
            }
        }
        pages.sortByDescending { it.second.used }
        return GuideSnapshot(
            scope = scope,
            savedAt = now,
            total = total,
            version = version,
            first = first,
            last = last,
            pages = pages.take(SNAP_PAGES).map { (g, p) -> SnapshotPage(g, p.block, p.channels, p.programs) },
        )
    }

    /**
     * Puts a saved guide on screen before the network answers. Every page of it counts as old. Nothing
     * that already came from the server is replaced.
     */
    fun restore(saved: GuideSnapshot) {
        if (saved.scope != scope || saved.total <= 0) return
        val now = clock.now()
        val oldest = now.floorDiv(PAGE_SECONDS) - SNAP_BEFORE - 1
        val pages = saved.pages.filter { it.block >= oldest && it.rows >= 0 && it.rows * PAGE_ROWS < saved.total }
        if (pages.isEmpty()) return
        if (!ready) {
            total = saved.total
            version = saved.version
            first = saved.first
            last = saved.last
            measure(now.floorDiv(HALF_HOUR))
            ready = true
        }
        // Oldest first, so that the ones used last are the last to be dropped.
        for (p in pages.asReversed()) {
            if (p.rows * PAGE_ROWS >= total || groups.getOrNull(p.rows)?.of(p.block) != null) continue
            put(PageKey(p.rows, p.block), p.channels, p.programs, saved.version, stale = true)
        }
        changed()
        plan()
    }
}
