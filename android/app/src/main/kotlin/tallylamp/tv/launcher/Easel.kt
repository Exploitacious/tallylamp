package tallylamp.tv.launcher

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ComposeShader
import android.graphics.LinearGradient
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.text.LineBreaker
import android.os.Build
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import android.text.TextUtils
import androidx.compose.ui.graphics.toArgb
import androidx.core.graphics.ColorUtils
import tallylamp.core.launcher.Face
import tallylamp.tv.R
import tallylamp.tv.kit.shortName
import tallylamp.tv.kit.toneOf
import tallylamp.tv.look.Tones

/**
 * Draws the tiles for the box's home screen, 640 by 360, in the look of the app (docs/DESIGN.md). They are seen small, from three meters away, beside those of other apps and without a word beside
 * them: so the name is large and always in the same place, at the lower left, over the bar with which a launcher shows how far somebody is, and clear of the corners, which it cuts round.
 */
internal class Easel(app: Context) {
    private val tones = Tones.of()
    private val archivo = app.resources.getFont(R.font.archivo)
    private val sheet = Bitmap.createBitmap(WIDE, HIGH, Bitmap.Config.ARGB_8888)
    private val on = Canvas(sheet)
    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val picture = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
    private val ink1 = tones.ink1.toArgb()
    private val ink2 = tones.overInk2.toArgb()

    private fun pen(width: Int, weight: Int, tight: Boolean = false) = TextPaint(Paint.ANTI_ALIAS_FLAG or Paint.SUBPIXEL_TEXT_FLAG).apply {
        typeface = archivo
        fontVariationSettings = "'wght' $weight, 'wdth' $width"
        fontFeatureSettings = "tnum"
        letterSpacing = if (tight) -0.015f else 0f
    }

    private val name = pen(112, 660, tight = true)
    private val quiet = pen(96, 520)

    /** [art]: a picture of the house by its id, about so many pixels wide. What comes back is good until the next one is drawn. */
    fun draw(f: Face, art: (String, Int) -> Bitmap?): Bitmap {
        val wide = f.wide.ifEmpty { null }?.let { art(it, WIDE) }
        val poster = if (wide == null) f.poster.ifEmpty { null }?.let { art(it, 360) } else null
        // A picture that is hardly wider than high is a poster, whatever it was called.
        when {
            wide != null && wide.width * 5 >= wide.height * 6 -> overWide(f, wide)
            wide != null || poster != null -> besidePoster(f, (poster ?: wide)!!)
            f.sides.size == 2 -> game(f)
            f.channel.isNotEmpty() -> channel(f, f.logo.ifEmpty { null }?.let { art(it, 360) })
            else -> nameAlone(f)
        }
        return sheet
    }

    // ---- the kinds of tiles ----

    /** The picture is all of it, and the words stand on a shade that reaches as high as they do and is gone before anybody sees where it ends. A picture that is dark there needs less of it. */
    private fun overWide(f: Face, it: Bitmap) {
        cover(it)
        val top = words(f, SIDE, WIDE - 2 * SIDE, lines = 2, sizes = 58 downTo 40, draws = false)
        val dark = tones.glass0.toArgb()
        val need = (0.5f + 1.4f * brightest(top.toInt())).coerceAtMost(1f)
        val up = LinearGradient(0f, top - 96f, 0f, HIGH.toFloat(), intArrayOf(0, with(dark, 0.34f * need), with(dark, 0.74f * need), with(dark, 0.9f * need), with(dark, 0.94f * need)), floatArrayOf(0f, 0.2f, 0.42f, 0.7f, 1f), Shader.TileMode.CLAMP)
        val along = LinearGradient(0f, 0f, WIDE.toFloat(), 0f, intArrayOf(dark, dark, with(dark, 0.62f)), floatArrayOf(0f, 0.45f, 1f), Shader.TileMode.CLAMP)
        fill.color = dark // a shader is as clear as the color that was there before it
        fill.shader = ComposeShader(up, along, PorterDuff.Mode.DST_IN)
        on.drawRect(0f, 0f, WIDE.toFloat(), HIGH.toFloat(), fill)
        fill.shader = null
        words(f, SIDE, WIDE - 2 * SIDE, lines = 2, sizes = 58 downTo 40)
    }

    /** The poster whole, on its own color with the ring of a test card behind it, as on a title's page. */
    private fun besidePoster(f: Face, it: Bitmap) {
        val ground = toneOf(f.tone)?.toArgb()?.let(::ground) ?: tones.bar(f.hue).wash.toArgb()
        on.drawColor(ground)
        val high = HIGH - 2f * EDGE
        val broad = minOf(high * it.width / it.height, WIDE * 0.42f)
        val at = RectF(WIDE - EDGE - broad, EDGE, WIDE - EDGE, HIGH - EDGE)
        ring(at.centerX(), at.centerY(), ColorUtils.blendARGB(ground, ink1, 0.07f))
        round(at, 18f) { on.drawBitmap(it, whole(it, at), at, picture) }
        words(f, SIDE, at.left - SIDE - 20f, lines = 4, sizes = 50 downTo 32)
    }

