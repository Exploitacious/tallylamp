package tallylamp.core.pictures

import kotlin.math.abs
import tallylamp.core.watch.Way

/** Where a picture stands, in dp from the top left corner of the page. */
data class Spot(val x: Float, val y: Float, val width: Float, val height: Float) {
    val centerX get() = x + width / 2
    val centerY get() = y + height / 2
}

/** The pictures of a page, and where one more would come: null when that is no place among them, and is asked for below them. */
data class Arranged(val spots: List<Spot>, val more: Spot?)

/**
 * Several pictures on one page, up to [MOST]. They are of one size, beside each other and from the third on two by two; or one is large, and the others stand in a column beside it.
 * All of them have the shape of a television, and room for a line of words under them.
 */
object Tiles {
    const val MOST = 4
    private const val WORDS = 24f
    private const val GAP = 16f

    /** [large]: which of them is the large one, or null. In a room of [width] by [height], everything stands in its middle. */
    fun of(n: Int, large: Int?, width: Float, height: Float): Arranged {
        require(n in 1..MOST) { "$n pictures" }
        val big = large?.takeIf { it in 0 until n && n > 1 }
        return if (big == null) even(n, width, height) else oneLarge(n, big, width, height)
    }

    private fun even(n: Int, width: Float, height: Float): Arranged {
        val rows = if (n > 2) 2 else 1
        // As wide as two beside each other can be, or as high as the rows let them.
        val w = minOf((width - GAP) / 2, ((height - GAP * (rows - 1)) / rows - WORDS) * 16 / 9)
        val h = w * 9 / 16
        val left = (width - 2 * w - GAP) / 2
        val top = (height - rows * (h + WORDS) - (rows - 1) * GAP) / 2
        val all = List(maxOf(2, rows * 2)) { i -> Spot(left + i % 2 * (w + GAP), top + i / 2 * (h + WORDS + GAP), w, h) }
        return Arranged(all.take(n), all.getOrNull(n))
    }

    private fun oneLarge(n: Int, big: Int, width: Float, height: Float): Arranged {
        val small = minOf(width * 0.27f, ((height - 2 * GAP) / 3 - WORDS) * 16 / 9)
        val large = minOf(width - small - GAP, (height - WORDS) * 16 / 9)
        val left = (width - large - GAP - small) / 2
        val top = (height - large * 9 / 16 - WORDS) / 2
        val high = small * 9 / 16
        // The column begins at the top of the large one; three of them are a little higher than that.
        val column = minOf(top, (height - 3 * (high + WORDS) - 2 * GAP) / 2)
        fun side(i: Int) = Spot(left + large + GAP, column + i * (high + WORDS + GAP), small, high)
        var beside = 0
        val spots = List(n) { i -> if (i == big) Spot(left, top, large, large * 9 / 16) else side(beside++) }
        return Arranged(spots, if (n < MOST) side(beside) else null)
    }

    /** What an arrow leads to from [from]: the nearest that lies that way, and rather one that is straight ahead. Null when there is none, and then the ring stays where it is. */
    fun beside(spots: List<Spot>, from: Int, way: Way): Int? {
        val here = spots.getOrNull(from) ?: return null
        return spots.indices.filter { it != from }.mapNotNull { i ->
            val s = spots[i]
            val (ahead, aside) = when (way) {
                Way.LEFT -> here.centerX - s.centerX to here.centerY - s.centerY
                Way.RIGHT -> s.centerX - here.centerX to here.centerY - s.centerY
                Way.UP -> here.centerY - s.centerY to here.centerX - s.centerX
                Way.DOWN -> s.centerY - here.centerY to here.centerX - s.centerX
            }
            val edge = if (way == Way.LEFT || way == Way.RIGHT) (here.width + s.width) / 2 else (here.height + s.height) / 2
            // Beside each other and not half behind: two in a column are not left of one another because one is a dot wider.
            if (ahead < edge * 0.9f) null else i to ahead + 2 * abs(aside)
        }.minByOrNull { it.second }?.first
    }
}
