package tallylamp.tv.guide

import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import tallylamp.core.guide.CellKind
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Marks
import tallylamp.core.guide.Program
import tallylamp.core.guide.facts
import tallylamp.core.words.Say
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.under
import tallylamp.tv.look.Look

/** What the program somebody is on is about: whose it is, its name, when, what is known of it, and three lines of description once the cursor rests. It is drawn, so that it goes along with a held key. */
class HeadPainter(private val look: Look, density: Density, private val words: Say, private val texts: Texts, /** It lies on glass over the picture. */ over: Boolean = false) : Density by density {
    private val tones = look.tones
    private val dark = if (over) tones.under() else Color.Transparent

    /** As far as words have been drawn, for the dark under all of them. */
    private var widest = 0f
    private var lowest = 0f
    private val whose = Texts.Kind(look.type.small)
    private val title = Texts.Kind(look.type.title, 2)
    private val titleShort = Texts.Kind(look.type.title)
    private val times = Texts.Kind(look.type.label)
    private val facts = Texts.Kind(look.type.small)
    private val partly = Array(3) { Texts.Kind(look.type.small, it + 1) }
    private val smallLine = look.type.small.lineHeight.toPx()
    private val plots = Array(3) { Texts.Kind(look.type.body, it + 1) }
    private val plotLine = look.type.body.lineHeight.toPx()
    private val star = Glyph(Icon.STAR_ON, 11.dp.toPx())
    private val clock = Glyph(Icon.CLOCK, 11.dp.toPx())
    private val bell = Glyph(Icon.BELL_ON, 13.dp.toPx())
    private val kept = RecordSign(look.tones, 4.5.dp.toPx(), density)

    // The words of what is shown: made when that changes, and not for every frame.
    private var of: Any? = null
    private var said = ""
    private var when_ = ""
    private var left = ""
    private var known = ""
    private var from = ""
    private var minute = 0L
    private var bookedOf: Any? = null
    private var booked = ""
    private var marked: Marks? = null

    /** Which part of it is booked and by which booking, and nothing where the mark says all there is (Marks.said). Made when the program or the bookings change. */
    private fun booked(desk: GuideDesk, c: ChannelRow, p: Program): String {
        if (bookedOf !== p || marked !== desk.marks) {
            bookedOf = p
            marked = desk.marks
            booked = Say.together(desk.marks.said(c.key, p.start, p.stop, p.title, words).joinToString(" "))
        }
        return booked
    }

    private fun DrawScope.line(it: TextLayoutResult?, x: Float, y: Float, color: Color): Float {
        words(it, x, y, it?.size?.height?.toFloat() ?: 0f, color)
        if (it != null) {
            widest = maxOf(widest, x + it.size.width)
            lowest = maxOf(lowest, y + it.size.height)
        }
        return it?.size?.width?.toFloat() ?: 0f
    }

    fun DrawScope.paint(desk: GuideDesk) {
        widest = 0f
        lowest = 0f
        about(desk)
        // One block for all of them, and under what is drawn already: the words stay as they are.
        under(dark, 0f, 0f, widest, lowest)
    }

