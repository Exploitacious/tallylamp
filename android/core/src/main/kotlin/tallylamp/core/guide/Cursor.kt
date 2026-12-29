package tallylamp.core.guide

/** What a move came to. Everything but MOVED is a reason to tell the person, and the cursor stayed. */
enum class Move {
    MOVED,
    NO_CHANNELS,
    FIRST_ROW,
    LAST_ROW,

    /** The channel keeps no past. */
    NO_CATCHUP,

    /** As far back as the channel's archive goes. A jump in time still moves there. */
    ARCHIVE_START,
    GUIDE_START,

    /** As far ahead as there are listings. A jump in time still moves there. */
    GUIDE_END,

    /** The channel is not among the rows that are here. */
    NOT_LOADED,
}

/** Held this long, Left and Right go a screenful at a time. */
private const val FAST_AFTER = 10

/**
 * Where somebody is in the guide: a channel and a moment. Up and Down keep the moment and land on what is
 * on then, so that a walk down and up again ends on the same programs. Only Left, Right and jumps change
 * the moment. Data that arrives late changes neither.
 *
 * Used from one thread.
 */
class GuideCursor(
    private val listings: Listings,
    private val wall: WallClock,
    private val clock: Clock,
) {
    var channel = 0
        private set
    var moment = clock.now()
        private set

    /** The moment is "now" and goes on with the clock. */
    var onNow = true
        private set

    /** How much time the view shows: what counts as a screenful. */
    var span = 3 * HOUR

    private var key: String? = null
    private val cell = Cell()
    private val probe = Cell()

    private val step: Long get() = maxOf(HALF_HOUR, span - HALF_HOUR)

    /** Puts the cursor on a channel at the present, as when the guide opens. */
    fun open(index: Int) {
        place(index.coerceIn(0, maxOf(0, listings.total - 1)))
        toNow()
    }

    /** Lets "now" go on; call it before drawing. */
    fun tick() {
        if (onNow) moment = clock.now()
    }

    /** The cell the cursor is on. */
    fun focus(out: Cell) {
        tick()
        listings.cellAt(channel, moment, out)
    }

    // ---- up and down ----

    /** Rows per step while Down or Up is held: it gets faster, up to a page. */
    fun stride(repeat: Int): Int = strideOf(repeat)

    /** [around]: from the last row on to the first, and back. Only with a press of its own: a key that is held stops at the end, or nobody would see that there is one. */
    fun down(repeat: Int = 0, around: Boolean = false): Move = rows(stride(repeat), around && repeat == 0)
    fun up(repeat: Int = 0, around: Boolean = false): Move = rows(-stride(repeat), around && repeat == 0)

    /** Moves by rows, to the first or last one when there are not that many, and from there [around] to the other end. */
    fun rows(delta: Int, around: Boolean = false): Move {
        tick()
        val total = listings.total
        if (total == 0) return Move.NO_CHANNELS
        val to = roundTo(channel, delta, total, around)
        if (to == channel) return if (delta < 0) Move.FIRST_ROW else Move.LAST_ROW
        place(to)
        return Move.MOVED
    }

    fun toChannel(index: Int): Move {
        val total = listings.total
        if (total == 0) return Move.NO_CHANNELS
        tick()
        place(index.coerceIn(0, total - 1))
        return Move.MOVED
    }

    fun toNumber(number: Int): Move {
        val at = listings.indexOfNumber(number)
        return if (at < 0) Move.NOT_LOADED else toChannel(at)
    }

    private fun place(index: Int) {
        channel = index
        key = listings.channel(index)?.key
    }

    // ---- through time ----

    fun toNow() {
        onNow = true
        moment = clock.now()
    }

    fun right(repeat: Int = 0): Move {
        tick()
        if (listings.total == 0) return Move.NO_CHANNELS
        listings.cellAt(channel, moment, cell)
        val within = long(cell) && moment + step < cell.stop
        var target = if (within) moment + step else cell.stop
        if (repeat >= FAST_AFTER) target = moment + step
        if (target >= listings.extent.to) return Move.GUIDE_END
        land(cell.start, target)
        return Move.MOVED
    }

    fun left(repeat: Int = 0): Move {
        tick()
        if (listings.total == 0) return Move.NO_CHANNELS
        val row = listings.channel(channel) ?: return Move.NOT_LOADED
        val floor = earliest(row)
        listings.cellAt(channel, moment, cell)
        val from = cell.start
        var target: Long
        var end = cell.stop // where the cell we go to ends
        if (long(cell) && moment > cell.start) {
            target = maxOf(cell.start, moment - step)
        } else {
            if (cell.start <= listings.extent.from) return tooEarly(row, floor)
            listings.cellAt(channel, cell.start - 1, cell)
            end = cell.stop
            target = if (long(cell)) maxOf(cell.start, cell.stop - step) else cell.start
        }
        if (repeat >= FAST_AFTER) {
            target = moment - step
            listings.cellAt(channel, maxOf(target, floor), cell)
            end = cell.stop
        }
        if (target < floor) {
            if (end <= floor) return tooEarly(row, floor)
            target = floor
        }
        if (target >= moment) return tooEarly(row, floor)
        land(from, target)
        return Move.MOVED
    }

    /** The same time on the wall, [days] later or earlier. */
    fun days(days: Int): Move {
        tick()
        return jump(wall.daysOn(moment, days))
    }

    /** The day that holds [t], at the time the cursor is at. */
    fun toDay(t: Long): Move {
        tick()
        val apart = Math.round((wall.midnight(t) - wall.midnight(moment)).toDouble() / DAY).toInt()
        return jump(wall.daysOn(moment, apart))
    }

    /** A time of day on the day the cursor is on. */
    fun toTime(hour: Int, minute: Int = 0): Move {
        tick()
        return jump(wall.timeOn(moment, hour, minute))
    }

    /** Goes to a moment, as far as the channel and the guide reach. */
    fun jump(t: Long): Move {
        tick()
        if (listings.total == 0) return Move.NO_CHANNELS
        val row = listings.channel(channel) ?: if (t < clock.now()) return Move.NOT_LOADED else null
        var target = minOf(t, listings.extent.to - 1)
        var said = if (t >= listings.extent.to) Move.GUIDE_END else Move.MOVED
        if (row != null) {
            val floor = earliest(row)
            if (target < floor) {
                said = tooEarly(row, floor)
                if (row.catchupDays == 0 || moment <= floor) return said
                target = floor
            }
        }
        if (target == moment) return said
        listings.cellAt(channel, moment, cell)
        land(cell.start, target)
        return said
    }

    /**
     * The earliest moment this channel can be gone back to: its archive, or else the start of what is on.
     */
    private fun earliest(row: ChannelRow): Long {
        val now = clock.now()
        if (row.catchupDays > 0) return maxOf(listings.extent.from, now - row.catchupDays * DAY)
        listings.cellAt(channel, now, probe)
        return if (probe.kind == CellKind.PROGRAM) probe.start else now
    }

    private fun tooEarly(row: ChannelRow, floor: Long): Move = when {
        row.catchupDays == 0 -> Move.NO_CATCHUP
        floor <= listings.extent.from -> Move.GUIDE_START
        else -> Move.ARCHIVE_START
    }

    private fun long(c: Cell): Boolean = c.kind == CellKind.LOADING || c.stop - c.start > span

    /**
     * Arrives at [target]. Passing now inside what is on, or coming onto its earlier part from another cell,
     * is being at now again: Up and Down then show what is on, not what was on when that program began.
     * The later part of a long program that is on stays where it was walked to.
     */
    private fun land(fromCell: Long, target: Long) {
        // One "now" per move: a second that passes in between must not read as having crossed it.
        val now = if (onNow) moment else clock.now()
        val crossed = if (moment < now) target >= now else moment > now && target <= now
        listings.cellAt(channel, target, probe)
        val onto = probe.start != fromCell && target <= now
        if ((onto || crossed) && now >= probe.start && now < probe.stop) {
            toNow()
            return
        }
        moment = target
        onNow = false
    }

    /**
     * After pages arrived: when the list itself changed and the channel under the cursor moved to another
     * row, goes with it. Returns how many rows, so that the view can move as far and nothing shifts on screen.
     */
    fun settle(): Int {
        val total = listings.total
        if (total == 0) return 0
        var moved = 0
        if (channel >= total) {
            moved = total - 1 - channel
            channel = total - 1
        }
        val here = listings.channel(channel) ?: return moved
        val mine = key
        if (mine != null && here.key != mine) {
            val at = listings.indexOfKey(mine, channel)
            if (at >= 0) {
                moved += at - channel
                channel = at
                return moved
            }
        }
        key = here.key
        return moved
    }
}
