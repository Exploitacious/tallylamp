package tallylamp.core.keep

import java.time.LocalDate
import java.time.ZoneId
import kotlinx.serialization.Serializable
import tallylamp.core.wire.Card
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
    /** Empty: it is called after its channel and its hour. */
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

    fun title(says: Say): String = name.trim().ifEmpty { "${channel?.title.orEmpty()} ${says.ofDay(from)}" }

    /** Why it cannot be done like this, or null. */
    fun wrong(zone: ZoneId, now: Long): String? = when {
        channel == null -> "Choose a channel"
        nights == null && stop(zone) <= now -> "That is over already"
        else -> null
    }

    fun write(says: Say) = RecordWrite(channel!!.key, start(says.zone), stop(says.zone), title(says), before, after, must, if (recording == 0L) start(says.zone) < System.currentTimeMillis() / 1000 else null)

    /** Again and again it is a rule by the clock. */
    fun rule(says: Say) = SeriesRule(
        channel = channel!!.key, title = title(says), nights = nights.orEmpty().sorted(), at = "%02d:%02d".format(from / 60, from % 60), minutes = minutes, padStart = before, padStop = after, must = must,
    )

    companion object {
        const val LONGEST = 12 * 60

        /** Steps of five minutes, from the next one on. */
        fun empty(now: Long, says: Say, channel: Card? = null): OwnTime {
            val next = (now / 300 + 1) * 300
            return OwnTime(channel, day = says.date(next), from = minuteOf(next, says))
        }

        /** Filled in from a program: somebody wants a little more of it, or it every week. */
        fun of(channel: Card, p: Program, says: Say) = OwnTime(channel, p.t, says.date(p.s), minuteOf(p.s, says), ((p.e - p.s) / 60).toInt().coerceIn(5, LONGEST))

        fun of(r: Recording, says: Say) = OwnTime(
            Card(r.channel, "channel", r.channelName, logo = r.card.logo, hue = r.card.hue), r.card.title, says.date(r.start), minuteOf(r.start, says), ((r.stop - r.start) / 60).toInt().coerceIn(5, LONGEST),
            before = r.padStart, after = r.padStop, must = r.must, recording = r.id, runs = r.state == "recording",
        )

        fun of(s: Series, now: Long, says: Say): OwnTime {
            val (h, m) = s.rule.at.split(':').mapNotNull { it.toIntOrNull() }.takeIf { it.size == 2 } ?: listOf(20, 0)
            return OwnTime(s.card, s.title, says.date(now), h * 60 + m, s.rule.minutes, s.rule.nights.toSet(), s.rule.padStart, s.rule.padStop, s.must, rule = s.id)
        }

        private fun minuteOf(t: Long, says: Say) = java.time.Instant.ofEpochSecond(t).atZone(says.zone).let { it.hour * 60 + it.minute }
    }
}

/** How long the episodes of a series stay, as the few choices somebody needs. The one that is set is among them, whatever it is. */
data class Keeping(val keep: String, val n: Int) {
    val label: String
        get() = when {
            keep == "last" && n == 1 -> "Only the newest"
            keep == "last" -> "The last $n"
            keep == "watched" && n == 0 -> "Until it is watched"
            keep == "watched" && n % 7 == 0 -> "Until ${Say.many(n / 7, "week")} after it is watched"
            keep == "watched" -> "Until ${Say.many(n, "day")} after it is watched"
            else -> "All of them"
        }

    companion object {
        private val USUAL = listOf(Keeping("", 0), Keeping("last", 3), Keeping("last", 5), Keeping("last", 10), Keeping("last", 20), Keeping("watched", 0), Keeping("watched", 3), Keeping("watched", 14))
        fun of(r: SeriesRule) = if (r.keep.isEmpty()) USUAL[0] else Keeping(r.keep, r.keepN)
        fun choices(now: Keeping) = if (now in USUAL) USUAL else USUAL + now
    }
}
