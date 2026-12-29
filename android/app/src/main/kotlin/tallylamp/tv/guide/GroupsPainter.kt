package tallylamp.tv.guide

import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import tallylamp.core.guide.ListRoll
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.wire.Scope
import tallylamp.tv.kit.Icon
import tallylamp.tv.look.Look

/** The column of groups: a square in the color of its kind, the name, and how many channels it has. The one that is open is marked, the one with the keys is lit. */
class GroupsPainter(look: Look, density: Density, private val texts: Texts, private val counts: Boolean) : Density by density {
    private val tones = look.tones
    private val name = Texts.Kind(look.type.label)
    private val count = Texts.Kind(look.type.small)
    private val round = CornerRadius(look.space.control.toPx())
    private val grip = Glyph(Icon.GRIP, 14.dp.toPx())
    private val outline = Stroke(look.space.ring.toPx())
    private val icons = mapOf("fav" to Icon.STAR_ON, "recent" to Icon.CLOCK, "mine" to Icon.TV, "local" to Icon.PIN, "all" to Icon.CHANNELS, "other-languages" to Icon.GLOBE, "hidden" to Icon.CLOSE, "loop" to Icon.LOOP, "team" to Icon.EVENTS).mapValues { Glyph(it.value, 14.dp.toPx()) }
    private val country = Glyph(Icon.GLOBE, 14.dp.toPx())
    private val own = Glyph(Icon.LIBRARY, 14.dp.toPx())
    private val house = Glyph(Icon.HOUSE, 14.dp.toPx())
    private val lock = Glyph(Icon.LOCK, 12.dp.toPx())

    /** At least this, and as much more as it takes for whole rows alone. */
    private val least = 35.dp.toPx()
    private var rowHeight = least

    /** How many channels a group has, as words made once. */
    private val said = HashMap<Int, String>()

    /** [open]: the id of the group the grid shows. [here]: the keys are here. True while it moves. */
    fun DrawScope.paint(groups: List<Scope>, roll: ListRoll, open: String, here: Boolean, carried: String?, millis: Long, still: Boolean): Boolean {
        val pad = 8.dp.toPx()
        val full = maxOf(1, ((size.height - 2 * pad) / least).toInt())
        rowHeight = (size.height - 2 * pad) / full
        roll.size(groups.size, full)
        val more = roll.advance(millis, still)
        clipRect(0f, pad, size.width, size.height - pad) {
            var i = roll.top.toInt()
            while (i < groups.size) {
                val y = pad + (i - roll.top) * rowHeight
                if (y > size.height) break
                row(groups[i], y, i == roll.index, here, groups[i].id == open, groups[i].id == carried)
                i++
            }
        }
        return more || texts.owes
    }

    private fun icon(s: Scope): Glyph? = icons[s.id] ?: if (s.kind == "country") country else if (s.id.startsWith(OWN_LIST)) own else if (s.kind == "house") house else null

    private fun DrawScope.row(s: Scope, y: Float, on: Boolean, here: Boolean, open: Boolean, carried: Boolean) {
        val edge = 8.dp.toPx()
        val h = rowHeight - 2.dp.toPx()
        val lit = on && here && !carried
        if (lit) drawRoundRect(tones.focus, Offset(edge, y), Size(size.width - 2 * edge, h), round)
        else if (open || on) drawRoundRect(tones.glass3, Offset(edge, y), Size(size.width - 2 * edge, h), round)
        if (carried) drawRoundRect(tones.focus, Offset(edge, y), Size(size.width - 2 * edge, h), round, outline)
        val ink = if (lit) tones.onFocus else tones.ink1
        val quiet = if (lit) tones.onFocus else tones.ink3
        val middle = y + h / 2
        val x = 20.dp.toPx()
        when {
            carried -> with(grip) { at(x - 2, middle - size / 2, ink) }
            icon(s) != null -> with(icon(s)!!) { at(x - 3.dp.toPx(), middle - size / 2, if (lit) ink else tones.ink2) }
            s.hue.isNotEmpty() -> 8.dp.toPx().let { a -> drawRect(tones.bar(s.hue).let { if (lit) it.wash else it.mark }, Offset(x, middle - a / 2), Size(a, a)) }
            s.id.startsWith(PROVIDER_GROUP) -> 4.dp.toPx().let { a -> drawRect(quiet, Offset(x + a / 2, middle - a / 2), Size(a, a)) }
        }
        var end = size.width - edge - 12.dp.toPx()
        if (counts) texts.get(s, count, said.getOrPut(s.count) { "%,d".format(java.util.Locale.US, s.count) }, 200)?.let {
            end -= it.size.width
            words(it, end, y, h, quiet)
            end -= 8.dp.toPx()
        }
        if (s.lock.isNotEmpty()) {
            end -= lock.size
            with(lock) { at(end, middle - size / 2, quiet) }
            end -= 6.dp.toPx()
        }
        val at = 38.dp.toPx()
        words(texts.get(s, name, s.name, (end - at).toInt()), at, y, h, ink)
    }
}
