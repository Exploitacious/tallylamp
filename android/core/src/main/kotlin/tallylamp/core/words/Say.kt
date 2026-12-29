package tallylamp.core.words

import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import java.util.Locale
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.roundToInt
import kotlin.math.roundToLong
import tallylamp.core.browse.Episodes
import tallylamp.core.guide.HOUR
import tallylamp.core.wire.Card
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew
import tallylamp.core.wire.FlagPremiere
import tallylamp.core.wire.FlagRepeat

/**
 * Times in words, the way docs/DESIGN.md writes them and the web app does too (web/src/lib/format/time.ts). All moments are unix seconds. The words are US English whatever the box is set to,
 * so nothing here asks for a format of the system.
 *
 * There is one of these for the whole app: a program is on at the same time in the guide, over the picture and among the recordings.
 */
class Say(private val h24: Boolean = false, val zone: ZoneId = ZoneId.systemDefault()) {
    private fun at(t: Long) = Instant.ofEpochSecond(t).atZone(zone)

    /** The day it is on the wall. */
    fun date(t: Long): LocalDate = at(t).toLocalDate()

    /** "8:30 PM", or "20:30". */
    fun clock(t: Long): String = at(t).let { clock(it.hour, it.minute) }

    /** The same, [minutes] after midnight. */
    fun ofDay(minutes: Int): String = clock(minutes / 60 % 24, minutes % 60)

    /** The same as a rule is said: the full hour needs no zeros, "11 PM". */
    fun oclock(minutes: Int): String = ofDay(minutes).replace(":00 ", " ")

    // A guide says dozens of these in a frame, so there is no format in it that has to be read each time.
    private fun clock(hour: Int, minute: Int): String = if (h24) "${two(hour)}:${two(minute)}" else "${(hour + 11) % 12 + 1}:${two(minute)} ${if (hour < 12) "AM" else "PM"}"

    /** With seconds, for a moment somebody looks for: "8:30:15 PM". */
    fun exact(t: Long): String = clock(t).let { c ->
        val s = ":" + two(at(t).second)
        if (h24) c + s else c.dropLast(3) + s + c.takeLast(3)
    }

    /** "8 PM", "8:30 PM": over a column, where the full hour needs no zeros. */
    fun hour(t: Long): String = clock(t).let { if (h24) it else it.replace(":00", "") }

    /** What stands under a card's name. Of a recording that goes by its channel its day and hour: they alone tell it from the next. */
    fun under(c: Card, now: Long): String = if (byChannel(c)) time(c.starts, now) else c.sub

    /** What a sentence or a menu calls it, where no hours stand beside it: "Marigold at 6:15 PM", as the server says it. */
    fun called(c: Card): String = if (byChannel(c)) "${c.title} at ${clock(c.starts)}" else c.title

    /** What comes before or next to what plays: an episode by its number and name, a recording that goes by its channel by that and its day. */
    fun beside(c: Card, now: Long): String = if (byChannel(c)) "${c.title}, ${midway(under(c, now))}" else part(c).ifEmpty { c.title }

    /** "8:00 to 9:30 PM": the half of the day is said once when it is the same. What began and ended within one minute has one time. */
    fun range(from: Long, to: Long): String {
        val a = clock(from)
        val b = clock(to)
        if (a == b && to - from < 60) return a
        return if (!h24 && a.takeLast(2) == b.takeLast(2)) "${a.dropLast(3)} to $b" else "$a to $b"
    }

    /** "Friday". */
    fun weekday(t: Long): String = named(date(t).dayOfWeek)

    /** "Tue Dec 23". */
    fun shortDate(t: Long): String = short(date(t))
    fun short(d: LocalDate): String = "${named(d.dayOfWeek).take(3)} ${MONTHS[d.monthValue - 1]} ${d.dayOfMonth}"

    /** "Jan 9, 2027". */
    fun full(t: Long): String = date(t).let { "${MONTHS[it.monthValue - 1]} ${it.dayOfMonth}, ${it.year}" }

    /** Whole days between two moments by the calendar on the wall, not by 24 hours. */
    fun days(from: Long, to: Long): Int = ChronoUnit.DAYS.between(date(from), date(to)).toInt()

    /** The first moment of the day that holds [t]. */
    fun midnight(t: Long): Long = date(t).atStartOfDay(zone).toEpochSecond()

    /** The hour or half hour a game belongs to on a board: 7:05 and 7:10 are the seven o'clock games, and 7:58 is eight. */
    fun slot(t: Long): Long = at(t).let { it.truncatedTo(ChronoUnit.HOURS).plusHours(if (it.minute >= 55) 1 else 0).toEpochSecond() }

