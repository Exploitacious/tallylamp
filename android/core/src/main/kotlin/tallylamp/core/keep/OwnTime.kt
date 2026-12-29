package tallylamp.core.keep

import java.time.LocalDate
import java.time.ZoneId
import kotlinx.serialization.Serializable
import tallylamp.core.wire.Card
import tallylamp.core.wire.HouseholdPad
import tallylamp.core.wire.Program
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.words.Say

/**
 * What a recording is changed to, or made with (docs/API.md, RecordRequest). Not the generated type, because there a zero is as good as nothing said, and "start no minute early" has to be
 * told from "as the house has it".
 */
@Serializable
data class RecordWrite(
    val channel: String,
    val start: Long,
    val stop: Long,
    val title: String,
    val padStart: Int? = null,
    val padStop: Int? = null,
    val must: Boolean? = null,
    val fromReel: Boolean? = null,
)

/**
 * The form for a time of one's own: a channel, a day, from when and for how long, and on which days again. Also for the times of a recording that is planned already, and for a reminder at
 * a chosen time.
 */
data class OwnTime(
    val channel: Card? = null,
    /** Empty: it is called after its channel. */
    val name: String = "",
    val day: LocalDate,
    /** Minutes after midnight. */
    val from: Int,
    val minutes: Int = 60,
    /** Null: once, on [day]. Otherwise the days of the week, Sunday is 0; none of them is every day. */
    val nights: Set<Int>? = null,
    /** Null: as the house has it. */
    val before: Int? = null,
    val after: Int? = null,
    val must: Boolean = false,
    /** What is changed: a recording, or a rule. 0 for a new one. */
    val recording: Long = 0,
    val rule: Long = 0,
    /** It runs already: only its end can move. */
    val runs: Boolean = false,
) {
    /** Through midnight and a change of the clock it is still that many minutes. */
    fun start(zone: ZoneId): Long = day.atStartOfDay().plusMinutes(from.toLong()).atZone(zone).toEpochSecond()
    fun stop(zone: ZoneId): Long = start(zone) + minutes * 60L

    /** Without a name it is the channel's, without an hour: every screen says the hours beside it, also after they were changed. */
    fun title(): String = name.trim().ifEmpty { channel?.title.orEmpty() }

    /**
     * What the form says will happen: the name somebody typed or else the channel's, and when. What repeats says its hours once, and the next day it comes on.
     */
    fun comes(says: Say, now: Long, reminds: Boolean = false): String {
        val what = title()
        val days = nights ?: return "$what. ${says.day(start(says.zone), now)}, ${if (reminds) says.ofDay(from) else says.times(start(says.zone), stop(says.zone))}."
        val next = RuleClock.upcoming(Wall(from, days), says.zone, now)
        return "$what. ${Say.nights(days)}, ${says.range(next, next + minutes * 60L)}. Next: ${Say.midway(says.day(next, now))}."
    }

    /** Why it cannot be done like this, or null. [reminds]: it is an alert, which is of no use once its moment has passed, however long the hidden duration would still run. */
    fun wrong(zone: ZoneId, now: Long, reminds: Boolean = false): String? = when {
        channel == null -> "Choose a channel"
        nights == null && (if (reminds) start(zone) else stop(zone)) <= now -> "That time has already passed"
        else -> null
    }

    fun write(says: Say) = RecordWrite(channel!!.key, start(says.zone), stop(says.zone), title(), before ?: HouseholdPad, after ?: HouseholdPad, must, if (recording == 0L) start(says.zone) < System.currentTimeMillis() / 1000 else null)

    /**
     * What to send for a recording that is there: only what is another than the form began with ([was]), so that nothing somebody else set meanwhile goes back. An hour of 0 and minutes that are left out stay as
     * they are, so "Default" that was chosen is said as such. Whether it must be had is taken for "no" when it is left out, so it is always said: as the house has it by [now], unless it was changed here. So is
     * the end where only one of the start and the duration was changed here: the other one is as the house has it by [now], which may not be what the form opened with.
     */
    fun write(says: Say, was: OwnTime, now: Recording?): RecordWrite {
        val moved = day != was.day || from != was.from
        val longer = minutes != was.minutes
        val begins = if (moved) start(says.zone) else now?.start ?: start(says.zone)
        val lasts = if (longer) minutes * 60L else now?.let { it.stop - it.start } ?: (minutes * 60L)
        fun chosen(n: Int?, had: Int?) = if (n == had) null else n ?: HouseholdPad
        return RecordWrite(
            channel!!.key, if (moved) begins else 0, if (moved || longer) begins + lasts else 0, title(), chosen(before, was.before), chosen(after, was.after),
            if (must != was.must) must else now?.must ?: must,
        )
    }

    /** Again and again it is a rule by the clock, which is kept on the household's ([home]): what was chosen here is this screen's. */
    fun rule(says: Say, home: ZoneId, now: Long) = RuleClock.chosen(
        SeriesRule(channel = channel!!.key, title = title(), minutes = minutes, padStart = before, padStop = after, must = must), from, nights.orEmpty(), home, says.zone, now,
    )

    companion object {
        const val LONGEST = 12 * 60

        /** "Record even if someone is watching", beside every switch and line that says it: the web app and the server have the same words (internal/keep, sayMust). */
        const val MUST_ABOUT = "Stops what viewers in Tallylamp are watching; they may be asked first and can then skip the recording. Another TV app is stopped only if an adult chooses Start recording."

        /** Steps of five minutes, from the next one on. */
        fun empty(now: Long, says: Say, channel: Card? = null): OwnTime {
            val next = (now / 300 + 1) * 300
            return OwnTime(channel, day = says.date(next), from = minuteOf(next, says))
        }

        /** Filled in from a program: somebody wants a little more of it, or it every week. */
        fun of(channel: Card, p: Program, says: Say) = OwnTime(channel, p.t, says.date(p.s), minuteOf(p.s, says), ((p.e - p.s) / 60).toInt().coerceIn(5, LONGEST))

        fun of(r: Recording, says: Say) = OwnTime(
            Card(r.channel, "channel", r.channelName, logo = r.card.logo, hue = r.card.hue), typed(r.card.title, r.channelName), says.date(r.start), minuteOf(r.start, says), ((r.stop - r.start) / 60).toInt().coerceIn(5, LONGEST),
            before = r.padStart, after = r.padStop, must = r.must, recording = r.id, runs = r.state == "recording",
        )

        fun of(s: Series, now: Long, says: Say, home: ZoneId): OwnTime {
            val wall = RuleClock.shown(s.rule, home, says.zone, now) ?: Wall(20 * 60, s.rule.nights.toSet())
            return OwnTime(s.card, typed(s.title, s.card.title), says.date(now), wall.at, s.rule.minutes, wall.nights, s.rule.padStart, s.rule.padStop, s.must, rule = s.id)
        }

        /**
         * The name somebody gave it, or "". The channel's own name is none, and neither is one that was made of the channel and an hour, as before: taken for typed it would keep the old channel's name
         * or hour when a rule is moved. Whatever clock it was written by.
         */
        private fun typed(name: String, channel: String) = name.takeUnless { it == channel || it.startsWith("$channel ") && MADE.matches(it.substring(channel.length + 1)) }.orEmpty()

        private val MADE = Regex("\\d{1,2}:\\d\\d([ \u00a0][AP]M)?")

        private fun minuteOf(t: Long, says: Say) = java.time.Instant.ofEpochSecond(t).atZone(says.zone).let { it.hour * 60 + it.minute }
    }
}

