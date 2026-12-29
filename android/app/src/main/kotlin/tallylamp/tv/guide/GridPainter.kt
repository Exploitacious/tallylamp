package tallylamp.tv.guide

import android.util.SparseArray
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.style.ResolvedTextDirection
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import tallylamp.core.guide.logosShown
import tallylamp.core.guide.CellKind
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.GuideCellBox
import tallylamp.core.guide.GuideGrid
import tallylamp.core.guide.GuideRowBox
import tallylamp.core.guide.HALF_HOUR
import tallylamp.core.guide.Marks
import tallylamp.core.guide.OnGlass
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.words.Say
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.under
import tallylamp.tv.look.Look
import tallylamp.tv.look.Type

/** Channels that can be ticked, and which are. */
interface Ticks {
    fun on(channel: ChannelRow): Boolean
    fun turn(c: ChannelRow)
    fun all(to: Boolean)
    fun invert()
    val count: Int
}

/** What the grid shows beside its programs: read while drawing, so a change of it is drawn by itself. */
interface GridFacts {
    val marks: Marks
    val glass: OnGlass?

    /** While channels are chosen for something. */
    val ticks: Ticks?

    /** The row that is being carried to another place, or -1. */
    val carried: Int

    /** How long somebody has rested on the row they are on, in milliseconds. */
    val rested: Long

    /** The keys belong to something else, such as the groups: the cell somebody was on is shown, but not as what a key works on. */
    val away: Boolean
    fun now(): Long
}

/**
 * Draws the grid: the hours, the channels, and the cells with what is on in color. It is made anew when a color, a size or a setting changes, and otherwise a frame draws what [GuideGrid.frame] says and asks
 * for no memory but for words that come into sight.
 */
class GridPainter(private val look: Look, s: Settings, density: Density, private val words: Say, private val texts: Texts, logos: Logos, /** It lies on glass over the picture: hours and channels have the dark under them there, the cells have their own. */ over: Boolean = false) : Density by density {
    private val tones = look.tones
    private val dark = if (over) tones.under() else Color.Transparent
    private val numberInk = if (over) tones.ink2 else tones.ink3
    private val small = Texts.Kind(look.type.small)
    private val ruler = Texts.Kind(look.type.small)
    private val day = Texts.Kind(look.type.label)
    private val number = Texts.Kind(look.type.cell.copy(textAlign = TextAlign.End))
    private val wideNames = s[All.Guide.names]
    private val name = Texts.Kind(look.type.cell, if (s[All.Guide.twoLineNames]) 2 else 1)
    private val long = Texts.Kind(look.type.cell)
    private val title = Texts.Kind(look.type.cell, if (s[All.Guide.twoLineTitles]) 2 else 1)

    /** The same for a cell that is cut by an edge of the grid: set for the part that can be seen. */
    private val part = Texts.Kind(title.style, title.lines)
    private val numbers = s[All.Guide.numbers]
    private val shows = logosShown(s)
    private val stars = s[All.Guide.stars]
    private val archive = s[All.Guide.archive]
    private val whole = s[All.Guide.nowLine]
    private val passedOnly = s[All.Guide.passedOnly]
    private val dim = s[All.Guide.dimPast]

    private val gap = 2.dp.toPx()
    private val pad = 9.dp.toPx()
    private val round = CornerRadius(look.space.cell.toPx())
    private val dotRoom = 18.dp.toPx()
    private val numberRoom = if (numbers) 32.dp.toPx() else 0f
    private val tickRoom = 28.dp.toPx()
    private val markSize = 11.dp.toPx()
    private val square = 6.dp.toPx()
    private val line = 2.dp.toPx()
    private val star = Glyph(Icon.STAR_ON, markSize)
    private val clock = Glyph(Icon.CLOCK, markSize)
    private val bell = Glyph(Icon.BELL_ON, 12.dp.toPx())
    private val kept = RecordSign(look.tones, 4.dp.toPx(), density)
    private val check = Glyph(Icon.CHECK, 11.dp.toPx())
    private val lock = Glyph(Icon.LOCK, 12.dp.toPx())
    private val ring = Stroke(1.6.dp.toPx())
    private val outline = Stroke(look.space.ring.toPx())
    private val plates = Plates(look, texts, logos, this, if (s[All.Guide.rows] > 7) 44.dp else 44.dp * Type.scale(s[All.Look.text]), 4.dp) // larger with larger words, where the rows are high enough