    /** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23". */
    fun day(t: Long, now: Long): String = day(date(t), date(now))
    fun day(d: LocalDate, today: LocalDate): String = when (val away = ChronoUnit.DAYS.between(today, d).toInt()) {
        0 -> "Today"
        1 -> "Tomorrow"
        -1 -> "Yesterday"
        in 2..6 -> named(d.dayOfWeek)
        else -> if (abs(away) < 300) short(d) else "${short(d)} ${d.year}"
    }

    /** "7:30 PM", "Tomorrow 7:30 PM", "Friday 7:30 PM". */
    fun time(t: Long, now: Long): String = day(t, now).let { if (it == "Today") clock(t) else "$it ${clock(t)}" }

    /** The same in a sentence: "today at 7:30 PM", "Friday at 7:30 PM". */
    fun at(t: Long, now: Long): String = "${midway(day(t, now))} at ${clock(t)}"

    /**
     * A moment, with its day where that is another one than [from]'s: "8:00 PM", "12:15 AM Wed", "8:00 PM Tue Dec 23". By its name and never "tomorrow", which would be counted from the wrong day where [from] is not today.
     */
    fun on(t: Long, from: Long): String = if (date(t) == date(from)) clock(t) else "${clock(t)} ${if (abs(days(from, t)) < 7) named(date(t).dayOfWeek).take(3) else shortDate(t)}"

    /**
     * The hours of a recording: "8:00 to 9:30 PM", and over midnight with the day it ends on, "11:15 PM to 12:15 AM Wed". One that ends as the day does says nothing more.
     */
    fun times(start: Long, stop: Long): String = range(start, stop).let { if (date(start) == date(stop - 1)) it else "$it ${named(date(stop).dayOfWeek).take(3)}" }

    /** "8:00 to 9:00 PM", with the day in front when it is not today. */
    fun whenOf(start: Long, stop: Long, now: Long): String = day(start, now).let { if (it == "Today") times(start, stop) else "$it, ${times(start, stop)}" }

    /**
     * A sentence of the server, written on this clock: where it named a time of day it sends the moment as well (docs/API.md, "Times in sentences"), and this screen may stand in another time zone than the household.
     * [moments] is that twin, "" where the sentence names no time; [from] is the day the reader already knows of, and another one is said.
     */
    fun written(moments: String, plain: String, from: Long): String = if (moments.isEmpty()) plain else moments.replace(MOMENT) { on(it.groupValues[1].toLong(), from) }

    /** Around now: "In 42 minutes", "Just started", "Started 25 minutes ago", else the time. */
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

    /** Long ago in few words: "5 minutes ago", "2 hours ago", "Yesterday", "Tue Dec 1". */
    fun ago(t: Long, now: Long): String {
        val d = now - t
        return when {
            d < 60 -> "Just now"
            d < 3600 -> "${many((d / 60.0).roundToInt(), "minute")} ago"
            days(t, now) == 0 -> "${many((d / 3600.0).roundToInt(), "hour")} ago"
            else -> day(t, now)
        }
    }

