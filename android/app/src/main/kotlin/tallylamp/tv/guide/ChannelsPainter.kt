package tallylamp.tv.guide

import android.util.SparseArray
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import tallylamp.core.guide.Cell
import tallylamp.core.guide.CellKind
import tallylamp.core.guide.GuideRowBox
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.under
import tallylamp.tv.look.Look

/** The channel list over the picture: the group on top, and for every channel its number, its plate, its name and what is on now with how much of that is over. */
class ChannelsPainter(look: Look, density: Density, private val texts: Texts, logos: Logos, /** Three or four lines about what is on stand under the list. */ plot: Boolean, /** It lies on glass over the picture. */ over: Boolean) : Density by density {
    private val tones = look.tones
    private val dark = if (over) tones.under() else Color.Transparent
    private val head = Texts.Kind(look.type.head)
    private val small = Texts.Kind(look.type.small)
    private val name = Texts.Kind(look.type.label)
    private val on = Texts.Kind(look.type.small)
    private val number = Texts.Kind(look.type.cell.copy(textAlign = TextAlign.End))
    private val story = Texts.Kind(look.type.small, 5)
    private val round = CornerRadius(look.space.control.toPx())
    private val rowHeight = 56.dp.toPx()
    private val top = 48.dp.toPx()
    private val edge = 8.dp.toPx()
    private val ring = Stroke(1.6.dp.toPx())
    private val star = Glyph(Icon.STAR_ON, 12.dp.toPx())
    private val archive = Glyph(Icon.CLOCK, 12.dp.toPx())
    private val lock = Glyph(Icon.LOCK, 11.dp.toPx())
    private val plates = Plates(look, texts, logos, this, 52.dp, 5.dp)
    private val about = if (plot) 96.dp.toPx() else 0f
    private val cell = Cell()

    // Words that are put together, made once for each channel and each group.
    private val numbers = SparseArray<String>() // a map would make an object of every number it is asked for
    private var countOf = -1
    private var count = ""

    fun DrawScope.paint(desk: GuideDesk, millis: Long, still: Boolean): Boolean {
        val grid = desk.grid
        val rows = size.height - top - about - edge
        // Whole rows only: half a channel at the foot would look like one that can't be reached.
        val full = maxOf(1, (rows / rowHeight).toInt())
        grid.size(1000f, full * rowHeight, rowHeight, 1f)
        val fast = desk.fast
        texts.allow(if (fast) FEW else Int.MAX_VALUE)
        val more = grid.step(millis, still)
        val total = grid.listings.total
        if (total != countOf) {
            countOf = total
            count = "%,d".format(java.util.Locale.US, total)
        }
        var end = size.width - 2 * edge
        texts.get(desk.group, small, count, 200)?.let {
            end -= it.size.width
            under(dark, end, 13.dp.toPx(), end + it.size.width, 33.dp.toPx())
            words(it, end, 6.dp.toPx(), 34.dp.toPx(), tones.overInk2)
        }
        val named = texts.get(desk.group, head, desk.group.name, (end - 3 * edge).toInt())
        under(dark, 2 * edge, 11.dp.toPx(), named.endsAt(2 * edge), 35.dp.toPx())
        words(named, 2 * edge, 6.dp.toPx(), 34.dp.toPx(), tones.overInk)
        val f = grid.frame
        clipRect(0f, top, size.width, top + full * rowHeight) { for (i in 0 until f.rowCount) row(desk, f.rows[i], top + f.rows[i].y, !fast) }
        if (about > 0f) {
            val d = desk.detailHere()?.desc.orEmpty()
            val p = grid.here.program
            if (p != null && d.isNotEmpty()) texts.get(p, story, d, (size.width - 4 * edge).toInt())?.let {
                val y = size.height - about + (about - edge - it.size.height) / 2
                under(dark, 2 * edge, y, 2 * edge + it.size.width, y + it.size.height)
                words(it, 2 * edge, size.height - about, about - edge, tones.overInk2)
            }
        }
        return more || fast || texts.owes
    }

