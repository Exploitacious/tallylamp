package tallylamp.player

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
import android.graphics.Rect
import android.graphics.Typeface
import android.text.SpannableStringBuilder
import android.util.TypedValue
import android.view.SurfaceView
import android.view.View
import android.widget.FrameLayout
import androidx.annotation.OptIn
import androidx.media3.common.text.Cue
import androidx.media3.common.util.UnstableApi
import androidx.media3.ui.CaptionStyleCompat
import androidx.media3.ui.SubtitleView
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.math.roundToInt

/**
 * The picture and the words over it. There is one for as long as the activity lives: it moves between the
 * whole screen and a corner of the guide, and is never made anew, because a new surface is a black one.
 */
@SuppressLint("ViewConstructor")
@OptIn(UnstableApi::class)
class PictureFrame internal constructor(context: Context) : FrameLayout(context) {
    internal val surface = SurfaceView(context)
    private val words = SubtitleView(context)
    private val cover = View(context)
    private var shape = Shape.FIT
    private var zoom = 1f
    private var percent = 100

    /** The cues as they came: how they are laid out goes by the size that holds now. */
    private var said: List<Cue> = emptyList()

    /** What the picture was last fitted into, and its proportions. The player's own thread looks at them before it shows a picture. */
    @Volatile
    private var room = Room(0, 0, Shape.FIT, 1f)

    @Volatile
    private var has = Proportions()