    /** The height of the hours over the rows, and how wide the channels are; the cells have the rest. */
    val rulerHeight = 28.dp.toPx()
    val channels = dotRoom + numberRoom + (if (shows) plates.width + pad else 0f) + (if (wideNames) 122.dp.toPx() else 0f) + 34.dp.toPx()

    // The times on the ruler, as words: made when a time comes into sight.
    private val tickTimes = LongArray(24) { Long.MIN_VALUE }
    private val tickWords = Array(24) { "" }
    private var tickNext = 0
    private var today = ""
    private var todayAt = Long.MIN_VALUE
    private var day0 = ""
    private var day0At = Long.MIN_VALUE
    private var rowHeight = 0f

    /** The grid is on its way to somewhere: cells change their width with every frame, and words are not set anew for that. */
    private var moves = false

    /** A row is at least as high as the lines of words in it, with a little air. */
    private val least = maxOf(name.lines, title.lines) * look.type.cell.lineHeight.toPx() + gap + 2.dp.toPx()

    /** Tells the grid how much room its cells have: as many rows as were asked for where their words fit, and otherwise as many as do, so that two lines of large words are never cut into each other. */
    fun size(grid: GuideGrid, size: Size, rows: Int) {
        val room = size.height - rulerHeight
        grid.size(size.width - channels, room, room / rows.coerceAtMost((room / least).toInt()).coerceAtLeast(1), 14.dp.toPx())
    }

    /** [fast]: rows run past, so logos are not asked for. True when some words are still to come. */
    fun DrawScope.paint(grid: GuideGrid, facts: GridFacts, fast: Boolean, moves: Boolean) {
        this@GridPainter.moves = moves
        slides = false
        val now = facts.now()
        val f = grid.frame
        rowHeight = grid.viewport.rowPixels
        hours(grid, now)
        clipRect(0f, rulerHeight, size.width, size.height) {
            for (i in 0 until f.rowCount) if (facts.carried != f.rows[i].index) channel(f.rows[i], facts, f.rows[i].y + rulerHeight, grid, fast)
        }
        clipRect(channels, rulerHeight, size.width, size.height) {
            for (i in 0 until f.cellCount) back(f.cells[i], f.rows[f.cells[i].row - f.rows[0].index], facts, now)
            val foot = if (f.rowCount == 0) 0f else minOf(size.height - rulerHeight, f.rows[f.rowCount - 1].y + rowHeight - gap) // no further than there are channels
            if (whole && !f.nowX.isNaN()) drawRect(tones.lamp, Offset(channels + f.nowX - line / 2, rulerHeight), Size(line, foot), alpha = 0.85f)
            for (i in 0 until f.cellCount) words(f.cells[i], f.rows[f.cells[i].row - f.rows[0].index], facts, now)
        }
        // The row somebody carries lies over the others: a little larger, with a shadow under it.
        for (i in 0 until f.rowCount) if (facts.carried == f.rows[i].index) {
            val y = f.rows[i].y + rulerHeight
            val h = rowHeight - gap
            for (n in 1..4) drawRoundRect(Color.Black, Offset(-n * line, y - n * line / 2 + 2 * line), Size(channels + 2 * n * line, h + n * line), round, alpha = 0.10f)
            scale(1.04f, Offset(channels / 2, y + h / 2)) { channel(f.rows[i], facts, y, grid, fast) }
        }
    }

    // ---- the hours ----

