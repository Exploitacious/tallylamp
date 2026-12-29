package tallylamp.core.house

import tallylamp.core.tune.Ring
import tallylamp.core.wire.Card
import tallylamp.core.wire.GuideChannel
import tallylamp.core.wire.GuideSync
import tallylamp.core.wire.GuideWindow
import tallylamp.core.wire.LockOpen
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Program
import tallylamp.core.wire.Target

/**
 * A list of channels with what is on them, in memory: what the arrows go through, and what the banner says about the next channel before the house has said anything. It goes round at the ends.
 * Of a list of thousands it is the part around the channel somebody is on ([partOf]); then it [ends] somewhere, and whoever comes near that asks for the next part. [now] is the time in unix seconds.
 */
class Lineup private constructor(
    val scope: String,
    /** What the house calls this state of it, to ask whether it is still true; empty for a part. */
    val tag: String,
    /** Until when its listings reach. */
    val until: Long,
    private val channels: List<GuideChannel>,
    private val rows: List<List<Program>>,
    private val whole: Boolean,
    private val now: () -> Long,
) : Ring {
    constructor(copy: GuideSync, now: () -> Long) : this(copy.scope, copy.tag, copy.to, copy.channels, copy.rows, true, now)

    private val at = HashMap<String, Int>(channels.size * 2).apply { channels.forEachIndexed { i, c -> putIfAbsent(c.key, i) } }

    /** How many channels are here. */
    val size get() = channels.size

    operator fun contains(key: String) = key in at
    operator fun get(key: String): Card? = at[key]?.let(::card)
    override fun beside(key: String, by: Int): Card? = at[key]?.let { if (whole) card(Math.floorMod(it + by, size)) else if (it + by in channels.indices) card(it + by) else null }
    fun first(): Card? = if (size > 0) card(0) else null

    /** Fewer than [by] channels are here in one direction from [key], or it is not here at all: time to ask for the part around it. Never of a whole list. */
    fun ends(key: String, by: Int): Boolean = !whole && (at[key]?.let { it < by || it >= size - by } ?: true)

    /** What a PIN had opened has shut again: the channels stay, and nothing says what is on those until the list has been read anew. */
    fun shut(): Lineup = if (channels.none { it.lock == LockOpen }) this
    else Lineup(scope, "", until, channels.map { if (it.lock == LockOpen) it.copy(lock = LockShut) else it }, channels.indices.map { i -> if (channels[i].lock == LockOpen) emptyList() else rows.getOrNull(i).orEmpty() }, whole, now)

    private fun card(i: Int): Card {
        val moment = now()
        val row = rows.getOrNull(i).orEmpty()
        val on = row.indexOfFirst { moment >= it.s && moment < it.e }
        return cardOf(channels[i], row.getOrNull(on), row.getOrNull(on + 1).takeIf { on >= 0 })
    }

    companion object {
        /** Several stretches of one list, each the continuation of the one before: at the end of the list its beginning goes on. */
        fun partOf(scope: String, parts: List<GuideWindow>, now: () -> Long) =
            Lineup(scope, "", parts.minOf { it.to }, parts.flatMap { it.channels }, parts.flatMap { it.rows }, false, now)
    }
}

/** Which rows of a list of [total] to ask for, for [each] of them on both sides of the row [at], in stretches of an offset and a length. The list goes round. */
fun around(at: Int, each: Int, total: Int): List<Pair<Int, Int>> {
    if (total <= 0) return emptyList()
    if (total <= 2 * each + 1) return listOf(0 to total)
    val from = at.coerceIn(0, total - 1) - each
    val to = from + 2 * each + 1
    return when {
        from < 0 -> listOf(total + from to -from, 0 to to)
        to > total -> listOf(from to total - from, 0 to to - total)
        else -> listOf(from to to - from)
    }
}

/** A channel of the guide as the tile it is everywhere else. */
fun cardOf(c: GuideChannel, on: Program? = null, next: Program? = null) = Card(
    key = c.key, kind = "channel", title = c.name, number = c.number, logo = c.logo, plate = c.plate, hue = on?.h?.ifEmpty { null } ?: c.hue, fav = c.fav,
    on = on?.let { OnAir(it.t, it.s, it.e, next?.t.orEmpty()) }, play = Target(c.key), lock = c.lock,
)
