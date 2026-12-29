package tallylamp.player

import kotlin.math.abs
import kotlin.math.roundToInt

/** Says which mode a screen should be in for a picture. The player does the switching and counts what it costs. */
fun interface ModeChooser {
    /**
     * [now] is where the screen is, or is on its way to. Null, or [now] itself: there is nothing better. The player leaves the screen alone then,
     * unless it is still in a mode that was asked for something else and does not suit this: that one ends.
     */
    fun choose(now: ScreenMode, all: List<ScreenMode>, want: Wanted): ScreenMode?

    data class Wanted(val rate: Double, val live: Boolean, val width: Int = 0, val height: Int = 0)
}

/**
 * The rate only, never the size: the box makes a small picture large better than most. A film gets its exact
 * rate or a multiple of it. A channel is left alone when the screen already shows every picture for the same
 * time, 60 for 59.94, because one picture shown twice every quarter of a minute is less than a dark screen.
 */
object PlainModes : ModeChooser {
    override fun choose(now: ScreenMode, all: List<ScreenMode>, want: ModeChooser.Wanted): ScreenMode? {
        if (want.rate <= 0) return null
        val same = all.filter { it.width == now.width && it.height == now.height }
        val close = if (want.live) EVEN else 0.0004
        if (fits(now, want.rate) <= close) return null
        // Nearest first, then the slowest: a multiple brings nothing, and at 25 or 30 the menus would crawl.
        val best = same.filter { it.hz >= 23.9 && !(it.hz in 24.5..47.0) }
            .minWithOrNull(compareBy({ (fits(it, want.rate) * 5000).roundToInt() }, { it.hz })) ?: return null
        return best.takeIf { it.id != now.id && fits(it, want.rate) < EVEN && fits(it, want.rate) < fits(now, want.rate) - 0.0002 }
    }
}

/** Every picture is seen for the same time, but for one in a minute. */
private const val EVEN = 0.002

/** How far the mode is from a whole multiple of the rate, as a share of it; 1 when it is too slow. */
private fun fits(m: ScreenMode, rate: Double): Double {
    val times = (m.hz / rate).roundToInt()
    return if (times < 1) 1.0 else abs(m.hz / rate / times - 1)
}

/**
 * Where the screen belongs for what is on; null is what the box is set to. [want] is null for what the screen is not to follow. A mode
 * that was [asked] for something else never outlives it: a film's rate makes a channel stutter and the menus crawl.
 */
internal fun ModeChooser.belongs(going: ScreenMode, asked: Boolean, all: List<ScreenMode>, want: ModeChooser.Wanted?): ScreenMode? {
    if (want == null) return null
    val best = choose(going, all, want)
    return if (asked && (best == null || best.id == going.id)) going.takeIf { fits(it, want.rate) < EVEN } else best
}

/**
 * What the box is set to. The screen says it whenever nobody asks for anything else, but not on the way back from something else:
 * until the television has followed, it still says the rate of the film, and that would be taken for the box's own from then on.
 */
internal class Home(private var mode: ScreenMode) {
    private var from = 0L

    /** Nobody asks for anything any more, and the screen goes back. */
    fun left(at: Long) {
        from = at + BACK_MS
    }

    fun look(now: ScreenMode, asked: Boolean, at: Long): ScreenMode {
        if (!asked && at >= from) mode = now
        return mode
    }

    private companion object {
        /** No television takes this long. */
        const val BACK_MS = 10_000
    }
}

/**
 * How many pictures a second really come, by the times written on them. A channel's playlist does not say it, and
 * a film's header may be wrong. The difference between 23.976 and 24 shows after two seconds.
 */
internal class Cadence {
    private val times = LongArray(SIZE)
    private var n = 0

    @Volatile
    var fps = 0.0
        private set

    fun picture(us: Long) {
        val before = if (n == 0) us else times[(n - 1) % SIZE]
        // A seek or a break: what came before says nothing about what comes now.
        if (us < before || us - before > 250_000) n = 0
        times[n++ % SIZE] = us
        if (n >= SIZE && n % (SIZE / 2) == 0) fps = known(measure())
    }

    /** Pictures that were dropped are holes: the usual distance says how many are missing in one. */
    private fun measure(): Double {
        val apart = LongArray(SIZE - 1) { times[(n + it + 1) % SIZE] - times[(n + it) % SIZE] }
        val usual = apart.sorted()[apart.size / 4].coerceAtLeast(1)
        return apart.sumOf { (it.toDouble() / usual).roundToInt() } * 1e6 / apart.sum()
    }

    fun forget() {
        n = 0
        fps = 0.0
    }

    companion object {
        private const val SIZE = 72
        private val usual = doubleArrayOf(24000 / 1001.0, 24.0, 25.0, 30000 / 1001.0, 30.0, 50.0, 60000 / 1001.0, 60.0)

        /** The usual rate it is, unless it is none of them. */
        fun known(fps: Double): Double = usual.minBy { abs(it - fps) }.takeIf { abs(it / fps - 1) < 0.0006 } ?: fps
    }
}