    init {
        addView(surface)
        addView(cover, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        addView(words)
        cover.setBackgroundColor(Color.BLACK)
        cover.visibility = GONE
        words.setApplyEmbeddedFontSizes(false)
        isFocusable = false
        descendantFocusability = FOCUS_BLOCK_DESCENDANTS
        look(WordLook())
    }

    /** A picture like [next] is there. */
    internal fun picture(next: Proportions) {
        if (next == has) return
        has = next
        requestLayout()
    }

    /**
     * On the player's own thread, before a picture like [next] is let go to the screen for [dueNs]. When it has another shape than the last one it waits
     * here for the round of the screen in which the frame is laid out for it, and both are seen for the first time in the same refresh.
     * A frame that follows its picture is a round late, and the picture is squeezed until then; a picture that waits until its
     * frame is drawn leaves the last one squeezed in it for just as long.
     */
    internal fun await(next: Proportions, dueNs: Long) {
        if (!isAttachedToWindow || room.let { it.size(next) == it.size(has) }) return
        val turn = CountDownLatch(1)
        postOnAnimation(object : Runnable {
            override fun run() {
                // A picture in the middle of something is let go a little ahead of its time, and the ones before it are still to be seen.
                if (dueNs - System.nanoTime() > ROUND_NS) return postOnAnimation(this)
                picture(next)
                turn.countDown()
            }
        })
        turn.await(LATE_MS, TimeUnit.MILLISECONDS) // more than that is a main thread that is busy, and late is worse than squeezed
    }

    internal fun shape(s: Shape, by: Float) {
        shape = s
        zoom = by
        requestLayout()
    }

    internal fun cover(on: Boolean) {
        cover.visibility = if (on) VISIBLE else GONE
    }

    /** The words on the screen; empty for subtitles that are pictures. */
    @Volatile
    var saying: List<String> = emptyList()
        private set

    /** How many subtitles that are pictures are on the screen. */
    @Volatile
    internal var drawn = 0
        private set

    /** So much at the right of the frame, in dots, lies under something: words stand beside that and not under it, and somebody who tries which ones are right sees all of them. */
    var aside = 0
        set(dots) {
            if (field == dots) return
            field = dots
            requestLayout()
        }

    /** And so much at its lower edge, such as the banner: words rise above it. */
    var under = 0
        set(dots) {
            if (field == dots) return
            field = dots
            requestLayout()
        }

    /** The same at its upper edge, for a banner that lies there. */
    var over = 0
        set(dots) {
            if (field == dots) return
            field = dots
            requestLayout()
        }

    /**
     * So much at the top and at the bottom is covered, and the words are laid out for it now and not in the next pass: what says it is in the middle of laying itself out, and would otherwise be drawn
     * once over the words.
     */
    fun clear(top: Int, bottom: Int) {
        if (top == over && bottom == under) return
        over = top
        under = bottom
        lays()
    }

    /** What lies over the picture for a while, such as a sentence in passing or a card in the corner, in the window's dots. */
    private var lies: List<Rect> = emptyList()

    /** These lie over it now, wherever they stand: words keep off those that are on this frame ([keptOff]). */
    fun keeps(off: List<Rect>) {
        if (off == lies) return
        lies = off.toList()
        requestLayout()
        lays()
    }

    private fun lays() {
        if (!isLaidOut) return
        measure(exactly(width), exactly(height))
        layout(left, top, right, bottom)
    }

    /** What the words keep off at the head and the foot, as they were last measured. */
    private var kept = 0 to 0

    private fun covered(w: Int, h: Int): Pair<Int, Int> {
        if (lies.isEmpty()) return over to under
        val at = IntArray(2).also(::getLocationInWindow)
        return keptOff(h, over, under, lies.filter { it.right > at[0] && it.left < at[0] + w }.map { it.top - at[1] to it.bottom - at[1] })
    }

    /** Subtitles that are pictures have their place in the whole picture: a sheet beside them leaves them where they are. */
    private val moved get() = if (drawn == 0) aside else 0

    internal fun say(cues: List<Cue>) {
        if ((aside + under + over > 0 || lies.isNotEmpty()) && (drawn > 0) != cues.any { it.bitmap != null }) requestLayout()
        drawn = cues.count { it.bitmap != null }
        saying = cues.mapNotNull { it.text?.toString() }
        said = cues
        lay()
    }

    private fun lay() = words.setCues(
        rowBlocks(said.map { c -> c.line.takeIf { c.bitmap == null && c.text != null && c.lineType == Cue.LINE_TYPE_NUMBER && it != Cue.DIMEN_UNSET } }, percent).map { block ->
            val first = said[block.first()]
            if (block.size == 1) first
            else first.buildUpon().setText(SpannableStringBuilder().also { all -> block.forEachIndexed { i, n -> if (i > 0) all.append('\n'); all.append(said[n].text) } }).build()
        },
    )

    internal fun look(l: WordLook) {
        percent = l.percent
        lay()
        requestLayout()
        val back = when (l.back) {
            WordLook.Back.BOX -> 0xB8000000.toInt()
            WordLook.Back.SOLID -> Color.BLACK
            WordLook.Back.NONE -> Color.TRANSPARENT
        }
        words.setStyle(
            CaptionStyleCompat(
                Color.WHITE, back, Color.TRANSPARENT,
                if (l.back == WordLook.Back.NONE) CaptionStyleCompat.EDGE_TYPE_OUTLINE else CaptionStyleCompat.EDGE_TYPE_NONE,
                Color.BLACK, Typeface.DEFAULT,
            ),
        )
    }

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val h = MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w, h)
        cover.measure(exactly(w), exactly(h))
        // A surface is not cut off at the edge of what holds it. It may reach over the edge of the screen, but in a
        // corner of the guide it would lie over the guide, so there all of the picture is shown.
        val whole = w >= rootView.width && h >= rootView.height
        room = Room(w, h, if (whole || shape == Shape.STRETCH) shape else Shape.FIT, zoom)
        val s = room.size(has)
        surface.measure(exactly(s.first), exactly(s.second))
        measuresWords(w, h)
    }

    private fun measuresWords(w: Int, h: Int) {
        // Words belong into the picture where it is narrower than the frame, and may use the bars above and below.
        val wide = minOf(w, surface.measuredWidth)
        kept = covered(w, h)
        val free = (h - kept.first - kept.second).coerceAtLeast(h / LEAST)
        words.setFixedTextSize(TypedValue.COMPLEX_UNIT_PX, wordHigh(percent, h, free))
        // Pictures of words would be pulled out of shape in a lower part of the frame, so what holds them is made smaller as one.
        if (drawn > 0 && h > 0) words.measure(exactly((wide.toLong() * free / h).toInt()), exactly(free))
        else words.measure(exactly((wide - moved).coerceAtLeast(w / 3)), exactly(free))
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        // Where the frame stands is known only now, and what lies on it goes by that.
        if (covered(r - l, b - t) != kept) measuresWords(r - l, b - t)
        for (v in listOf(surface, cover, words)) {
            val x = if (v === words && moved > 0) maxOf(0, (r - l - surface.measuredWidth) / 2) else (r - l - v.measuredWidth) / 2
            val y = if (v === words && kept.first + kept.second > 0) kept.first else (b - t - v.measuredHeight) / 2
            v.layout(x, y, x + v.measuredWidth, y + v.measuredHeight)
        }
    }

    private fun exactly(size: Int) = MeasureSpec.makeMeasureSpec(size, MeasureSpec.EXACTLY)

    private companion object {
        /** However much lies over the picture, this part of its height stays for the words. */
        const val LEAST = 4
        const val ROUND_NS = 25_000_000L
        const val LATE_MS = 100L
    }
}

