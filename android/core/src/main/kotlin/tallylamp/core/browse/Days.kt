package tallylamp.core.browse

import tallylamp.core.wire.HistoryItem
import tallylamp.core.words.Say

/** One day of what was watched. [secs]: how long, all together. */
data class Day(val name: String, val items: List<HistoryItem>) {
    val secs: Double get() = items.sumOf { it.secs }
}

/** What a page of the history leaves out, which is a matter of looking and changes nothing in the history. */
data class HistoryView(
    /** "", "film", "show" or "channel": only that kind. */
    val kind: String = "",
    /** Without what is on a channel this moment. */
    val withoutNow: Boolean = false,
    /** How many days back, 0 for all. */
    val days: Int = 0,
) {
    fun has(it: HistoryItem, now: Long, say: Say): Boolean = when {
        days > 0 && say.days(it.at, now) >= days -> false
        kind == "film" && it.card.kind != "film" -> false
        kind == "show" && it.card.kind != "episode" && it.card.kind != "show" -> false
        kind == "channel" && it.card.kind != "channel" -> false
        // Something that ended a moment ago on a channel is still being watched.
        withoutNow && it.card.kind == "channel" && now - it.at < 3 * 60 -> false
        else -> true
    }

    /** Nothing older is worth asking for. */
    fun ends(items: List<HistoryItem>, now: Long, say: Say): Boolean = days > 0 && items.isNotEmpty() && say.days(items.last().at, now) >= days
}

/** What was watched, day by day on the calendar of this screen, newest first. */
fun byDay(items: List<HistoryItem>, now: Long, say: Say): List<Day> {
    val out = mutableListOf<Day>()
    for (it in items) {
        val name = say.day(it.at, now)
        if (out.lastOrNull()?.name == name) out[out.lastIndex] = out.last().let { d -> d.copy(items = d.items + it) } else out += Day(name, listOf(it))
    }
    return out
}
