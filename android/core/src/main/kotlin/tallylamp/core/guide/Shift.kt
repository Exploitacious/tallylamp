package tallylamp.core.guide

import kotlin.math.abs
import tallylamp.core.words.Say

/** Listings that are moved, because a guide has them too early or too late: how it is said, and what would be on now if they were. In minutes. */
object Shift {
    /** One press moves them by this. */
    const val STEP = 30

    /** The house moves them by a day at most. */
    const val MOST = 24 * 60

    fun step(now: Int, by: Int): Int = (now + by * STEP).coerceIn(-MOST, MOST)

    /** "2 hours 30 minutes later". */
    fun say(minutes: Int): String = if (minutes == 0) "No change" else Say.length(abs(minutes)) + if (minutes > 0) " later" else " earlier"

    /**
     * What would be on at [now] when listings that are moved by [had] minutes already, as [schedule] has them, were moved by [to]. Null where they say nothing for that moment.
     */
    fun onNow(schedule: List<Program>, now: Long, had: Int, to: Int): Program? {
        val by = (to - had) * 60L
        return schedule.firstOrNull { it.start + by <= now && it.stop + by > now }?.let { it.copy(start = it.start + by, stop = it.stop + by) }
    }
}
