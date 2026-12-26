package tallylamp.core.house

import tallylamp.core.tune.Ring
import tallylamp.core.wire.Card
import tallylamp.core.wire.GuideChannel
import tallylamp.core.wire.GuideSync
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Program
import tallylamp.core.wire.Target

/**
 * A list of channels with what is on them, all of it in memory: what the arrows go through, and what the banner says about the next channel before the house has said anything.
 * It goes round at the ends. [now] is the time in unix seconds.
 */
class Lineup(private val copy: GuideSync, private val now: () -> Long) : Ring {
    private val at = HashMap<String, Int>(copy.channels.size * 2).apply { copy.channels.forEachIndexed { i, c -> put(c.key, i) } }

    val scope get() = copy.scope
    val tag get() = copy.tag
    val size get() = copy.channels.size

    /** Until when its listings reach. */
    val until get() = copy.to

    operator fun contains(key: String) = key in at
    operator fun get(key: String): Card? = at[key]?.let(::card)
    override fun beside(key: String, by: Int): Card? = at[key]?.let { card(Math.floorMod(it + by, size)) }
    fun first(): Card? = if (size > 0) card(0) else null

    private fun card(i: Int): Card {
        val moment = now()
        val row = copy.rows.getOrNull(i).orEmpty()
        val on = row.indexOfFirst { moment >= it.s && moment < it.e }
        return cardOf(copy.channels[i], row.getOrNull(on), row.getOrNull(on + 1).takeIf { on >= 0 })
    }
}

/** A channel of the guide as the tile it is everywhere else. */
fun cardOf(c: GuideChannel, on: Program? = null, next: Program? = null) = Card(
    key = c.key, kind = "channel", title = c.name, number = c.number, logo = c.logo, plate = c.plate, hue = on?.h?.ifEmpty { null } ?: c.hue, fav = c.fav,
    on = on?.let { OnAir(it.t, it.s, it.e, next?.t.orEmpty()) }, play = Target(c.key),
)