    /** The logo on its plate, and what is on. */
    private fun channel(f: Face, logo: Bitmap?) {
        val bar = tones.bar(f.hue)
        on.drawColor(bar.wash.toArgb())
        ring(WIDE * 0.82f, HIGH * 0.42f, bar.lit.toArgb())
        val at = RectF(SIDE, 32f, SIDE + 208f, 32f + 130f)
        plate(at, f, logo)
        words(f, SIDE, WIDE - 2 * SIDE, lines = 2, sizes = 56 downTo 38, below = at.bottom + 8f)
    }

    /** The two names, one under the other as on a scoreboard, both in one size. */
    private fun game(f: Face) {
        val bar = tones.bar(f.hue)
        on.drawColor(bar.wash.toArgb())
        ring(WIDE * 0.82f, HIGH * 0.42f, bar.lit.toArgb())
        val room = WIDE - 2 * SIDE
        val size = (74 downTo SMALLEST).firstOrNull { s -> f.sides.all { name.apply { textSize = s.toFloat() }.measureText(it) <= room } } ?: SMALLEST
        name.textSize = size.toFloat()
        name.color = ink1
        var y = quietly(f, SIDE, room) - GAP - 4f - name.descent() * 0.6f
        for (side in f.sides.reversed()) {
            on.drawText(TextUtils.ellipsize(side, name, room, TextUtils.TruncateAt.END).toString(), SIDE, y, name)
            y -= size * 1.12f
        }
        fill.color = bar.mark.toArgb()
        on.drawRoundRect(RectF(SIDE, 40f, SIDE + 56f, 50f), 3f, 3f, fill)
    }

    /** Nothing but a name: then that is the picture. */
    private fun nameAlone(f: Face) {
        val ground = toneOf(f.tone)?.toArgb()?.let(::ground) ?: tones.bar(f.hue).wash.toArgb()
        on.drawColor(ground)
        ring(WIDE * 0.82f, HIGH * 0.42f, ColorUtils.blendARGB(ground, ink1, 0.07f))
        words(f, SIDE, WIDE - 2 * SIDE, lines = 3, sizes = 66 downTo 40)
    }

    // ---- words ----

    /** The name and the quiet line, which stands on the same height in every tile. Returns where they begin. */
    private fun words(f: Face, x: Float, room: Float, lines: Int, sizes: IntProgression, below: Float = 24f, draws: Boolean = true): Float {
        val top = quietly(f, x, room, draws) - GAP
        val it = fitted(f.title, room.toInt(), lines, sizes, top - below)
        if (draws) {
            on.save()
            on.translate(x, top - it.height)
            it.draw(on)
            on.restore()
        }
        return top - it.height
    }

    /**
     * As large as it can be without breaking a word, then in one line more, and cut off only when that is too much as well. A single word that is longer than the tile goes below the smallest size before it
     * is broken.
     */
    private fun fitted(text: String, room: Int, lines: Int, sizes: IntProgression, high: Float): StaticLayout {
        name.color = ink1
        val longest = text.split(' ').maxByOrNull { name.measureText(it) }.orEmpty()
        fun fits(size: Int) = name.apply { textSize = size.toFloat() }.measureText(longest) <= room
        fun whole(lines: Int) = laid(text, room, lines).takeIf { it.lineCount <= lines && it.height <= high && it.getEllipsisCount(it.lineCount - 1) == 0 }
        for (s in sizes step 2) if (fits(s)) whole(lines)?.let { return it }
        for (s in sizes.last downTo 26 step 2) if (fits(s)) break
        return whole(lines + 1) ?: laid(text, room, lines)
    }

    private fun laid(text: String, room: Int, lines: Int): StaticLayout = StaticLayout.Builder.obtain(text, 0, text.length, name, room)
        .setAlignment(Layout.Alignment.ALIGN_NORMAL).setIncludePad(false).setLineSpacing(0f, 0.98f).setMaxLines(lines).setEllipsize(TextUtils.TruncateAt.END)
        .setBreakStrategy(if (Build.VERSION.SDK_INT >= 29) LineBreaker.BREAK_STRATEGY_BALANCED else Layout.BREAK_STRATEGY_BALANCED).setHyphenationFrequency(Layout.HYPHENATION_FREQUENCY_NONE).build()