/**
 * Dots that words keep off at the head and at the foot of a frame [high]. [top] and [bottom] are taken already, as by the banner, and each of [lies] is something over the frame, from its upper to its
 * lower edge, counted from the frame's upper one: what is in the upper half sends the words below it, what is in the lower one above it.
 */
internal fun keptOff(high: Int, top: Int, bottom: Int, lies: List<Pair<Int, Int>>): Pair<Int, Int> =
    lies.filter { (from, to) -> to > 0 && from < high }
        .fold(top to bottom) { (up, down), (from, to) -> if (from + to < high) maxOf(up, to) to down else up to maxOf(down, high - from) }

/**
 * How high the letters of subtitles are, in dots, in a frame [h] high of which [free] is for them. The chosen size goes by the whole frame, so words that stand above a banner are as large as
 * without it. Only where so little is free that three lines would not fit are they smaller.
 */
internal fun wordHigh(percent: Int, h: Int, free: Int): Float = minOf(0.054f * percent.coerceIn(50, 250) / 100f * h, free / 4f)

/**
 * Which cues are shown as one. Captions of the old kind give each row of the screen a place of its own. In letters larger than the rows were made for, a long row wraps and would lie over the
 * next one, so above that size the rows of one half of the picture ([lines] below 0 count from its foot) are one block, in their order. Two cues on one line stand beside each other, as two speakers
 * do: a half that has such a pair is left as it is. [lines]: null for what is no row.
 */
internal fun rowBlocks(lines: List<Float?>, percent: Int): List<List<Int>> {
    if (percent <= 100) return lines.indices.map(::listOf)
    val (rows, rest) = lines.indices.partition { lines[it] != null }
    return rest.map(::listOf) + rows.groupBy { lines[it]!! < 0 }.values.flatMap { half ->
        if (half.distinctBy { lines[it] }.size < half.size) half.map(::listOf) else listOf(half.sortedBy { lines[it] })
    }
}

/** The dots of a picture, and how much wider than high one of them is, which for old channels is not 1. */
internal data class Proportions(val width: Int = 0, val height: Int = 0, val dot: Float = 1f) {
    val ratio: Float get() = if (height > 0) width * dot / height else 0f
}

private data class Room(val w: Int, val h: Int, val shape: Shape, val zoom: Float) {
    fun size(p: Proportions) = fitted(w, h, p.ratio, p.width to p.height, shape, zoom)
}

/** How large the picture is drawn in a frame of [w] by [h]. [ratio] 0: nobody knows its shape yet, so it fills the frame. */
internal fun fitted(w: Int, h: Int, ratio: Float, dots: Pair<Int, Int>, shape: Shape, zoom: Float): Pair<Int, Int> {
    if (ratio <= 0f || w <= 0 || h <= 0) return w to h
    val wider = ratio > w.toFloat() / h
    val fit = if (wider) w to (w / ratio).roundToInt() else (h * ratio).roundToInt() to h
    return when (shape) {
        Shape.STRETCH -> w to h
        Shape.FIT -> fit
        Shape.ZOOM -> (fit.first * zoom).roundToInt() to (fit.second * zoom).roundToInt()
        Shape.FILL -> if (wider) (h * ratio).roundToInt() to h else w to (w / ratio).roundToInt()
        Shape.ONE_TO_ONE -> if (dots.second <= 0) fit else (dots.second * ratio).roundToInt() to dots.second
    }
}
