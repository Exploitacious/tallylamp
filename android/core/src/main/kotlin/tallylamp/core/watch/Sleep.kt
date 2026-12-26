package tallylamp.core.watch

/** When the picture is to stop by itself. */
sealed interface SleepAt {
    data object Never : SleepAt

    /** [until] by the clock that also counts sleep, in milliseconds. */
    data class Time(val until: Long, val minutes: Int) : SleepAt

    /** When the movie, the episode or the program from the past with this [key] is over, wherever somebody skips to in it. */
    data class End(val key: String) : SleepAt
}

/** What a sleep timer comes to at one moment. [loud] goes from 1 to 0 in the last seconds. */
data class Sleeping(val left: Double, val warns: Boolean, val loud: Float, val over: Boolean)

/**
 * [now] in milliseconds of the timer's clock; [key] and [end] what is on now and in how many seconds it is over, null when nobody knows. Null: there is nothing to do, also when something
 * else is on by now than what the timer waits for: somebody chose that, so nobody has fallen asleep.
 */
fun sleeping(at: SleepAt, now: Long, key: String?, end: Double?): Sleeping? {
    val left = when (at) {
        SleepAt.Never -> return null
        is SleepAt.Time -> (at.until - now) / 1000.0
        is SleepAt.End -> end?.takeIf { key == at.key } ?: return null
    }
    return Sleeping(maxOf(0.0, left), left <= SLEEP_WARNS, (left / SLEEP_FADES).coerceIn(0.0, 1.0).toFloat(), left <= 0)
}

/** Seconds before the end in which it says so, and in which the sound goes down. */
const val SLEEP_WARNS = 60.0
const val SLEEP_FADES = 12.0

val SLEEP_CHOICES = listOf(15, 30, 45, 60, 90, 120)
