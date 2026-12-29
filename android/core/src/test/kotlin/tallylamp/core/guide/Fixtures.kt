package tallylamp.core.guide

import java.util.TimeZone

val UTC: TimeZone = TimeZone.getTimeZone("UTC")

/** 2026-12-26 00:00:00 UTC, a Saturday. */
const val DAY0 = 1_798_243_200L

/** A time on that day ("20:10"), or days away from it ("-1 23:00"). */
fun at(text: String): Long {
    val parts = text.split(' ')
    val days = if (parts.size == 2) parts[0].toLong() else 0L
    val (h, m) = parts.last().split(':').map { it.toLong() }
    return DAY0 + days * DAY + h * HOUR + m * 60
}

class FakeClock(var time: Long) : Clock {
    override fun now() = time
}

/** Programs back to back: each start with its title, the last one ending at [until]. */
fun programs(vararg starts: Pair<String, String>, until: String): List<Program> =
    starts.mapIndexed { i, (start, title) ->
        Program(at(start), at(if (i + 1 < starts.size) starts[i + 1].first else until), title)
    }

fun channel(n: Int, catchup: Int = 0) = ChannelRow("c:$n", "Channel $n", number = n, catchupDays = catchup)

/** Listings that are all here, as far as [from] to [to]. */
class Table(
    private val channels: MutableList<ChannelRow>,
    lists: List<List<Program>>,
    from: Long = at("-3 00:00"),
    to: Long = at("4 00:00"),
) : Listings {
    override var extent = Extent(from, to)
    private val blocks = LongArray(((to - from) / PAGE_SECONDS).toInt()) { from.floorDiv(PAGE_SECONDS) + it }
    private val rows = lists.map { RowListings.of(blocks, listOf(it)) }.toMutableList<RowListings?>()

    override val total get() = channels.size
    override fun channel(index: Int) = channels.getOrNull(index)?.takeIf { rows[index] != null }

    override fun cellAt(index: Int, t: Long, out: Cell) {
        val row = rows.getOrNull(index)
        if (row == null) out.set(minOf(extent.from, t), maxOf(extent.to, t + 1), CellKind.LOADING)
        else row.cellAt(t, extent.from, extent.to, out)
    }

    override fun indexOfKey(key: String, near: Int) = channels.indexOfFirst { it.key == key }
    override fun indexOfNumber(number: Int) = channels.indexOfFirst { it.number == number }

    fun forget(index: Int) {
        rows[index] = null
    }
}

fun Listings.titleAt(index: Int, t: Long): String {
    val cell = Cell()
    cellAt(index, t, cell)
    return cell.program?.title ?: cell.kind.name
}

/** What the cursor is on, by title or kind. */
fun GuideCursor.on(): String {
    val cell = Cell()
    focus(cell)
    return cell.program?.title ?: cell.kind.name
}
