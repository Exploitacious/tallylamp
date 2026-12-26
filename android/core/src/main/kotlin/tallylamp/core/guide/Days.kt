package tallylamp.core.guide

/** One channel's programs over all its days, for a list with the days above it. [all] is in order. */
class Days(val all: List<Program>, private val wall: WallClock) {
    /** The midnights the days begin with, and which program is the first of each. A program that runs over midnight belongs to the day it began. */
    val starts: LongArray
    private val firsts: IntArray

    init {
        val days = ArrayList<Long>()
        val at = ArrayList<Int>()
        for ((i, p) in all.withIndex()) {
            val day = wall.midnight(p.start)
            if (days.isEmpty() || day > days.last()) {
                days += day
                at += i
            }
        }
        starts = days.toLongArray()
        firsts = at.toIntArray()
    }

    /** Which day a program is of: an index of [starts]. */
    fun dayOf(index: Int): Int {
        var d = 0
        while (d < firsts.lastIndex && firsts[d + 1] <= index) d++
        return d
    }

    fun begins(index: Int): Boolean {
        for (f in firsts) if (f == index) return true
        return false
    }

    /** The program that is on at [t], or the next one after it; the last one when it is all over. */
    fun at(t: Long): Int = all.indexOfFirst { it.stop > t }.let { if (it >= 0) it else maxOf(0, all.lastIndex) }

    /** The same hour some days on, and from the last day around to the first. */
    fun beside(index: Int, by: Int): Int {
        if (starts.size < 2) return index
        val p = all.getOrNull(index) ?: return index
        val day = dayOf(index)
        val to = Math.floorMod(day + by, starts.size)
        val t = wall.daysOn(maxOf(p.start, starts[day]), Math.round((starts[to] - starts[day]).toDouble() / DAY).toInt())
        val last = if (to < firsts.lastIndex) firsts[to + 1] - 1 else all.lastIndex
        return at(t).coerceIn(firsts[to], last)
    }
}
