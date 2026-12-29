package tallylamp.tv.guide

import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.Matrix
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Fill
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.drawText
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Marks
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.LogoGlass
import tallylamp.tv.kit.shortName
import tallylamp.tv.look.Look
import tallylamp.tv.look.Tones

// What the grid and the lists are drawn with. Everything here is made once and drawn many times.

/** One of the kit's drawings at the size it is drawn at, so that a frame only moves it to its place. */
class Glyph(icon: Icon, val size: Float) {
    private fun path(d: String): Path? = d.takeIf { it.isNotEmpty() }?.let { PathParser().parsePathString(it).toPath().apply { transform(Matrix().apply { scale(size / 24f, size / 24f) }) } }
    private val line = path(icon.line)
    private val fill = path(icon.fill)
    private val pen = Stroke(1.75f * size / 24f, join = StrokeJoin.Round, cap = StrokeCap.Round)

    fun DrawScope.at(x: Float, y: Float, color: Color) = translate(x, y) {
        fill?.let { drawPath(it, color, style = Fill) }
        line?.let { drawPath(it, color, style = pen) }
    }
}

/** What is said of a recording beside a program, as the web app draws it: a disc while it comes in, a ring while it is to come, and the sign of something to decide where another one has its hour. [r]: of the disc. */
class RecordSign(private val tones: Tones, private val r: Float, density: Density) {
    private val ring = Stroke(1.6f * density.density)
    private val lost = Glyph(Icon.WARN, 2.8f * r)

    fun width(marks: Int): Float = if (marks and Marks.LOST != 0) lost.size else 2 * r

    /** [ink]: of the sign, on something light. */
    fun DrawScope.at(marks: Int, x: Float, middle: Float, ink: Color = tones.warn) = when {
        marks and Marks.LOST != 0 -> with(lost) { at(x, middle - size / 2, ink) }
        marks and Marks.RUNNING != 0 -> drawCircle(tones.lamp, r, Offset(x + r, middle))
        else -> drawCircle(tones.lamp, r - ring.width / 2, Offset(x + r, middle), style = ring)
    }
}

/** Words between [top] and [top] + [height], in the middle of that. */
internal fun DrawScope.words(it: TextLayoutResult?, x: Float, top: Float, height: Float, color: Color) {
    if (it != null) drawText(it, color, Offset(x, top + (height - it.size.height) / 2))
}

/** Where words that begin at [x] end, so that the dark under them ([under]) is no wider than they are. */
internal fun TextLayoutResult?.endsAt(x: Float): Float = if (this == null) x else x + getLineRight(0)

/** The plate of a channel with its logo, or with its name on the wash of its kind while there is none, as the kit's Plate has it. */
class Plates(look: Look, private val texts: Texts, private val logos: Logos, density: Density, wide: Dp, corner: Dp) {
    private val tones = look.tones
    val width = with(density) { wide.toPx() }
    val height = width * 10 / 16
    private val round = with(density) { CornerRadius(corner.toPx()) }
    private val hair = Stroke(1f)

    /** The name is drawn like a logo and sized to its plate: a short one is large. By how many letters it has. */
    private val short = Array(10) { n ->
        val size = with(density) { minOf(wide * 0.29f, wide * 1.36f / maxOf(3, n)).toSp() }
        Texts.Kind(look.type.head.copy(fontSize = size, lineHeight = size))
    }

    // A name is put short once, and not with every frame.
    private val names = object : LinkedHashMap<String, String>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, String>) = size > 600
    }

    /** A function of its own: written into [plate], which is drawn for every row of every frame, it makes that too long for the box to compile without a hundred small objects a frame (ScaleOnTvTest). */
    private fun isLight(c: ChannelRow, logo: ImageBitmap?): Boolean = if (c.plate.isNotEmpty()) c.plate == "light" else logo != null && LogoGlass.of(c.logo, logo.asAndroidBitmap()) == "light"

    fun DrawScope.plate(c: ChannelRow, x: Float, y: Float, ask: Boolean) {
        val at = Offset(x, y)
        val all = Size(width, this@Plates.height)
        val logo = logos.get(c.logo, ask)
        val light = isLight(c, logo)
        val back = if (c.logo.isEmpty()) tones.bar(c.hue).lit else if (light) tones.plateLight else tones.plateDark
        drawRoundRect(back, at, all, round)
        drawRoundRect(tones.line, at, all, round, hair)
        if (logo != null) return image(logo, x, y)
        val name = names[c.name] ?: shortName(c.name).also { names[c.name] = it }
        val laid = texts.get(c, short[minOf(name.length, short.lastIndex)], name, width.toInt()) ?: return
        words(laid, x + (width - laid.size.width) / 2, y, this@Plates.height, if (c.logo.isEmpty()) tones.ink1 else if (light) tones.plateLightInk else tones.plateDarkInk)
    }

    /** Whole, with room around it. */
    private fun DrawScope.image(logo: ImageBitmap, x: Float, y: Float) {
        val w = width * 0.8f
        val h = this@Plates.height * 0.76f
        val by = minOf(w / logo.width, h / logo.height)
        val dw = logo.width * by
        val dh = logo.height * by
        drawImage(
            logo, IntOffset.Zero, IntSize(logo.width, logo.height), IntOffset((x + (width - dw) / 2).toInt(), (y + (this@Plates.height - dh) / 2).toInt()), IntSize(dw.toInt(), dh.toInt()),
            filterQuality = FilterQuality.Low,
        )
    }
}