    companion object {
        private val MONTHS = listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
        private fun two(n: Int) = if (n < 10) "0$n" else "$n"
        private fun named(d: DayOfWeek) = d.name.lowercase().replaceFirstChar { it.uppercase() }

        private val MOMENT = Regex("\u001f(-?\\d+)\u001f")

        /** What a clock somewhere is called: "New York time". */
        fun zoneName(zone: ZoneId): String = zone.id.substringAfterLast('/').replace('_', ' ') + " time"

        /** How long something is or takes, by the clock: never "0 minutes" for what has only just begun. */
        fun span(secs: Long): String = length(max(1, (secs / 60.0).roundToInt()))

        /** A length in full words, as the server and the web app write it: "30 minutes", "1 hour", "1 hour 5 minutes". Units are written the same wherever they are met. */
        fun length(minutes: Int): String = listOfNotNull((minutes / 60).takeIf { it > 0 }?.let { many(it, "hour") }, (minutes % 60).takeIf { it > 0 }?.let { many(it, "minute") }).joinToString(" ")

        fun span(secs: Double): String = span(secs.roundToLong())

        /** How much of a movie is in the house, and how long the rest takes by [eta], the moment as the house writes it (RFC 3339). It says nothing of a moment that is not known or has passed. */
        fun coming(have: Long, total: Long, eta: String, now: Long): String {
            val rest = runCatching { Instant.parse(eta).epochSecond }.recoverCatching { OffsetDateTime.parse(eta).toEpochSecond() }.getOrNull()?.minus(now)
            return "Saving to server, ${100 * have / total}%" + if (rest != null && rest > 5) ", about ${span(rest)} left" else ""
        }

        /** "18 minutes left". */
        fun left(secs: Long) = "${span(secs)} left"
        fun left(secs: Double) = left(secs.roundToLong())

        /** How it stands with a program: "18 minutes left", "in 40 minutes"; nothing for what is over or a long way off. */
        fun left(start: Long, stop: Long, now: Long): String = when {
            now in start until stop -> left(stop - now)
            start > now && start - now < 6 * HOUR -> "in ${span(start - now)}"
            else -> ""
        }

        /** "1:14:22", "4:18": a place in something that plays. */
        fun place(secs: Double): String {
            val s = max(0, secs.toLong()).toInt()
            return if (s >= 3600) "${s / 3600}:${two(s % 3600 / 60)}:${two(s % 60)}" else "${s / 60}:${two(s % 60)}"
        }

        /** A calendar day as the guide writes it, "2019-12-04": "Dec 4, 2019". It is a day and not a moment, so no time zone moves it. */
        fun date(day: String): String {
            val (y, m, d) = Regex("""^(\d{4})-(\d\d)-(\d\d)""").find(day)?.destructured ?: return day
            return MONTHS.getOrNull(m.toInt() - 1)?.let { "$it ${d.toInt()}, $y" } ?: day
        }

        /** "26,502". */
        fun count(n: Int): String = "%,d".format(Locale.US, n)

        /** "26,502 movies", "1 movie". */
        fun many(n: Int, one: String, more: String = one + "s"): String = "${count(n)} ${if (n == 1) one else more}"

        /** "4.2 GB". */
        fun size(bytes: Long): String = (bytes / 1e9).let { gb ->
            if (gb >= 100) "${gb.roundToLong()} GB" else if (gb >= 1) "%.1f GB".format(Locale.US, gb) else "${max(1, (bytes / 1e6).roundToLong())} MB"
        }

        /** Of ten; empty where there is none, or one that cannot be. */
        fun rating(r: Double): String = if (r > 0 && r <= 10) "%.1f".format(Locale.US, r) else ""

        /** Empty for a year in which nothing was filmed. */
        fun year(y: Int): String = if (y in 1870..2200) "$y" else ""

        /** The same words in the middle of a sentence: "Beacon, started 5 minutes ago". */
        fun midway(words: String): String = words.replace(Regex("^(?:Started|Starting|Just|Tomorrow|Yesterday|Today|In)\\b")) { it.value.lowercase() }

        private val TWICE = Regex("""(?<![\d:])(\d{1,2}:\d\d(?: [AP]M)?) at \1(?![\d])""")

        /** A recording somebody gave no name is called after its channel and its hour, so "Overlaps Lumen 11:15 PM at 11:15 PM" says the hour twice. */
        fun once(words: String): String = words.replace(TWICE, "$1")

        /** [words] as a sentence with its end: the server writes some without, for its own to go on. */
        fun sentence(words: String): String = if (words.isEmpty() || words.last() in ".!?\u2026") words else "$words."

        private val HALF = Regex("(\\d) ([AP]M)\\b")

        /** For a sentence that wraps: "6:44" at the end of one line and "AM" at the start of the next reads as two things. */
        fun together(words: String): String = words.replace(HALF, "$1\u00a0$2")

        /** "English", "English and French", "English, French or Spanish". */
        fun list(words: List<String>, join: String = "and"): String = if (words.size < 2) words.firstOrNull().orEmpty() else "${words.dropLast(1).joinToString(", ")} $join ${words.last()}"

        /** The name of a language in English, from its code. */
        fun language(code: String): String = Locale.forLanguageTag(code).getDisplayLanguage(Locale.US).ifEmpty { code }

        /** "S2 E4" out of the key of an episode, "" when it is none. */
        fun episode(key: String): String = Episodes.parts(key)?.let { "S${it.season} E${it.number}" }.orEmpty()

        /** What something is beside its name: "S2 E4  What the River Took" for an episode, whose show has the name, and for everything else what the house says of it. */
        fun part(c: Card): String = if (c.kind == "episode") listOf(episode(c.key), c.sub).filter { it.isNotEmpty() }.joinToString("  ") else c.sub

        /** A recording by hand that nobody named is called after its channel, which stands under its name as well (internal/keep, byChannel). */
        fun byChannel(c: Card): Boolean = c.kind == "recording" && c.title == c.sub && c.starts > 0

        /** The letters a scoreboard has for a team: "Lumberjacks" is LUM, "Marlow United" is MU. */
        fun team(name: String): String {
            val words = name.replace(Regex("[^\\p{L}\\p{N}\\s-]"), "").split(Regex("[\\s-]+")).filter { it.isNotEmpty() }
            if (words.isEmpty()) return name.take(3).uppercase()
            return (if (words.size == 1) words[0].take(3) else words.joinToString("") { it.take(1) }).take(4).uppercase()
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
        fun facts(flags: Int, episode: String, name: String): String = listOf(flag(flags), episode, name).filter { it.isNotEmpty() }.joinToString(", ")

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
