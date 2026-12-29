package tallylamp.core.keep

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import tallylamp.core.wire.SeriesRule
import tallylamp.core.words.Say

/** A time of day and the days of the week it holds on, on one clock: [at] minutes after midnight, [nights] with Sunday as 0, none of them every day. */
data class Wall(val at: Int, val nights: Set<Int>)

/**
 * The hours of a recording rule are on the household's clock, and its days are evenings, which end at five in the morning (internal/keep/rule.go). A screen says and takes both on its own clock, where a day is a
 * calendar day. These go from one to the other by the next times the hour really comes, so that they stay right in another time zone and over a change to daylight saving time.
 */
object RuleClock {
    private const val NIGHT_ENDS = 5 * 60
    private val WEEK = (0..6).toSet()

    /** Sunday is 0, as the server counts them. */
    private fun dayOf(d: LocalDate) = d.dayOfWeek.value % 7
    private fun days(from: LocalDate, day: Int) = generateSequence(from) { it.plusDays(1) }.filter { dayOf(it) == day }
    private fun moment(d: LocalDate, at: Int, zone: ZoneId) = d.atStartOfDay().plusMinutes(at.toLong()).atZone(zone).toEpochSecond()
    private fun Set<Int>.orEveryDay() = if (size == 7) emptySet() else this

    /** The next time the rule's hour comes on each of its evenings, soonest first. A quarter past midnight of Monday's is on Tuesday. */
    fun next(rule: Wall, home: ZoneId, now: Long): List<Long> {
        val yesterday = Instant.ofEpochSecond(now).atZone(home).toLocalDate().minusDays(1)
        val after = if (rule.at < NIGHT_ENDS) 1L else 0L
        return rule.nights.ifEmpty { WEEK }.map { day -> days(yesterday, day).map { moment(it.plusDays(after), rule.at, home) }.first { it >= now } }.sorted()
    }

    /** The next time an hour and days of this screen's own clock come. */
    fun upcoming(wall: Wall, screen: ZoneId, now: Long): Long {
        val today = Instant.ofEpochSecond(now).atZone(screen).toLocalDate()
        return wall.nights.ifEmpty { WEEK }.minOf { day -> days(today, day).map { moment(it, wall.at, screen) }.first { it >= now } }
    }

    /** The rule's hour and days as this screen's clock has them. */
    fun here(rule: Wall, home: ZoneId, screen: ZoneId, now: Long): Wall {
        val times = next(rule, home, now).map { Instant.ofEpochSecond(it).atZone(screen) }
        return Wall(times.first().let { it.hour * 60 + it.minute }, times.map { dayOf(it.toLocalDate()) }.toSet().orEveryDay())
    }

    /** What to send for an hour and days that were chosen on this screen's clock. */
    fun there(wall: Wall, screen: ZoneId, home: ZoneId, now: Long): Wall {
        val times = wall.nights.ifEmpty { WEEK }.map { upcoming(Wall(wall.at, setOf(it)), screen, now) }.sorted().map { Instant.ofEpochSecond(it).atZone(home) }
        fun minute(t: java.time.ZonedDateTime) = t.hour * 60 + t.minute
        return Wall(minute(times.first()), times.map { dayOf(it.toLocalDate().minusDays(if (minute(it) < NIGHT_ENDS) 1 else 0)) }.toSet().orEveryDay())
    }

    /** "23:00" as minutes, null for "any time". */
    fun minutes(at: String): Int? = at.split(':').mapNotNull { it.toIntOrNull() }.takeIf { it.size == 2 }?.let { it[0] * 60 + it[1] }
    fun text(minutes: Int): String = "%02d:%02d".format(minutes / 60, minutes % 60)

    /** The rule's hour and days on this screen. A rule for any time has no hour to convert, and its days stay the household's evenings. */
    fun shown(rule: SeriesRule, home: ZoneId, screen: ZoneId, now: Long): Wall? = minutes(rule.at)?.let { here(Wall(it, rule.nights.toSet()), home, screen, now) }