    private fun DrawScope.hours(grid: GuideGrid, now: Long) {
        val f = grid.frame
        if (now / 30 != todayAt) {
            todayAt = now / 30
            day0At = Long.MIN_VALUE
            // Where the column is only as wide as a logo the day has no room, and half a day says nothing.
            today = if (channels - dotRoom < 130.dp.toPx()) words.clock(now) else "${words.shortDate(now)}, ${words.clock(now)}"
        }
        hour(texts.get(HEAD, day, today, (channels - dotRoom).toInt()), dotRoom, tones.ink1)
        // The day stands where the hours begin when it is another one than today, and at midnight where the next one does.
        val left = grid.viewport.left.toLong() + 60
        var from = channels
        if (left / HALF_HOUR != day0At) {
            day0At = left / HALF_HOUR
            day0 = words.day(left, now)
        }
        if (day0 != "Today") texts.get(DAY, day, day0, (size.width - channels).toInt())?.let {
            hour(it, channels + pad, tones.ink1)
            from = channels + pad + it.size.width + pad
        }
        // With many hours in sight only the full ones have room for their words.
        val close = grid.viewport.pixelsPerSecond * HALF_HOUR < 64.dp.toPx()
        for (i in 0 until f.tickCount) {
            val x = channels + f.tickXs[i]
            drawRect(tones.lineStrong, Offset(x, rulerHeight - 5.dp.toPx()), Size(1f, 4.dp.toPx()))
            if (x < from) continue
            if (close && Math.floorMod(f.tickTimes[i], 2 * HALF_HOUR) != 0L) continue
            val at = tick(f.tickTimes[i], now)
            val midnight = !tickWords[at][0].isDigit()
            hour(texts.get(tickWords[at], ruler, tickWords[at], (size.width - x - pad).toInt().coerceAtMost(220)), x + pad, if (midnight) tones.ink1 else tones.ink2)
        }
        if (!f.nowX.isNaN()) drawCircle(tones.lamp, 3.5.dp.toPx(), Offset(channels + f.nowX, rulerHeight - 4.dp.toPx()))
    }

    private fun DrawScope.hour(it: TextLayoutResult?, x: Float, color: Color) {
        under(dark, x, rulerHeight / 2 - 9.dp.toPx(), it.endsAt(x), rulerHeight / 2 + 9.dp.toPx())
        words(it, x, 0f, rulerHeight, color)
    }

    private fun tick(t: Long, now: Long): Int {
        for (i in tickTimes.indices) if (tickTimes[i] == t) return i
        val i = tickNext
        tickNext = (tickNext + 1) % tickTimes.size
        tickTimes[i] = t
        tickWords[i] = if (words.day(t, now) != words.day(t - HALF_HOUR, now)) words.day(t, now) else words.clock(t)
        return i
    }

    // ---- a channel ----

    private fun DrawScope.channel(row: GuideRowBox, facts: GridFacts, y: Float, grid: GuideGrid, fast: Boolean) {
        val h = rowHeight - gap
        val carried = facts.carried == row.index
        val lit = row.focused && !facts.away
        if (row.focused) drawRoundRect(if (lit) tones.glass3 else tones.glass2, Offset(0f, y), Size(channels - gap, h), round)
        if (carried) drawRoundRect(tones.focus, Offset(outline.width / 2, y + outline.width / 2), Size(channels - gap - outline.width, h - outline.width), round, outline)
        val c = row.channel ?: return
        val middle = y + h / 2
        var x = dotRoom
        val ticks = facts.ticks
        if (ticks != null) {
            val box = 15.dp.toPx()
            val at = Offset(6.dp.toPx(), middle - box / 2)
            if (ticks.on(c)) {
                drawRoundRect(tones.focus, at, Size(box, box), CornerRadius(3.dp.toPx()))
                with(check) { at(at.x + (box - size) / 2, at.y + (box - size) / 2, tones.onFocus) }
            } else drawRoundRect(tones.ink3, at, Size(box, box), CornerRadius(3.dp.toPx()), ring)
            x = tickRoom
        } else if (facts.marks.running(c.key)) {
            drawCircle(tones.lamp, 3.dp.toPx(), Offset(dotRoom / 2, middle))
            drawCircle(tones.lamp, 5.dp.toPx(), Offset(dotRoom / 2, middle), style = ring)
        } else if (facts.glass?.channel == c.key) drawCircle(tones.lamp, 4.dp.toPx(), Offset(dotRoom / 2, middle))
        if (numbers) {
            val laid = if (c.number > 0) texts.get(c, number, numberOf(c.number), numberRoom.toInt()) else null
            if (laid != null) {
                val left = x + numberRoom - pad - laid.size.width
                under(dark, left + laid.getLineLeft(0), middle - 9.dp.toPx(), left + laid.size.width, middle + 9.dp.toPx())
                words(laid, left, y, h, if (row.focused) tones.ink1 else numberInk)
            }
            x += numberRoom
        }
        if (shows) {
            with(plates) { plate(c, x, middle - height / 2, !fast) }
            x += plates.width + pad
        }
        var end = channels - gap - 6.dp.toPx()
        if (archive && c.catchupDays > 0) {
            end -= markSize
            with(clock) { at(end, middle - size / 2, tones.ink3) }
            end -= 5.dp.toPx()
        }
        if (stars && c.favorite) {
            end -= markSize
            with(star) { at(end, middle - size / 2, tones.ink2) }
            end -= 5.dp.toPx()
        }
        if (!wideNames) return
        val ink = if (row.focused) tones.ink1 else tones.ink2
        val laid = texts.get(c, name, c.name, (end - x).toInt())
        if (laid != null) under(dark, x, middle - laid.size.height / 2f, x + laid.size.width, middle + laid.size.height / 2f)
        // A name that does not fit is read by resting on it: it goes along once and comes back.
        val whole = if (lit && !fast && laid != null && laid.isLineEllipsized(laid.lineCount - 1)) texts.get(c, long, c.name, 4000) else null
        val by = if (whole != null) slide(whole.size.width - (end - x), facts.rested) else 0f
        if (whole == null || by == 0f) return words(laid, x, y, h, ink)
        clipRect(x, y, end, y + h) { words(whole, x - by, y, h, ink) }
    }

