package tallylamp.core.watch

import tallylamp.core.wire.Chapter
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Program

/**
 * The line of time under the picture, in the server's time: unix seconds of a channel, seconds of a film. [parts] are the programs or chapters it is made of, each drawn with a small gap
 * after it.
 */
data class TimeLine(
    val from: Double,
    val to: Double,
    /** The earliest moment that can be gone to; negative infinity where the archive goes on. */
    val reach: Double,
    /** Up to here there is something to see: the newest moment of a channel, the end of a film. */
    val until: Double,
    val parts: List<Part> = emptyList(),
) {
    data class Part(val from: Double, val to: Double, val name: String, val hue: String = "")

    /** Where a moment is on it, from 0 to 1. */
    fun share(at: Double): Float = if (to <= from) 0f else ((at - from) / (to - from)).coerceIn(0.0, 1.0).toFloat()

    fun part(at: Double): Part? = parts.firstOrNull { at >= it.from && at < it.to }

    companion object {
        /** A line that is shorter than this, in seconds, would jump with every minute of a channel without listings. */
        private const val SHORTEST = 1800.0

        /**
         * A channel at [at]. The line is the program that is watched; from the one before the present on it reaches up to the end of what is on now, so that somebody who has gone back a
         * little sees both where they are and where now is.
         */
        fun of(live: LiveInfo, edge: Double, at: Double): TimeLine {
            val reach = if (live.catchup > 0) Double.NEGATIVE_INFINITY else live.windowStart.toDouble()
            val over = live.ends > 0 // something from the past, with an end
            val until = if (over) live.ends.toDouble() else edge
            val all = live.programs.sortedBy { it.s }
            val i = all.indexOfLast { at >= it.s && at < it.e }
            if (i < 0) {
                val from = minOf(at, maxOf(live.windowStart.toDouble(), until - 3600), until - SHORTEST)
                return TimeLine(from, until, reach, until)
            }
            val here = all[i]
            val now = all.indexOfLast { edge >= it.s && edge < it.e }
            val last = if (!over && now in i..i + 1) all[now] else here
            val parts = all.filter { it.s >= here.s && it.e <= last.e }.map(::partOf)
            return TimeLine(here.s.toDouble(), last.e.toDouble(), reach, until, parts)
        }

        private fun partOf(p: Program) = Part(p.s.toDouble(), p.e.toDouble(), p.t, p.h)

        /** A film. Chapters without a name of their own ("Chapter 7") are borders and are not said. */
        fun of(duration: Double, chapters: List<Chapter> = emptyList()): TimeLine {
            val starts = chapters.filter { it.start > 1 && it.start < duration - 1 }.sortedBy { it.start }
            val first = chapters.filter { it.start <= 1 }.maxByOrNull { it.start }?.name.orEmpty()
            val parts = (listOf(Chapter(0.0, first)) + starts).let { all ->
                all.mapIndexed { i, c -> Part(c.start, all.getOrNull(i + 1)?.start ?: duration, c.name.takeUnless { NUMBERED.matches(it) }.orEmpty()) }
            }
            return TimeLine(0.0, duration, 0.0, duration, parts)
        }

        private val NUMBERED = Regex("""(?i)(chapter|kapitel|chapitre)?\s*\d+""")
    }
}

/**
 * A key that is held on the line of time. The first press is a step like any other; from then on the place runs, faster the longer it is held, and the picture follows when the key is let go.
 * [step] is what one press skips, below zero for back.
 */
class Run(private val from: Double, private val step: Double, private val since: Long) {
    /** Where the finger has taken it by [now], in milliseconds of the same clock as [since]. */
    fun at(now: Long): Double {
        val held = (now - since - REPEATS) / 1000.0
        if (held <= 0) return from + step
        var steps = 1.0
        var left = held
        for ((lasts, speed) in SPEEDS) {
            val t = minOf(left, lasts)
            steps += t * speed
            left -= t
            if (left <= 0) break
        }
        return from + step * steps
    }

    private companion object {
        /** After so long a key that is held begins to repeat. */
        const val REPEATS = 400L

        /** Seconds, and steps a second in them. */
        val SPEEDS = listOf(2.0 to 4.0, 3.0 to 10.0, Double.MAX_VALUE to 25.0)
    }
}
