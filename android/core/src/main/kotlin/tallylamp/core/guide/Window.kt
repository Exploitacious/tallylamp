package tallylamp.core.guide

import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.floor
import tallylamp.core.words.Say

/** Cells the frame has room for before it grows. */
private const val CELLS = 320
private const val ROWS = 32
private const val TICKS = 32

/** How fast a scroll closes on its target: a third of the way is left after this long. */
private const val EASE_MILLIS = 90.0

/** Further away than this many screens, a scroll starts near its target instead of running all the way. */
private const val FAR = 1.5

/** A row of the grid as it is to be drawn. */
class GuideRowBox {
    var index = 0
    var y = 0f
    var channel: ChannelRow? = null
    var focused = false

    /** Its cells are cells[firstCell] until cells[firstCell + cellCount]. */
    var firstCell = 0
    var cellCount = 0
}

/** One cell as it is to be drawn, in pixels of the program area. */
class GuideCellBox {
    var row = 0
    var x = 0f
    var width = 0f
    var y = 0f

    /** Where it would begin and end if the area had no edges; the title goes by these. */
    var fullStart = 0f
    var fullEnd = 0f
    var start = 0L
    var stop = 0L
    var kind = CellKind.LOADING
    var program: Program? = null
    var focused = false
    var past = false

    /** The provider's archive has it, from its start or from where the archive begins. */
    var replayable = false

    /** How much of it is over, 0 to 1, for what is on now; -1 for everything else. */
    var progress = -1f
    var cutLeft = false
    var cutRight = false

    /**
     * Where a title of this width begins. It stays at the left edge while its long program runs off it,
     * and leaves with the program's end instead of being squeezed away.
     */
    fun titleX(textWidth: Float, pad: Float): Float =
        minOf(maxOf(fullStart, 0f), maxOf(fullStart, fullEnd - textWidth - 2 * pad)) + pad
}

/**
 * Everything one frame of the guide draws. Made once and filled again for every frame, so that drawing
 * asks for no memory.
 */
class GuideFrame {
    val rows = Array(ROWS) { GuideRowBox() }
    var rowCount = 0
    var cells = Array(CELLS) { GuideCellBox() }
        private set
    var cellCount = 0

    /** Where the line of the present stands; NaN when it is out of sight. */
    var nowX = Float.NaN

    /** The half hours in sight and where they stand, for the ruler. */
    val tickTimes = LongArray(TICKS)
    val tickXs = FloatArray(TICKS)
    var tickCount = 0

    internal val cell = Cell()

    internal fun next(): GuideCellBox {
        if (cellCount == cells.size) {
            val old = cells
            cells = Array(old.size * 2) { if (it < old.size) old[it] else GuideCellBox() }
        }
        return cells[cellCount++]
    }
}

/**
 * What is visible: which rows, how much time, and where a scroll is on its way to. The app gives it the
 * size of the program area in pixels, tells it to [follow] the cursor after a move, [advance]s it on
 * every frame and lets it [layout] one.
 */
class GuideViewport(private val wall: WallClock) {
    private var width = 0f
    private var height = 0f
    private var rowHeight = 1f
    private var minCell = 0f

    /** How much time is across the screen. */
    var span = 3 * HOUR
        private set

    /** The time at the left edge and the row at the top, as drawn now. */
    var left = 0.0
        private set
    var top = 0f
        private set

    var targetLeft = 0L
        private set
    var targetTop = 0
        private set

    private var placed = false
    private val cell = Cell()

    /** The cursor last followed: while it is on now, the hours go on with it. */
    private var followed: GuideCursor? = null

    /** Where the hours of the present began when they were last set. */
    private var nowLeft = 0L

    val pixelsPerSecond: Float get() = if (span > 0) width / span else 0f

    val rowPixels: Float get() = rowHeight

    /** Rows that fit whole. */
    val fullRows: Int get() = maxOf(1, (height / rowHeight + 0.01f).toInt()) // seven rows of a seventh each are seven

