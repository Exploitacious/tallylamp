package tallylamp.core.keep

import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.temporal.ChronoUnit
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.roundToLong

/**
 * Times and amounts in the words of docs/DESIGN.md, as the web app says them (web/src/lib/format/time.ts): US English, in the time zone of the box. Everything comes in as unix seconds or as
 * seconds. [h24]: 20:30 instead of 8:30 PM (Prefs.clock24).
 */
class Says(private val h24: Boolean = false, val zone: ZoneId = ZoneId.systemDefault()) {
    private fun at(t: Long): ZonedDateTime = Instant.ofEpochSecond(t).atZone(zone)

    fun date(t: Long): LocalDate = at(t).toLocalDate()

    /** "8:30 PM", or "20:30". */
    fun clock(t: Long): String = clock(at(t).toLocalTime())

    /** [minutes] after midnight. */
    fun hour(minutes: Int): String = clock(LocalTime.of(minutes / 60 % 24, minutes % 60))

    private fun clock(t: LocalTime): String {
        val m = "%02d".format(t.minute)
        return if (h24) "%02d:%s".format(t.hour, m) else "${(t.hour + 11) % 12 + 1}:$m ${if (t.hour < 12) "AM" else "PM"}"
    }

    /** "8:00 to 9:30 PM": the half of the day is said once when it is the same. */
    fun range(from: Long, to: Long): String {
        val a = clock(from)
        val b = clock(to)
        return if (!h24 && a.takeLast(2) == b.takeLast(2)) "${a.dropLast(3)} to $b" else "$a to $b"
    }

    /** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23". */
    fun day(t: Long, now: Long): String = day(date(t), date(now))

    fun day(d: LocalDate, today: LocalDate): String {
        val away = ChronoUnit.DAYS.between(today, d)
        return when {
            away == 0L -> "Today"
            away == 1L -> "Tomorrow"
            away == -1L -> "Yesterday"
            away in 2..6 -> name(d.dayOfWeek.name)
            else -> short(d) + if (abs(away) < 300) "" else " ${d.year}"
        }
    }

    /** "Tue Dec 23". */
    fun short(d: LocalDate) = "${name(d.dayOfWeek.name).take(3)} ${name(d.month.name).take(3)} ${d.dayOfMonth}"

    /** "Jan 9, 2027". */
    fun full(t: Long): String = date(t).let { "${name(it.month.name).take(3)} ${it.dayOfMonth}, ${it.year}" }

    /** "7:30 PM", "Tomorrow 7:30 PM", "Friday 7:30 PM". */
    fun whenIs(t: Long, now: Long): String = day(t, now).let { if (it == "Today") clock(t) else "$it ${clock(t)}" }

    /** The same in a sentence: "today at 7:30 PM", "Friday at 7:30 PM". */
    fun at(t: Long, now: Long): String = "${midway(day(t, now))} at ${clock(t)}"

    /** Long ago in few words: "5 min ago", "2 h ago", "Yesterday", "Tue Dec 1". */
    fun ago(t: Long, now: Long): String {
        val d = now - t
        return when {
            d < 60 -> "Just now"
            d < 3600 -> "${(d / 60.0).roundToInt()} min ago"
            date(t) == date(now) -> "${(d / 3600.0).roundToInt()} h ago"
            else -> day(t, now)
        }
    }

    companion object {
        private fun name(shouted: String) = shouted.lowercase().replaceFirstChar { it.uppercase() }

        /** "42 min", "1 h 5 min", "3 h". */
        fun span(secs: Long): String {
            val m = maxOf(1, (secs / 60.0).roundToInt())
            return if (m < 60) "$m min" else "${m / 60} h" + if (m % 60 > 0) " ${m % 60} min" else ""
        }

        fun left(secs: Long) = "${span(secs)} left"

        /** The same words in the middle of a sentence: "records tomorrow 8:00 PM". */
        fun midway(s: String): String = if (Regex("^(Tomorrow|Yesterday|Today|Just)\\b").containsMatchIn(s)) s.replaceFirstChar { it.lowercase() } else s

        /** "4.2 GB". */
        fun size(bytes: Long): String {
            val gb = bytes / 1e9
            return when {
                gb >= 100 -> "${gb.roundToLong()} GB"
                gb >= 1 -> "%.1f GB".format(java.util.Locale.US, gb)
                else -> "${maxOf(1, (bytes / 1e6).roundToLong())} MB"
            }
        }

        /** "1 episode", "26,502 movies". */
        fun many(n: Int, one: String, more: String = one + "s"): String = "%,d ".format(java.util.Locale.US, n) + if (n == 1) one else more

        /** Zero is Sunday, as the server counts them. In the order a week is read. */
        val NIGHTS = listOf(1, 2, 3, 4, 5, 6, 0)
        fun night(d: Int): String = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")[d]

        /** "Every day", "Weekdays", "Sat, Sun". */
        fun nights(of: Collection<Int>): String = when (of.toSet()) {
            emptySet<Int>(), NIGHTS.toSet() -> "Every day"
            setOf(1, 2, 3, 4, 5) -> "Weekdays"
            setOf(6, 0) -> "Weekends"
            else -> NIGHTS.filter { it in of }.let { all -> if (all.size == 1) "${night(all[0])}s" else all.joinToString(", ") { night(it).take(3) } }
        }
    }
}
