package tallylamp.core.pictures

/** How many pictures went to the glass, and how many came too late for it, since something began to play. */
data class Drawn(val shown: Int, val late: Int) {
    operator fun minus(o: Drawn) = Drawn(shown - o.shown, late - o.late)
    val share: Double get() = if (shown + late <= 0) 0.0 else late.toDouble() / (shown + late)
}

enum class Verdict {
    FINE,

    /** The first picture has begun to stutter since the second one is there. */
    FIRST_SUFFERS,

    /** The second one itself does not come along. */
    SECOND_FAILS,
}

/**
 * Whether this box can keep up with one more picture. The first one never stutters because of a second one: it was there before, and somebody watches it. What counts is what has changed since, because a channel may well
 * lose a picture now and then by itself. One of these for each picture that comes, asked every second while both play.
 */
class Strain(
    /** How the first one did while it was alone. */
    private val alone: Drawn,
) {
    private class At(val ms: Long, val first: Drawn, val second: Drawn)

    private val seen = ArrayDeque<At>()
    private var since = 0L

    /** [now] in milliseconds. */
    fun look(now: Long, first: Drawn, second: Drawn): Verdict {
        val was = seen.lastOrNull()
        // Something else is on in one of them: its count began anew.
        if (was != null && (first.shown < was.first.shown || second.shown < was.second.shown)) seen.clear()
        if (seen.isEmpty()) since = now
        seen.addLast(At(now, first, second))
        while (seen.size > 2 && now - seen[1].ms >= WINDOW) seen.removeFirst()
        val from = seen.first()
        // The first seconds are for decoders that begin, and for a television that finds its rate.
        if (now - since < SETTLES + WINDOW || now - from.ms < WINDOW) return Verdict.FINE
        val a = first - from.first
        val b = second - from.second
        return when {
            a.late >= SOME && a.share > alone.share + WORSE -> Verdict.FIRST_SUFFERS
            b.late >= SOME && b.share > HALF -> Verdict.SECOND_FAILS
            else -> Verdict.FINE
        }
    }

    private companion object {
        const val WINDOW = 6000L
        const val SETTLES = 3000L

        /** So many late ones are seen as a stutter, and so much more often than before is no accident. */
        const val SOME = 12
        const val WORSE = 0.06
        const val HALF = 0.4
    }
}