    /** What is on, and until when: the hour is always whole, on a line of its own when there is no room beside it. Returns where the line begins, for what stands over it. */
    private fun quietly(f: Face, x: Float, room: Float, draws: Boolean = true): Float {
        quiet.textSize = SMALL
        quiet.color = ink2
        val lamp = if (f.on) 28f else 0f
        val one = listOf(f.line, f.until).filter { it.isNotEmpty() }.joinToString(", ")
        val rows = when {
            one.isEmpty() -> return FOOT
            f.line.isEmpty() -> listOf(one.replaceFirstChar { it.uppercase() })
            f.until.isEmpty() || quiet.measureText(one) <= room - lamp -> listOf(one)
            room < WIDE * 0.7f -> listOf(f.line, f.until.replaceFirstChar { it.uppercase() })
            else -> listOf(TextUtils.ellipsize(f.line, quiet, room - lamp - quiet.measureText(", ${f.until}"), TextUtils.TruncateAt.END).toString() + ", ${f.until}")
        }
        var y = FOOT - quiet.descent()
        for ((i, row) in rows.withIndex().reversed()) {
            val at = if (i == 0) x + lamp else x
            if (draws) on.drawText(TextUtils.ellipsize(row, quiet, room - (at - x), TextUtils.TruncateAt.END).toString(), at, y, quiet)
            if (draws && i == 0 && f.on) { // on the air, which the words say too
                fill.color = tones.lamp.toArgb()
                on.drawCircle(x + 9f, y - SMALL * 0.34f, 9f, fill)
            }
            y -= SMALL * 1.18f
        }
        return y + SMALL * 1.18f + quiet.ascent()
    }

    // ---- shapes ----

    private fun plate(at: RectF, f: Face, logo: Bitmap?) {
        val light = f.plate == "light"
        fill.color = (if (logo == null) tones.bar(f.hue).lit else if (light) tones.plateLight else tones.plateDark).toArgb()
        on.drawRoundRect(at, 16f, 16f, fill)
        hairline(at, 16f)
        if (logo != null) {
            val room = RectF(at).apply { inset(at.width() * 0.12f, at.height() * 0.14f) }
            val by = minOf(room.width() / logo.width, room.height() / logo.height)
            val w = logo.width * by / 2
            val h = logo.height * by / 2
            on.drawBitmap(logo, null, RectF(room.centerX() - w, room.centerY() - h, room.centerX() + w, room.centerY() + h), picture)
            return
        }
        // No logo: the shortest form of its name, drawn like one.
        val short = shortName(f.channel)
        name.color = ink1
        name.textSize = minOf(54f, 54f * at.width() * 0.84f / name.apply { textSize = 54f }.measureText(short))
        on.drawText(short, at.centerX() - name.measureText(short) / 2, at.centerY() - (name.ascent() + name.descent()) / 2, name)
    }

    private fun ring(x: Float, y: Float, color: Int) {
        fill.color = color
        fill.style = Paint.Style.STROKE
        fill.strokeWidth = 44f
        on.drawCircle(x, y, 172f, fill)
        fill.style = Paint.Style.FILL
    }

    /** All of the sheet, from its middle; of a picture that is higher than that the upper part, where faces are. */
    private fun cover(it: Bitmap) {
        val by = maxOf(WIDE.toFloat() / it.width, HIGH.toFloat() / it.height)
        on.drawBitmap(it, Matrix().apply { setScale(by, by); postTranslate((WIDE - it.width * by) / 2, (HIGH - it.height * by) * 0.3f) }, picture)
    }

    /** The part of a poster that has the shape of [at], from its middle. */
    private fun whole(it: Bitmap, at: RectF): Rect {
        val by = minOf(it.width / at.width(), it.height / at.height())
        val w = (at.width() * by / 2).toInt()
        val h = (at.height() * by / 2).toInt()
        return Rect(it.width / 2 - w, it.height / 2 - h, it.width / 2 + w, it.height / 2 + h)
    }

    /** With the corners of a tube, and a hairline that keeps a dark picture apart from a dark ground. */
    private fun round(at: RectF, corner: Float, what: () -> Unit) {
        on.save()
        on.clipPath(Path().apply { addRoundRect(at, corner, corner, Path.Direction.CW) })
        what()
        on.restore()
        hairline(at, corner)
    }

    private fun hairline(at: RectF, corner: Float) {
        fill.color = tones.lineStrong.toArgb()
        fill.style = Paint.Style.STROKE
        fill.strokeWidth = 2f
        on.drawRoundRect(at, corner, corner, fill)
        fill.style = Paint.Style.FILL
    }

    /** How bright it is behind the words, from 0 to 1, but for its brightest twentieth: a star is no snow. */
    private fun brightest(top: Int): Float = (top..FOOT.toInt() step 8).flatMap { y -> (SIDE.toInt() until WIDE - SIDE.toInt() step 12).map { x -> Color.luminance(sheet.getPixel(x, y)) } }.sorted().let { it[it.size * 19 / 20] }

    private fun with(color: Int, alpha: Float) = ColorUtils.setAlphaComponent(color, (alpha * 255).toInt())

    /** The title's own color, as dark as white words need it. */
    private fun ground(tone: Int): Int {
        val glass = tones.glass0.toArgb()
        return (0..10).map { ColorUtils.blendARGB(tone, glass, it / 10f) }.first { ColorUtils.calculateContrast(ink1, it) >= 9 || it == glass }
    }

    companion object {
        const val WIDE = 640
        const val HIGH = 360

        /** Rises when the same thing is drawn otherwise: then what an older app has drawn is made anew. */
        const val STYLE = 1

        private const val SIDE = 38f
        private const val EDGE = 24f

        /** Under it is the bar of a launcher, in the lower eighth. */
        private const val FOOT = 304f
        private const val GAP = 6f
        private const val SMALL = 33f
        private const val SMALLEST = 35
    }
}