/**
 * The rule as it is sent: "Default" for the minutes is said (docs/API.md, "Extra minutes"). Left out would mean that too for a rule, but a form sends what it shows.
 */
fun SeriesRule.sent(): SeriesRule = copy(padStart = padStart ?: HouseholdPad, padStop = padStop ?: HouseholdPad)

/**
 * One turn of a wheel of minutes: to the next five, up or down, and round the same hour. The hour stands on a wheel of its own, and somebody who has set it has set it: from 6:55 the next is 6:00.
 * [at] is minutes counted from a full hour.
 */
fun turnsMinutes(at: Int, by: Int): Int {
    val m = at % 60
    val to = if (by > 0) (m / 5 + 1) * 5 else (m + 4) / 5 * 5 - 5
    return at - m + to.mod(60)
}

/** How long the episodes of a series stay, as the few choices somebody needs. The one that is set is among them, whatever it is. */
data class Keeping(val keep: String, val n: Int) {
    val label: String
        get() = when {
            keep == "last" && n == 1 -> "Latest episode only"
            keep == "last" -> "Latest $n"
            keep == "watched" && n == 0 -> "Delete after watching"
            keep == "watched" && n % 7 == 0 -> "${Say.many(n / 7, "week")} after watching"
            keep == "watched" -> "${Say.many(n, "day")} after watching"
            else -> "Keep all"
        }

    companion object {
        private val USUAL = listOf(Keeping("", 0), Keeping("last", 3), Keeping("last", 5), Keeping("last", 10), Keeping("last", 20), Keeping("watched", 0), Keeping("watched", 3), Keeping("watched", 14))
        fun of(r: SeriesRule) = if (r.keep.isEmpty()) USUAL[0] else Keeping(r.keep, r.keepN)
        fun choices(now: Keeping) = if (now in USUAL) USUAL else USUAL + now
    }
}