    /** The rule with an hour and days chosen on this screen; [at] null for any time. */
    fun chosen(rule: SeriesRule, at: Int?, nights: Set<Int>, home: ZoneId, screen: ZoneId, now: Long): SeriesRule =
        if (at == null) rule.copy(at = "", nights = nights.sorted()) else there(Wall(at, nights), screen, home, now).let { rule.copy(at = text(it.at), nights = it.nights.sorted()) }

    /**
     * The rule in a sentence, without its period. [server]'s own is right wherever this screen's clock reads the rule's hour and days as they stand; anywhere else it is written here, in the words the server uses
     * (internal/keep/rule.go, Say).
     */
    fun says(rule: SeriesRule, server: String, channel: String, says: Say, home: ZoneId, now: Long): String {
        val at = minutes(rule.at) ?: return server
        val wall = here(Wall(at, rule.nights.toSet()), home, says.zone, now)
        if (wall.at == at && wall.nights == rule.nights.toSet().orEveryDay()) return server
        val nights = nightsSaid(wall.nights)
        val start = says.oclock(wall.at)
        val sentence = if (rule.minutes > 0) "${nights.ifEmpty { "every day" }} from $start to ${says.oclock((wall.at + rule.minutes) % (24 * 60))} on $channel".let { if (rule.title == channel) it.replaceFirstChar(Char::uppercase) else "${rule.title}, $it" } else {
            val who = Say.list(rule.names, "or")
            var on = when {
                who.isEmpty() -> nights
                nights.isEmpty() -> "any night with $who"
                rule.either -> "$nights or any night with $who,"
                else -> "$nights with $who"
            }
            on = on.ifEmpty { "every night" } + " around $start"
            "${rule.title}, ${on.removeSuffix(",")} on $channel" + if (rule.every) ", including repeats" else ", new episodes"
        }
        return sentence + kept(rule) + if (server.endsWith(".")) "." else ""
    }

    private fun kept(r: SeriesRule) = when {
        r.keep == "last" && r.keepN == 1 -> ", keeps only the latest episode"
        r.keep == "last" -> ", keeps the latest ${r.keepN}"
        r.keep == "watched" && r.keepN == 0 -> ", deletes after watching"
        r.keep == "watched" -> ", deletes ${Say.many(r.keepN, "day")} after watching"
        else -> ", keeps all episodes"
    } + if (r.must) ", records even if someone is watching" else ""

    /** "Mondays", "Mondays and Wednesdays", "Mondays to Thursdays"; "" for every day. */
    private fun nightsSaid(of: Set<Int>): String {
        if (of.isEmpty() || of.size == 7) return ""
        val week = Say.NIGHTS.indices.filter { Say.NIGHTS[it] in of }
        fun name(i: Int) = Say.night(Say.NIGHTS[i]) + "s"
        if (week.size >= 3 && week.last() - week.first() == week.size - 1) return "${name(week.first())} to ${name(week.last())}"
        return Say.list(week.map(::name))
    }
}

/**
 * The rule by the hour and the days, and how long episodes stay, are each one choice. Of a rule as a form began with it ([was]) and as it stands there now ([to]), this is what was changed, laid over the rule
 * as the house has it by now: the house takes a rule whole, and a form must not put back what another screen has set meanwhile.
 */
fun SeriesRule.taking(was: SeriesRule, to: SeriesRule): SeriesRule {
    fun <T> pick(of: SeriesRule.() -> T): T = if (to.of() != was.of()) to.of() else of()
    val hours = to.at != was.at || to.nights != was.nights
    val kept = to.keep != was.keep || to.keepN != was.keepN
    return copy(
        channel = pick { channel }, title = pick { title }, at = if (hours) to.at else at, nights = if (hours) to.nights else nights, minutes = pick { minutes }, every = pick { every },
        padStart = pick { padStart }, padStop = pick { padStop }, must = pick { must }, keep = if (kept) to.keep else keep, keepN = if (kept) to.keepN else keepN,
    )
}
