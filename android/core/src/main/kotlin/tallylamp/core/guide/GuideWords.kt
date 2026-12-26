package tallylamp.core.guide

import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.temporal.ChronoUnit
import kotlin.math.abs
import kotlin.math.roundToInt
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew
import tallylamp.core.wire.FlagPremiere
import tallylamp.core.wire.FlagRepeat

/** Times in words, as the web app writes them (web/src/lib/format/time.ts), so that a program is on at the same time everywhere in the house. All input is unix seconds. */
class GuideWords(private val zone: ZoneId, private val h24: Boolean) {
    private fun at(t: Long): ZonedDateTime = Instant.ofEpochSecond(t).atZone(zone)
    private fun two(n: Int) = if (n < 10) "0$n" else "$n"

    /** "8:30 PM", or "20:30". */
    fun time(t: Long): String = at(t).let { d -> if (h24) "${two(d.hour)}:${two(d.minute)}" else "${(d.hour + 11) % 12 + 1}:${two(d.minute)} ${if (d.hour < 12) "AM" else "PM"}" }

    /** "8:00 to 9:30 PM": the half of the day is said once when it is the same. */
    fun range(start: Long, stop: Long): String {
        val a = time(start)
        val b = time(stop)
        return if (!h24 && a.takeLast(2) == b.takeLast(2)) "${a.dropLast(3)} to $b" else "$a to $b"
    }

    /** "Sat Dec 26" */
    fun date(t: Long): String = at(t).let { "${DAYS[it.dayOfWeek.value % 7].take(3)} ${MONTHS[it.monthValue - 1]} ${it.dayOfMonth}" }

    /** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23". */
    fun day(t: Long, now: Long): String = when (val d = ChronoUnit.DAYS.between(at(now).toLocalDate(), at(t).toLocalDate())) {
        0L -> "Today"
        1L -> "Tomorrow"
        -1L -> "Yesterday"
        in 2..6 -> DAYS[at(t).dayOfWeek.value % 7]
        else -> if (abs(d) < 300) date(t) else "${date(t)} ${at(t).year}"
    }

    /** "8:00 to 9:00 PM", with the day in front when it is not today. */
    fun whenOf(start: Long, stop: Long, now: Long): String = day(start, now).let { if (it == "Today") range(start, stop) else "$it, ${range(start, stop)}" }

    companion object {
        private val DAYS = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")
        private val MONTHS = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")

        /** "42 min", "1 h 5 min", "3 h". */
        fun span(secs: Long): String {
            val m = maxOf(1, (secs / 60.0).roundToInt())
            return if (m < 60) "$m min" else if (m % 60 == 0) "${m / 60} h" else "${m / 60} h ${m % 60} min"
        }

        /** How it stands with a program: "18 min left", "in 40 min"; nothing for what is over or a long way off. */
        fun left(start: Long, stop: Long, now: Long): String = when {
            now in start until stop -> "${span(stop - now)} left"
            start > now && start - now < 6 * HOUR -> "in ${span(start - now)}"
            else -> ""
        }

        /** The word beside a title: "Live", "Premiere", "New", "Repeat". */
        fun flag(flags: Int): String = when {
            flags and FlagLive != 0 -> "Live"
            flags and FlagPremiere != 0 -> "Premiere"
            flags and FlagNew != 0 -> "New"
            flags and FlagRepeat != 0 -> "Repeat"
            else -> ""
        }

        /** What is known of an episode in one line: "New, S4 E66, The one with the boat". */
        fun facts(p: Program): String = listOf(flag(p.flags), p.code, p.sub).filter { it.isNotEmpty() }.joinToString(", ")
    }
}