    fun size(width: Float, height: Float, rowHeight: Float, minCell: Float) {
        this.width = width
        this.height = height
        this.rowHeight = maxOf(1f, rowHeight)
        this.minCell = minCell
    }

    /** Shows [hours] across the screen; the cursor's moment stays where it is on screen. */
    fun zoom(hours: Int, cursor: GuideCursor) {
        val next = hours.coerceIn(1, 12) * HOUR
        val share = ((cursor.moment - targetLeft).toDouble() / span).coerceIn(0.0, 1.0)
        span = next
        cursor.span = next
        // On now the view is that of now at any width. Kept by its share it lost half an hour at every look at the groups, which stand beside fewer hours.
        if (cursor.onNow) nowLeft = hoursOfNow(cursor.moment)
        targetLeft = if (cursor.onNow) nowLeft else wall.floorHalf(cursor.moment - (share * next).toLong())
        left = targetLeft.toDouble()
    }

    /**
     * Moves the targets so that the cursor is in sight. [sideways] says that the move was through time:
     * up and down never move the hours, or what is beside the cursor would jump.
     */
    fun follow(cursor: GuideCursor, listings: Listings, sideways: Boolean) {
        val total = listings.total
        val full = fullRows
        val margin = if (full > 2) 1 else 0
        var row = targetTop
        if (cursor.channel < row + margin) row = cursor.channel - margin
        if (cursor.channel > row + full - 1 - margin) row = cursor.channel - full + 1 + margin
        targetTop = row.coerceIn(0, maxOf(0, total - full))

        followed = cursor
        val m = cursor.moment
        // The first time there is no view to keep: it begins at the moment.
        if (!placed) targetLeft = wall.floorHalf(m)
        if (cursor.onNow) {
            nowLeft = hoursOfNow(m)
            targetLeft = nowLeft
        } else if (sideways) {
            listings.cellAt(cursor.channel, m, cell)
            if (cell.stop - cell.start <= span) {
                if (cell.start < targetLeft) targetLeft = wall.floorHalf(cell.start)
                else if (cell.stop > targetLeft + span) {
                    targetLeft = minOf(wall.ceilHalf(cell.stop - span), wall.floorHalf(cell.start))
                }
            } else if (m < targetLeft || m > targetLeft + span - HALF_HOUR) {
                targetLeft = wall.floorHalf(m)
            }
        }
        if (m < targetLeft || m >= targetLeft + span) targetLeft = wall.floorHalf(m)
        if (!placed) snap()
    }

    /** The cursor's row in the middle, where the list is long enough, and at once: for a list that has just opened. */
    fun center(cursor: GuideCursor, listings: Listings) {
        targetTop = (cursor.channel - fullRows / 2).coerceIn(0, maxOf(0, listings.total - fullRows))
        snap()
    }

    /** The cursor's channel moved by so many rows because the list changed: nothing moves on screen. */
    fun shift(rows: Int) {
        targetTop = maxOf(0, targetTop + rows)
        top = maxOf(0f, top + rows)
    }

    fun snap() {
        left = targetLeft.toDouble()
        top = targetTop.toFloat()
        placed = true
    }

    /** The view of now begins with the half hour that is running, or the one before while it has only begun. */
    private fun hoursOfNow(moment: Long) = wall.floorHalf(moment - 600)

    /** Left open, the line of the present would walk off the screen: with each new half hour the view of now goes on. */
    private fun roll() {
        val cursor = followed ?: return
        if (!cursor.onNow) return
        cursor.tick()
        val due = hoursOfNow(cursor.moment)
        if (due == nowLeft) return
        nowLeft = due
        targetLeft = due
    }

