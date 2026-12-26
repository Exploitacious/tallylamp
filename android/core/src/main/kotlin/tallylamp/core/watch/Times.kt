package tallylamp.core.watch

import java.util.Calendar
import java.util.GregorianCalendar
import java.util.TimeZone
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.roundToLong

/** Times in words, as the web app writes them (web/src/lib/format/time.ts): unix seconds come in, US English goes out. Used from one thread. */
class Times(private val h24: Boolean = false, zone: TimeZone = TimeZone.getDefault()) {
    private val calendar = GregorianCalendar(zone)

    private fun at(t: Long) = calendar.also { it.timeInMillis = t * 1000 }

    /** "8:30 PM", or "20:30". */
    fun clock(t: Long): String = at(t).run {
        val h = get(Calendar.HOUR_OF_DAY)
        val m = get(Calendar.MINUTE).two()
        if (h24) "${h.two()}:$m" else "${if (h % 12 == 0) 12 else h % 12}:$m ${if (h < 12) "AM" else "PM"}"
    }

    /** With seconds, for a moment somebody looks for: "8:30:15 PM". */
    fun exact(t: Long): String = clock(t).let { c ->
        val s = ":" + at(t).get(Calendar.SECOND).two()
        if (h24) c + s else c.dropLast(3) + s + c.takeLast(3)
    }

    /** "8:00 to 9:30 PM": the half of the day is said once when it is the same. */
    fun range(from: Long, to: Long): String {
        val a = clock(from)
        val b = clock(to)
        return if (!h24 && a.takeLast(2) == b.takeLast(2)) "${a.dropLast(3)} to $b" else "$a to $b"
    }

    /** "Tue Dec 23". */
    fun date(t: Long): String = at(t).run { "${DAYS[get(Calendar.DAY_OF_WEEK) - 1].take(3)} ${MONTHS[get(Calendar.MONTH)]} ${get(Calendar.DAY_OF_MONTH)}" }

    /** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23": the day on the wall, not 24 hours. */
    fun day(t: Long, now: Long): String = when (val days = days(now, t)) {
        0 -> "Today"
        1 -> "Tomorrow"
        -1 -> "Yesterday"
        in 2..6 -> DAYS[at(t).get(Calendar.DAY_OF_WEEK) - 1]
        else -> date(t).also { check(days != 0) }
    }

    /** "7:30 PM", "Tomorrow 7:30 PM", "Tue Dec 23 7:30 PM". */
    fun moment(t: Long, now: Long): String = day(t, now).let { if (it == "Today") clock(t) else "$it ${clock(t)}" }

    private fun days(from: Long, to: Long): Int {
        fun noon(t: Long) = at(t).run {
            set(Calendar.HOUR_OF_DAY, 12)
            set(Calendar.MINUTE, 0)
            set(Calendar.SECOND, 0)
            timeInMillis
        }
        return ((noon(to) - noon(from)) / 86_400_000.0).roundToInt() // an hour more or less at the change of the clocks
    }

    companion object {
        private val DAYS = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")
        private val MONTHS = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
        private fun Int.two() = toString().padStart(2, '0')

        /** "1:14:22", "4:18", "0:09". */
        fun span(seconds: Double): String {
            val s = abs(seconds).roundToLong()
            val rest = "${s / 60 % 60}".let { if (s >= 3600) it.padStart(2, '0') else it } + ":" + "${s % 60}".padStart(2, '0')
            return if (s >= 3600) "${s / 3600}:$rest" else rest
        }

        /** "24 min left", "1 h 10 min left". The last minute is one too. */
        fun left(seconds: Double): String = "${minutes(seconds)} left"

        /** "24 min", "2 h", "1 h 10 min". */
        fun minutes(seconds: Double): String {
            val m = maxOf(1, (seconds / 60).roundToInt())
            return when {
                m < 60 -> "$m min"
                m % 60 == 0 -> "${m / 60} h"
                else -> "${m / 60} h ${m % 60} min"
            }
        }
    }
}
