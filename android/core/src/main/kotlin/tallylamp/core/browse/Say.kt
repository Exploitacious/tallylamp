package tallylamp.core.browse

import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import java.util.Locale
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToInt
import kotlin.math.roundToLong

/**
 * Times in words, the way docs/DESIGN.md writes them and the web app does too (web/src/lib/format/time.ts). All moments are unix seconds. The words are US English whatever the box is set to,
 * so nothing here asks for a format of the system.
 */
class Say(private val h24: Boolean = false, private val zone: ZoneId = ZoneId.systemDefault()) {
    private fun at(t: Long) = Instant.ofEpochSecond(t).atZone(zone)
    private fun date(t: Long): LocalDate = at(t).toLocalDate()

    /** "8:30 PM", or "20:30". */
    fun clock(t: Long): String = at(t).let {
        val m = "%02d".format(Locale.US, it.minute)
        if (h24) "%02d:$m".format(Locale.US, it.hour) else "${(it.hour + 11) % 12 + 1}:$m ${if (it.hour < 12) "AM" else "PM"}"
    }

    /** "8 PM", "8:30 PM": over a column, where the full hour needs no zeros. */
    fun hour(t: Long): String = clock(t).let { if (h24) it else it.replace(":00", "") }

    /** "8:00 to 9:30 PM": the half of the day is said once when it is the same. */
    fun range(from: Long, to: Long): String {
        val a = clock(from)
        val b = clock(to)
        return if (!h24 && a.takeLast(2) == b.takeLast(2)) "${a.dropLast(3)} to $b" else "$a to $b"
    }

    /** "Friday". */
    fun weekday(t: Long): String = named(date(t).dayOfWeek)

    /** "Tue Dec 23". */
    fun shortDate(t: Long): String = date(t).let { "${named(it.dayOfWeek).take(3)} ${MONTHS[it.monthValue - 1]} ${it.dayOfMonth}" }

    /** Whole days between two moments by the calendar on the wall, not by 24 hours. */
    fun days(from: Long, to: Long): Int = ChronoUnit.DAYS.between(date(from), date(to)).toInt()

    /** The first moment of the day that holds [t]. */
    fun midnight(t: Long): Long = date(t).atStartOfDay(zone).toEpochSecond()

    /** The hour or half hour a game belongs to on a board: 7:05 and 7:10 are the seven o'clock games, and 7:58 is eight. */
    fun slot(t: Long): Long = at(t).let { it.truncatedTo(ChronoUnit.HOURS).plusHours(if (it.minute >= 55) 1 else 0).toEpochSecond() }

    /** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23". */
    fun day(t: Long, now: Long): String = when (val d = days(now, t)) {
        0 -> "Today"
        1 -> "Tomorrow"
        -1 -> "Yesterday"
        in 2..6 -> weekday(t)
        else -> if (abs(d) < 300) shortDate(t) else "${shortDate(t)} ${date(t).year}"
    }

    /** "7:30 PM", "Tomorrow 7:30 PM", "Friday 7:30 PM". */
    fun time(t: Long, now: Long): String = day(t, now).let { if (it == "Today") clock(t) else "$it ${clock(t)}" }

    /** Around now: "In 42 min", "Just started", "Started 25 min ago", else the time. */
    fun around(t: Long, now: Long): String {
        val d = t - now
        return when {
            d > 90 * 60 -> time(t, now)
            d >= 45 -> "In ${span(d)}"
            d > 0 -> "Starting now"
            d > -90 -> "Just started"
            d > -3 * 3600 -> "Started ${span(-d)} ago"
            else -> time(t, now)
        }
    }

    /** Long ago in few words: "5 min ago", "2 h ago", "Yesterday", "Tue Dec 1". */
    fun ago(t: Long, now: Long): String {
        val d = now - t
        return when {
            d < 60 -> "Just now"
            d < 3600 -> "${(d / 60.0).roundToInt()} min ago"
            days(t, now) == 0 -> "${(d / 3600.0).roundToInt()} h ago"
            else -> day(t, now)
        }
    }

    companion object {
        private val MONTHS = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
        private fun named(d: DayOfWeek) = d.name.lowercase().replaceFirstChar { it.uppercase() }

        /** "42 min", "1 h 5 min", "3 h". */
        fun span(secs: Long): String {
            val m = max(1, (secs / 60.0).roundToInt())
            return if (m < 60) "$m min" else if (m % 60 == 0) "${m / 60} h" else "${m / 60} h ${m % 60} min"
        }

        /** "18 min left". */
        fun left(secs: Long) = "${span(secs)} left"

        /** "1:14:22", "4:18": a place in something that plays. */
        fun place(secs: Double): String {
            val s = max(0, secs.toLong())
            return if (s >= 3600) "%d:%02d:%02d".format(Locale.US, s / 3600, s % 3600 / 60, s % 60) else "%d:%02d".format(Locale.US, s / 60, s % 60)
        }

        /** A calendar day as the guide writes it, "2019-12-04": "Dec 4, 2019". It is a day and not a moment, so no time zone moves it. */
        fun date(day: String): String {
            val (y, m, d) = Regex("""^(\d{4})-(\d\d)-(\d\d)""").find(day)?.destructured ?: return day
            return MONTHS.getOrNull(m.toInt() - 1)?.let { "$it ${d.toInt()}, $y" } ?: day
        }

        /** "26,502". */
        fun count(n: Int): String = "%,d".format(Locale.US, n)

        /** "26,502 movies", "1 movie". */
        fun many(n: Int, one: String): String = "${count(n)} $one${if (n == 1) "" else "s"}"

        /** "4.2 GB". */
        fun size(bytes: Long): String = (bytes / 1e9).let { gb ->
            if (gb >= 100) "${gb.roundToLong()} GB" else if (gb >= 1) "%.1f GB".format(Locale.US, gb) else "${max(1, (bytes / 1e6).roundToLong())} MB"
        }

        fun rating(r: Double): String = "%.1f".format(Locale.US, r)

        /** The same words in the middle of a sentence: "Beacon, started 5 min ago". */
        fun midway(words: String): String = words.replace(Regex("^(?:Started|Starting|Just|Tomorrow|Yesterday|Today|In)\\b")) { it.value.lowercase() }

        /** "English", "English and French", "English, French or Spanish". */
        fun list(words: List<String>, join: String = "and"): String = if (words.size < 2) words.firstOrNull().orEmpty() else "${words.dropLast(1).joinToString(", ")} $join ${words.last()}"

        /** The name of a language in English, from its code. */
        fun language(code: String): String = Locale.forLanguageTag(code).getDisplayLanguage(Locale.US).ifEmpty { code }

        /** "S2 E4" out of the key of an episode, "" when it is none. */
        fun episode(key: String): String = Episodes.parts(key)?.let { "S${it.season} E${it.number}" }.orEmpty()

        /** The letters a scoreboard has for a team: "Lumberjacks" is LUM, "Marlow United" is MU. */
        fun team(name: String): String {
            val words = name.replace(Regex("[^\\p{L}\\p{N}\\s-]"), "").split(Regex("[\\s-]+")).filter { it.isNotEmpty() }
            if (words.isEmpty()) return name.take(3).uppercase()
            return (if (words.size == 1) words[0].take(3) else words.joinToString("") { it.take(1) }).take(4).uppercase()
        }
    }
}