    /** A name is on its way along, so the next frame is another one. */
    var slides = false
        private set

    /** How far a name has gone that is [over] too long, after somebody rested on it for so many milliseconds. */
    private fun slide(over: Float, rested: Long): Float {
        val after = rested - SLIDES_AFTER
        val takes = over / 40.dp.toPx() * 1000
        if (after < 0 || after > takes + STANDS) return 0f
        slides = true
        return minOf(over, after / takes * over)
    }

    // A number is written as words once, and found again without making anything, also far down a list of thousands.
    private val numbersSaid = SparseArray<String>()
    private fun numberOf(n: Int): String = numbersSaid.get(n) ?: "$n".also { numbersSaid.put(n, it) }

    // ---- a cell ----

    private fun faded(c: GuideCellBox) = dim && c.past && !c.replayable

    private fun hue(c: GuideCellBox, row: GuideRowBox): String {
        val own = c.program?.hue
        return if (!own.isNullOrEmpty()) own else row.channel?.hue ?: ""
    }

    private fun DrawScope.back(c: GuideCellBox, row: GuideRowBox, facts: GridFacts, now: Long) {
        val x = channels + c.x
        val y = rulerHeight + c.y
        val h = rowHeight - gap
        val w = c.width - if (c.cutRight || channels + c.x + c.width >= size.width - 1) 0f else gap
        if (w <= 0f) return
        val on = c.progress >= 0
        if (c.focused && !facts.away) {
            drawRoundRect(tones.focus, Offset(x, y), Size(w, h), round)
            return
        }
        val bar = tones.bar(hue(c, row))
        val color = when {
            c.kind == CellKind.LOADING -> tones.glass1
            c.kind != CellKind.PROGRAM -> tones.glass1
            on && !passedOnly -> bar.wash
            faded(c) -> tones.glass1
            else -> tones.glass2
        }
        drawRoundRect(color, Offset(x, y), Size(w, h), round)
        if (on) {
            // What is over of it, a little brighter: the line of now is felt before it is seen.
            val until = (c.fullStart + (c.fullEnd - c.fullStart) * c.progress).coerceIn(c.x, c.x + w)
            if (until > c.x) drawRoundRect(bar.lit, Offset(x, y), Size(until - c.x, h), round)
        }
        if (c.focused) drawRoundRect(tones.lineStrong, Offset(x, y), Size(w, h), round, ring)
    }