    private fun DrawScope.about(desk: GuideDesk) {
        val mode = desk.editing
        if (mode != null) return paint(mode)
        val c = desk.grid.channel ?: return line(texts.get(desk.group, title, desk.group.name, size.width.toInt()), 0f, 21.dp.toPx(), tones.ink1).let { }
        val cell = desk.grid.here
        val p = cell.program
        val now = desk.now()
        val subject: Any = p ?: c
        if (of !== subject || minute != now / 30 || from != desk.group.name) {
            of = subject
            minute = now / 30
            from = desk.group.name
            said = if (from.isEmpty()) c.name else "$from, ${c.name}"
            when_ = if (p != null) words.whenOf(cell.start, cell.stop, now) else ""
            left = if (p != null) Say.left(cell.start, cell.stop, now) else ""
            known = p?.facts.orEmpty()
        }
        val width = size.width.toInt()
        val s8 = 8.dp.toPx()
        var y = 0f

        var x = line(texts.get(c, whose, said, width - (4 * s8).toInt()), 0f, y, tones.ink2) + s8
        val lineHeight = 16.dp.toPx()
        if (c.favorite) {
            with(star) { at(x, y + (lineHeight - size) / 2, tones.ink2) }
            x += star.size + s8 * 0.75f
        }
        if (c.catchupDays > 0) with(clock) { at(x, y + (lineHeight - size) / 2, tones.ink3) }
        y += lineHeight + 5.dp.toPx()

        val name = p?.title ?: if (c.shut) c.name else when (cell.kind) {
            CellKind.NO_LISTINGS -> c.name
            CellKind.GAP -> "No program information"
            else -> ""
        }
        val high = 19.dp.toPx()
        // Which part is booked stands under the times. Where a name of two lines leaves it no room to be read whole, the name takes one.
        val which = if (p != null) booked(desk, c, p) else ""
        val sentence = if (which.isEmpty()) null else texts.get(which, partly[2], which, width)
        var laid = texts.get(subject, title, name, width)
        if (sentence != null && y + (laid?.size?.height ?: 0) + 6.dp.toPx() + high + 4.dp.toPx() + sentence.size.height > size.height) laid = texts.get(subject, titleShort, name, width)
        line(laid, 0f, y, tones.ink1)
        y += (laid?.size?.height?.toFloat() ?: 0f) + 6.dp.toPx()
        if (p == null) {
            if (c.shut) line(texts.get(c, times, if (desk.glass?.channel == c.key) "Locked. It stays unlocked here while it plays." else "Locked. Press OK to enter the PIN.", width), 0f, y, tones.ink2)
            else if (cell.kind == CellKind.NO_LISTINGS) line(texts.get(c, times, "No program information for this channel", width), 0f, y, tones.ink2)
            return
        }
        x = line(texts.get(p, times, when_, width), 0f, y, tones.ink1)
        if (left.isNotEmpty()) {
            x += 12.dp.toPx()
            if (now in cell.start until cell.stop) {
                // How far it is, in the color of what it is.
                val long = 96.dp.toPx()
                val thick = 3.dp.toPx()
                val bar = tones.bar(p.hue.ifEmpty { c.hue })
                val top = y + (high - thick) / 2
                drawRoundRect(tones.track, Offset(x, top), Size(long, thick), CornerRadius(thick / 2))
                drawRoundRect(bar.mark, Offset(x, top), Size(maxOf(thick, long * (now - cell.start) / (cell.stop - cell.start)), thick), CornerRadius(thick / 2))
                x += long + 10.dp.toPx()
            }
            x += line(texts.get(p, whose, left, width), x, y + (high - lineHeight) / 2, tones.ink2)
        }
        val marks = desk.marks.of(c.key, cell.start, cell.stop, p.title)
        if (marks != 0) {
            x += 14.dp.toPx()
            if (marks and Marks.RECORD != 0) {
                with(kept) { at(marks, x, y + high / 2) }
                x += kept.width(marks) + 6.dp.toPx()
                val word = desk.marks.word(c.key, cell.start, cell.stop, p.title, now)
                x += line(texts.get(word, whose, word, width), x, y + (high - lineHeight) / 2, tones.ink1) + 12.dp.toPx()
            }
            if (marks and Marks.REMIND != 0) {
                with(bell) { at(x, y + (high - size) / 2, tones.ink1) }
                x += bell.size + 6.dp.toPx()
                line(texts.get(REMINDER, whose, REMINDER, width), x, y + (high - lineHeight) / 2, tones.ink1)
            }
        }
        y += high + 4.dp.toPx()
        // Nothing runs out at the foot, where the hours of the grid begin: what does not fit is cut at a line, or left out.
        if (sentence != null) {
            val room = ((size.height - y + 1) / smallLine).toInt().coerceAtMost(sentence.lineCount)
            if (room > 0) {
                val shown = if (room == sentence.lineCount) sentence else texts.get(which, partly[room - 1], which, width)
                line(shown, 0f, y, tones.ink1)
                y += (shown?.size?.height?.toFloat() ?: 0f) + 4.dp.toPx()
            }
        }
        val told = if (known.isEmpty()) null else texts.get(p, facts, known, width)
        if (told != null && y + told.size.height <= size.height + 1) {
            line(told, 0f, y, tones.ink2)
            y += lineHeight + 6.dp.toPx()
        } else y += 4.dp.toPx()
        val about = desk.detailHere()?.desc ?: desk.unreadHere()
        if (about.isEmpty()) return
        // Three lines, or as many as there is room for under a name that needed two itself.
        val lines = ((size.height + 2 - y) / plotLine).toInt().coerceAtMost(3)
        if (lines > 0) line(texts.get(p, plots[lines - 1], about, width), 0f, y, tones.ink2)
    }

    private fun DrawScope.paint(mode: Editing) {
        val width = size.width.toInt()
        line(texts.get(mode, title, mode.title, width), 0f, 0f, tones.ink1)
        line(texts.get(mode, plots[2], mode.say, width), 0f, 40.dp.toPx(), tones.ink2)
        val typed = (mode as? Ordering)?.hand?.typed.orEmpty()
        val n = (mode as? Ticks)?.count
        val foot = if (n != null) ticked(n, mode is Marking) else if (typed.isNotEmpty()) "Move to position $typed" else ""
        line(texts.get(mode, times, foot, width), 0f, 112.dp.toPx(), tones.ink1)
    }

    /** The same for somebody who cannot see it. */
    fun says(desk: GuideDesk): String {
        val mode = desk.editing
        if (mode != null) return "${mode.title}. ${mode.say}" + ((mode as? Ticks)?.let { " ${it.count} selected." } ?: (mode as? Ordering)?.hand?.typed?.takeIf { it.isNotEmpty() }?.let { " Move to position $it." }.orEmpty())
        val c = desk.grid.channel ?: return desk.group.name
        val cell = desk.grid.here
        val p = cell.program ?: return "${c.name}. ${if (c.shut) "Locked" else "No program information"}."
        val now = desk.now()
        val marks = desk.marks.of(c.key, cell.start, cell.stop, p.title)
        return listOf(
            desk.group.name, c.name + if (c.favorite) ", favorite" else "", p.title, words.whenOf(cell.start, cell.stop, now), Say.left(cell.start, cell.stop, now), p.facts,
            desk.marks.word(c.key, cell.start, cell.stop, p.title, now), booked(desk, c, p).removeSuffix("."), if (marks and Marks.REMIND != 0) REMINDER else "", desk.detailHere()?.desc.orEmpty(),
        ).filter { it.isNotEmpty() }.joinToString(". ")
    }

    private companion object {
        const val REMINDER = tallylamp.tv.cards.REMINDER_SET
    }
}

/** [chosen]: ticked for something that is asked for afterwards. Where a tick is the thing itself, such as what is shown, "selected" would say the wrong thing. */
internal fun ticked(n: Int, chosen: Boolean): String = if (!chosen) Say.many(n, "channel") else if (n == 0) "No channels selected" else "${Say.many(n, "channel")} selected"

/** A channel of the list with what is on, for the lists over the picture too. */
internal fun saysOf(c: ChannelRow, p: Program?): String = if (p == null) if (c.shut) "${c.name}, locked" else c.name else "${c.name}, ${p.title}"
