package tallylamp.core.watch

import tallylamp.core.tune.TunerState

/** The rows of the bar, from the top of the screen to its bottom. */
enum class BarRow {
    /** The line of time: Left and Right skip. */
    TIME,

    /** Play, back, ahead and so on. */
    PLAY,

    /** The guide, and the channels somebody has been on. */
    RECENTS,

    /** The round buttons. */
    BUTTONS,
}

/** What lies over the picture. Lists, sheets and questions are not in here: they have the keys to themselves. */
enum class Shows { NOTHING, BANNER, BAR }

enum class Way { UP, DOWN, LEFT, RIGHT }

/** What is in a row: whether each of its things [can] be pressed now, as Live cannot on a channel that is live, and which has the focus when somebody comes to it for the [first] time. */
data class Things(val can: List<Boolean>, val first: Int = 0)

/**
 * What lies over the picture, and what of it has the focus. It is a value that a key turns into the next one, so what a press does is known before anything is drawn, and is the same on
 * every box.
 */
data class Over(
    val shows: Shows = Shows.NOTHING,
    val row: BarRow = BarRow.RECENTS,
    private val was: Map<BarRow, Int> = emptyMap(),
    /** Somebody asked what is on, so the arrows look at other channels until it leaves. After a channel change they change it again. */
    val asked: Boolean = false,
    /** The round button that somebody has picked up to put it elsewhere, by its id. */
    val carries: String? = null,
) {
    /** What has the focus in [row]. */
    fun at(row: BarRow = this.row): Int = was[row] ?: 0

    fun banner(asked: Boolean = false) = if (shows == Shows.BAR) this else copy(shows = Shows.BANNER, asked = asked)

    /** [at]: what has the focus in it. A row that was open a moment ago begins there all the same: what a key opens is always the same. */
    fun bar(row: BarRow, at: Int = 0) = Over(Shows.BAR, row, was + (row to at))

    fun gone() = Over()

    /** One step. [rows] are those there are, with what can be pressed in each. */
    fun moved(way: Way, rows: Map<BarRow, Things>): Over {
        val open = BarRow.entries.filter { rows[it]?.let { r -> it == BarRow.TIME || r.can.any { can -> can } } == true }
        return when (way) {
            Way.UP -> open.lastOrNull { it < row }?.let { to(it, rows) } ?: this
            Way.DOWN -> open.firstOrNull { it > row }?.let { to(it, rows) } ?: this
            Way.LEFT -> rows[row]?.let { r -> (at() - 1 downTo 0).firstOrNull { r.can.getOrElse(it) { false } } }?.let { copy(was = was + (row to it)) } ?: this
            Way.RIGHT -> rows[row]?.let { r -> (at() + 1..r.can.lastIndex).firstOrNull { r.can[it] } }?.let { copy(was = was + (row to it)) } ?: this
        }
    }

    /** What had the focus may be gone, or cannot be pressed any more: the nearest has it then. A row with nothing left in it is left for the nearest one that has something. */
    fun settled(rows: Map<BarRow, Things>): Over {
        if (shows != Shows.BAR) return this
        val open = rows.keys.filter { it == BarRow.TIME || rows.getValue(it).can.any { can -> can } }
        if (row !in open) return open.minByOrNull { kotlin.math.abs(it.ordinal - row.ordinal) }?.let { to(it, rows) } ?: this
        val r = rows.getValue(row).can
        if (row == BarRow.TIME || r.getOrElse(at()) { false }) return this
        val next = r.indices.filter { r[it] }.minByOrNull { kotlin.math.abs(it - at()) } ?: return this
        return copy(was = was + (row to next))
    }

    private fun to(next: BarRow, rows: Map<BarRow, Things>) = copy(row = next, was = if (next in was) was else was + (next to (rows[next]?.first ?: 0)), carries = null).settled(rows)
}

/** The tiles of the bar: the channel before this one, then the others somebody has been on. The present one is not among them: nobody goes where they are. */
fun recentsOf(s: TunerState): List<tallylamp.core.wire.Card> {
    val here = s.card?.key
    return (listOfNotNull(s.previous) + s.recents).filter { it.key != here }.distinctBy { it.key }
}