    private fun DrawScope.row(desk: GuideDesk, row: GuideRowBox, y: Float, ask: Boolean) {
        val h = rowHeight - 2.dp.toPx()
        val lit = row.focused && desk.on == On.GRID
        // Around the lit row too: on a white picture a pale color of focus has no edge.
        if (lit) under(dark, edge, y - 4.dp.toPx(), size.width - edge, y + h + 4.dp.toPx(), side = 4.dp.toPx())
        if (lit) drawRoundRect(tones.focus, Offset(edge, y), Size(size.width - 2 * edge, h), round)
        else if (row.focused) drawRoundRect(tones.glass3, Offset(edge, y), Size(size.width - 2 * edge, h), round)
        val c = row.channel ?: return
        val now = desk.now()
        val ink = if (lit) tones.onFocus else tones.overInk
        val quiet = if (lit) tones.onFocus else tones.overInk2
        val middle = y + h / 2
        // What is on is marked at the edge, where the eye goes down the list.
        if (desk.marks.running(c.key)) drawCircle(tones.lamp, 4.dp.toPx(), Offset(edge + 9.dp.toPx(), middle), style = ring)
        else if (desk.glass?.channel == c.key) drawCircle(tones.lamp, 4.dp.toPx(), Offset(edge + 9.dp.toPx(), middle))
        var x = edge + 18.dp.toPx()
        val room = 34.dp.toPx()
        if (c.number > 0) texts.get(c, number, numbers.get(c.number) ?: "${c.number}".also { numbers.put(c.number, it) }, room.toInt())?.let {
            under(dark, x + room - it.size.width + it.getLineLeft(0), middle - 9.dp.toPx(), x + room, middle + 9.dp.toPx())
            words(it, x + room - it.size.width, y, h, quiet)
        }
        x += room + edge
        with(plates) { plate(c, x, middle - height / 2, ask) }
        x += plates.width + 1.5f * edge
        var end = size.width - 2.5f * edge
        if (c.favorite) {
            end -= star.size
            with(star) { at(end, y + 9.dp.toPx(), quiet) }
            end -= 0.75f * edge
        }
        if (c.catchupDays > 0) {
            end -= archive.size
            with(archive) { at(end, y + 9.dp.toPx(), quiet) }
            end -= 0.75f * edge
        }
        desk.grid.listings.cellAt(row.index, now, cell)
        val p = cell.program
        val wide = (size.width - 2.5f * edge - x).toInt()
        val named = texts.get(c, name, c.name, (end - x).toInt())
        val from = if (p == null && c.shut) x + lock.size + 5.dp.toPx() else x
        val second = when {
            p != null -> texts.get(p, on, p.title, wide)
            c.shut -> texts.get(c, on, "Locked", wide)
            cell.kind != CellKind.LOADING -> texts.get(c, on, "No program information", wide)
            else -> null
        }
        // One block for both lines: two would be darker where they meet.
        under(dark, x, y + 6.dp.toPx(), maxOf(named.endsAt(x), second.endsAt(from)), y + 41.dp.toPx())
        words(named, x, y + 5.dp.toPx(), 20.dp.toPx(), ink)
        if (p == null && c.shut) with(lock) { at(x, y + 27.dp.toPx(), quiet) }
        words(second, from, y + 25.dp.toPx(), 16.dp.toPx(), quiet)
        if (p == null) return
        val thick = 3.dp.toPx()
        val line = y + h - 9.dp.toPx()
        val passed = (now - cell.start).toFloat() / (cell.stop - cell.start)
        drawRoundRect(if (lit) tones.onFocus else tones.track, Offset(x, line), Size(wide.toFloat(), thick), CornerRadius(thick / 2), alpha = if (lit) 0.25f else 1f)
        drawRoundRect(if (lit) tones.onFocus else tones.bar(p.hue.ifEmpty { c.hue }).mark, Offset(x, line), Size(maxOf(thick, wide * passed.coerceIn(0f, 1f)), thick), CornerRadius(thick / 2))
    }
}