    /**
     * One step of a smooth scroll. True while there is still something to move. Call it on every frame, and at least once
     * a minute while nothing moves: it is also what takes the hours along with the time. Say the targets to
     * [GuideStore.look] on every frame too, so that the hours rolled into are asked for.
     */
    fun advance(millis: Long): Boolean {
        roll()
        val rest = exp(-millis / EASE_MILLIS)
        val dx = targetLeft - left
        if (abs(dx) > span * FAR) left = targetLeft - (if (dx > 0) span else -span) * 0.5
        left = targetLeft - (targetLeft - left) * rest
        if (abs(targetLeft - left) * pixelsPerSecond < 0.5) left = targetLeft.toDouble()

        val full = fullRows
        val dy = targetTop - top
        if (abs(dy) > full * FAR) top = targetTop - (if (dy > 0) full else -full) * 0.5f
        top = (targetTop - (targetTop - top) * rest).toFloat()
        if (abs(targetTop - top) * rowHeight < 0.5f) top = targetTop.toFloat()
        return left != targetLeft.toDouble() || top != targetTop.toFloat()
    }

    /** Fills [frame] with the rows and cells in sight. It allocates nothing. */
    fun layout(listings: Listings, cursor: GuideCursor, now: Long, frame: GuideFrame) {
        frame.rowCount = 0
        frame.cellCount = 0
        val pps = pixelsPerSecond
        val extent = listings.extent
        val from = maxOf(floor(left).toLong(), extent.from)
        val until = minOf((left + span).toLong() + 1, extent.to)
        var index = maxOf(0, top.toInt())
        val total = listings.total
        while (index < total && frame.rowCount < frame.rows.size) {
            val y = (index - top) * rowHeight
            if (y >= height) break
            val row = frame.rows[frame.rowCount++]
            row.index = index
            row.y = y
            row.channel = listings.channel(index)
            row.focused = index == cursor.channel
            row.firstCell = frame.cellCount
            cells(listings, cursor, now, frame, row, from, until, pps)
            row.cellCount = frame.cellCount - row.firstCell
            index++
        }

        val x = ((now - left) * pps).toFloat()
        frame.nowX = if (x >= 0f && x <= width) x else Float.NaN

        frame.tickCount = 0
        var t = wall.ceilHalf(from)
        while (t < until && frame.tickCount < frame.tickTimes.size) {
            frame.tickTimes[frame.tickCount] = t
            frame.tickXs[frame.tickCount] = ((t - left) * pps).toFloat()
            frame.tickCount++
            t += HALF_HOUR
        }
    }

    private fun cells(
        listings: Listings,
        cursor: GuideCursor,
        now: Long,
        frame: GuideFrame,
        row: GuideRowBox,
        from: Long,
        until: Long,
        pps: Float,
    ) {
        val cell = frame.cell
        val days = row.channel?.catchupDays ?: 0
        var t = from
        // The end of the cell before, as it would be with no edges: short cells push the ones after them.
        var edge = -Float.MAX_VALUE
        while (t < until) {
            listings.cellAt(row.index, t, cell)
            val focused = row.focused && cursor.moment >= cell.start && cursor.moment < cell.stop
            val natural = ((cell.start - left) * pps).toFloat()
            var start = maxOf(natural, edge)
            // Short cells before it never push the cell of the cursor off the screen.
            if (focused && natural < width) start = minOf(start, width - minCell)
            val end = maxOf(((cell.stop - left) * pps).toFloat(), start + minCell)
            edge = end
            val x = maxOf(start, 0f)
            val right = minOf(end, width)
            if (right > x) {
                val box = frame.next()
                box.row = row.index
                box.y = row.y
                box.x = x
                box.width = right - x
                box.fullStart = start
                box.fullEnd = end
                box.start = cell.start
                box.stop = cell.stop
                box.kind = cell.kind
                box.program = cell.program
                box.focused = focused
                box.past = cell.stop <= now
                box.replayable = cell.kind == CellKind.PROGRAM && days > 0 && cell.start < now && cell.stop > now - days * DAY
                box.progress = if (cell.kind == CellKind.PROGRAM && cell.start <= now && now < cell.stop) {
                    (now - cell.start).toFloat() / (cell.stop - cell.start)
                } else {
                    -1f
                }
                box.cutLeft = start < 0f
                box.cutRight = end > width
            }
            t = cell.stop
            // Nothing more fits, unless the cursor's cell is still to come.
            if (edge >= width && !(row.focused && cursor.moment >= t)) break
        }
    }
}