    private fun DrawScope.words(c: GuideCellBox, row: GuideRowBox, facts: GridFacts, now: Long) {
        val x = channels + c.x
        val y = rulerHeight + c.y
        val h = rowHeight - gap
        val lit = c.focused && !facts.away
        val p = c.program
        if (p == null) {
            if (row.channel?.shut == true) {
                val ink = if (lit) tones.onFocus else tones.ink3
                with(lock) { at(x + pad, y + (h - size) / 2, ink) }
                words(texts.get(SHUT, title, "Locked", 300), x + pad + lock.size + 6.dp.toPx(), y, h, ink)
            } else if (c.kind == CellKind.NO_LISTINGS) words(texts.get(NONE, title, "No program information", 300), x + pad, y, h, if (lit) tones.onFocus else tones.ink3)
            return
        }
        val ink = if (lit) tones.onFocus else if (faded(c)) tones.ink3 else tones.ink1
        var room = c.fullEnd - c.fullStart - 2 * pad
        // The marks stand at the end of what can be seen of it.
        val marks = facts.marks.of(row.channel?.key ?: "", p.start, p.stop, p.title)
        if (marks != 0 && c.width > 34.dp.toPx()) {
            var end = x + c.width - gap - 7.dp.toPx()
            if (marks and Marks.REMIND != 0) {
                end -= bell.size
                with(bell) { at(end, y + (h - size) / 2, if (lit) tones.onFocus else tones.ink1) }
                end -= 5.dp.toPx()
                room -= bell.size + 5.dp.toPx()
            }
            if (marks and Marks.RECORD != 0) {
                val wide = kept.width(marks)
                end -= wide
                with(kept) { at(marks, end, y + h / 2, if (lit) tones.onFocus else tones.warn) }
                room -= wide + 5.dp.toPx()
            }
        }
        val color = hue(c, row)
        val marked = c.progress < 0 && !lit && !faded(c) && color.isNotEmpty() && color != "general"
        // In a narrow cell every letter counts more than the square, whose color says what kind of thing it is: programs of a quarter of an hour would be nothing but one letter each.
        val before = if (marked && c.fullEnd - c.fullStart >= 96.dp.toPx()) square + 6.dp.toPx() else 0f
        room -= before
        if (room < 12.dp.toPx() || c.width < 16.dp.toPx()) return
        // It begins where its cell does, or at the edge while that is out of sight, so that a name can always be read from its beginning.
        val at = channels + maxOf(c.fullStart, 0f) + pad + before
        val seen = c.x + c.width - gap - pad - (at - channels) - (c.fullEnd - c.fullStart - 2 * pad - before - room)
        if (seen < 8.dp.toPx()) return
        if (before > 0f) drawRect(tones.bar(color).mark, Offset(at - before, y + (h - square) / 2), Size(square, square))
        // Three letters of a name say more than dots alone.
        if (room < 40.dp.toPx()) {
            val all = texts.get(p, long, p.title, 4000)
            var edge = minOf(room, seen) + pad / 2
            // It ends with a whole letter: half of one reads as another, or as something broken.
            if (all != null && all.getParagraphDirection(0) == ResolvedTextDirection.Ltr) edge = wholeLetters(edge, all.getOffsetForPosition(Offset(edge, 0f))) { all.getHorizontalPosition(it, true) }
            clipRect(at, y, at + edge, y + h) { words(all, at, y, h, ink) }
            if (!lit || c.progress <= 0) return
        }
        val laid = if (room < 40.dp.toPx()) null else if (seen >= room - 1) texts.get(p, title, p.title, room.toInt()) else {
            val whole = if (moves) texts.get(p, title, p.title, room.toInt()) else texts.had(p, title)
            if (whole != null && whole.size.width <= seen) whole else if (!moves) texts.get(p, part, p.title, seen.toInt()) else {
                clipRect(at, y, at + seen, y + h) { words(whole, at, y, h, ink) }
                null
            }
        }
        if (laid != null) words(laid, at, y, h, ink)
        if (lit && c.progress > 0) {
            // How far it is, also where the light covers its color.
            val to = (c.fullStart + (c.fullEnd - c.fullStart) * c.progress).coerceIn(c.x, c.x + c.width)
            drawRect(tones.onFocus, Offset(x, y + h - line), Size(to - c.x, line), alpha = 0.55f)
        }
    }

    internal companion object {
        /** Somebody rests on a name for this long before it moves, and it stands at its end for this long. */
        const val SLIDES_AFTER = 1200L
        const val STANDS = 1500L
        const val HEAD = "head"
        const val DAY = "day"
        const val NONE = "none"
        const val SHUT = "shut"
    }
}

/** Where the last letter ends that is whole within [edge]. [near]: how many letters begin before it; [to]: where so many end. */
internal inline fun wholeLetters(edge: Float, near: Int, to: (Int) -> Float): Float {
    var n = near
    while (n > 0 && to(n) > edge) n--
    return to(n)
}
