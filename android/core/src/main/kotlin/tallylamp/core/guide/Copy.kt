package tallylamp.core.guide

import tallylamp.core.wire.LockShut

/** From when a copy of a list is asked for, so that it fills whole pages of the guide. */
fun copyFrom(now: Long): Long = now.floorDiv(PAGE_SECONDS) * PAGE_SECONDS

/**
 * A whole list with its listings, cut into the pages the guide is held in, so that it can be written down and be on the screen before the network. What is on now comes first, and in that the rows around
 * [near]: a store that has no room for all of it keeps those.
 */
fun snapshotOf(page: GuidePage, scope: String, from: Long, to: Long, now: Long, tag: String = "", near: Int = 0): GuideSnapshot {
    val here = now.floorDiv(PAGE_SECONDS)
    val pages = ArrayList<SnapshotPage>()
    for (block in from.floorDiv(PAGE_SECONDS) until to.floorDiv(PAGE_SECONDS)) {
        val a = block * PAGE_SECONDS
        val b = a + PAGE_SECONDS
        for (r in 0 until (page.channels.size + PAGE_ROWS - 1) / PAGE_ROWS) {
            val rows = r * PAGE_ROWS until minOf((r + 1) * PAGE_ROWS, page.channels.size)
            pages += SnapshotPage(r, block, rows.map { page.channels[it] }, rows.map { i -> page.rows.getOrNull(i).orEmpty().filter { it.stop > a && it.start < b } })
        }
    }
    pages.sortWith(compareBy({ kotlin.math.abs(it.block - here) }, { kotlin.math.abs(it.rows - near / PAGE_ROWS) }))
    return GuideSnapshot(scope, now, page.channels.size, page.version, page.first, page.last, pages, tag = tag)
}

/** As it is written on the box, where a PIN has opened something: the rows of locked channels say "Locked" in it, as they do for whoever starts the app tomorrow before the house has answered. */
fun GuideSnapshot.veiled(): GuideSnapshot = copy(pages = pages.map { p ->
    if (p.channels.none { it.lock.isNotEmpty() }) p
    else p.copy(channels = p.channels.map { if (it.lock.isEmpty()) it else it.copy(lock = LockShut) }, programs = p.channels.indices.map { i -> if (p.channels[i].lock.isEmpty()) p.programs.getOrNull(i).orEmpty() else emptyList() })
})

/** A list that is here as a whole, and whose rows somebody can put in another order: favorites, and own lists. */
class WholeList(page: GuidePage, private val from: Long, private val to: Long) : Listings {
    private val channels = page.channels.toMutableList()
    private val rows: MutableList<RowListings> = LongArray(((to - from) / PAGE_SECONDS).toInt()) { from.floorDiv(PAGE_SECONDS) + it }.let { blocks ->
        MutableList(page.channels.size) { RowListings.of(blocks, listOf(page.rows.getOrNull(it).orEmpty())) }
    }
    override val total get() = channels.size
    override val extent = Extent(from, to)
    val keys: List<String> get() = channels.map { it.key }

    override fun channel(index: Int) = channels.getOrNull(index)
    override fun cellAt(index: Int, t: Long, out: Cell) {
        val row = rows.getOrNull(index)
        if (row == null) out.set(minOf(from, t), maxOf(to, t + 1), CellKind.LOADING) else row.cellAt(t, from, to, out)
    }

    override fun indexOfKey(key: String, near: Int) = channels.indexOfFirst { it.key == key }
    override fun indexOfNumber(number: Int) = channels.indexOfFirst { it.number == number }

    /** Takes a row out and puts it in at [to], which the others make room for. Where it ended up. */
    fun move(at: Int, to: Int): Int {
        if (at !in channels.indices) return at
        val end = to.coerceIn(0, channels.lastIndex)
        channels.add(end, channels.removeAt(at))
        rows.add(end, rows.removeAt(at))
        return end
    }
}

/**
 * The order of a list after somebody put what they saw of it in another one. What they did not see, such as a channel that the provider has lost for now, keeps its place.
 */
fun reordered(all: List<String>, shown: List<String>): List<String> {
    val seen = shown.toSet()
    val next = shown.filter { it in all }.iterator()
    return all.map { if (it in seen && next.hasNext()) next.next() else it }
}

/**
 * What Undo makes of a list as it is [now]: [moved], which one press put in or took out, are again as they were in [had], and whatever came, went or changed its place since stays like that. What comes back stands
 * behind the one it stood behind, as far as that is still there.
 */
fun putBack(now: List<String>, had: List<String>, moved: Collection<String>): List<String> {
    val these = moved.toHashSet()
    val were = had.toHashSet()
    val stays = now.filter { it !in these || it in were }
    val here = stays.toHashSet()
    val behind = HashMap<String?, MutableList<String>>()
    var last: String? = null
    for (key in had) if (key in here) last = key else if (key in these) behind.getOrPut(last) { ArrayList() } += key
    return behind[null].orEmpty() + stays.flatMap { listOf(it) + behind[it].orEmpty() }
}
