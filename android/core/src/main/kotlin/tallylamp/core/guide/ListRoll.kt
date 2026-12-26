package tallylamp.core.guide

import kotlin.math.abs
import kotlin.math.exp

/** Where a step of [delta] leads in a list of [total]: to its end when there are not that many, and from the end [around] to the other one. */
internal fun roundTo(at: Int, delta: Int, total: Int, around: Boolean): Int {
    val to = (at + delta).coerceIn(0, total - 1)
    return if (to != at || !around) to else if (delta < 0) total - 1 else 0
}

/** Held this long, a list goes faster. */
fun strideOf(repeat: Int): Int = when {
    repeat < 8 -> 1
    repeat < 24 -> 2
    repeat < 48 -> 4
    else -> 8
}

/**
 * A list that is driven by keys and drawn by hand, such as the groups or the channels over the picture: which row somebody is on, and which stand at the top while it scrolls there. It asks for no
 * memory, and knows nothing of what is in the rows. Used from one thread.
 */
class ListRoll {
    var count = 0
        private set
    var index = 0
        private set

    /** The row at the top, as drawn now, and the one it is on its way to. */
    var top = 0f
        private set
    var target = 0
        private set

    /** Rows that fit whole. */
    var full = 1
        private set
    private var placed = false

    /** It has just opened and was not drawn yet: only the first drawing knows how many rows there are room for. */
    private var fresh = false

    fun size(count: Int, full: Int) {
        val same = count == this.count && full == this.full
        this.count = count
        this.full = maxOf(1, full)
        if (same) return
        index = index.coerceIn(0, maxOf(0, count - 1))
        if (fresh) open(index) else follow()
    }

    /** Puts somebody on a row at once, as when a list opens: in the middle where it can be. */
    fun open(at: Int) {
        index = at.coerceIn(0, maxOf(0, count - 1))
        target = (index - full / 2).coerceIn(0, maxOf(0, count - full))
        top = target.toFloat()
        placed = true
        fresh = true
    }

    /** False at an end that is not gone around. */
    fun move(by: Int, around: Boolean = false): Boolean {
        if (count == 0) return false
        val to = roundTo(index, by, count, around)
        if (to == index) return false
        index = to
        follow()
        return true
    }

    fun to(at: Int) {
        index = at.coerceIn(0, maxOf(0, count - 1))
        follow()
    }

    private fun follow() {
        val margin = if (full > 2) 1 else 0
        var t = target
        if (index < t + margin) t = index - margin
        if (index > t + full - 1 - margin) t = index - full + 1 + margin
        target = t.coerceIn(0, maxOf(0, count - full))
        if (!placed) {
            top = target.toFloat()
            placed = true
        }
    }

    /** The list changed and what somebody is on stands [by] rows further: nothing moves on the screen. */
    fun shift(by: Int) {
        index = (index + by).coerceIn(0, maxOf(0, count - 1))
        target = (target + by).coerceIn(0, maxOf(0, count - full))
        top = (top + by).coerceIn(0f, maxOf(0f, (count - full).toFloat()))
    }

    /** One step of a smooth scroll; true while there is more to do. [quick]: at once, for whoever wants less movement. */
    fun advance(millis: Long, quick: Boolean = false): Boolean {
        fresh = false
        val dy = target - top
        if (dy == 0f) return false
        if (quick) {
            top = target.toFloat()
            return false
        }
        if (abs(dy) > full * 1.5f) top = target - (if (dy > 0) full else -full) * 0.5f
        top = (target - (target - top) * exp(-millis / 90.0)).toFloat()
        if (abs(target - top) < 0.01f) top = target.toFloat()
        return top != target.toFloat()
    }
}
