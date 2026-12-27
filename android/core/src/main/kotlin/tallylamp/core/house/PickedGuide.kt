package tallylamp.core.house

import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.GuidePage
import tallylamp.core.guide.GuideSource
import tallylamp.core.guide.PageRequest
import tallylamp.core.wire.ChannelDetail

/**
 * A guide of a few channels that the house has no list of, such as those that were on here last: each is asked for by itself. A channel that is gone meanwhile is left out by whoever makes [keys];
 * here it is a row without listings, so that every row stays where it was drawn.
 */
class PickedGuide(private val house: HouseClient, private val keys: List<Pair<String, String>>) : GuideSource {
    private val had = HashMap<String, ChannelDetail>()

    override suspend fun page(request: PageRequest): GuidePage {
        val part = keys.drop(request.offset).take(request.limit)
        val rows = part.map { (key, name) ->
            val it = had[key] ?: when (val answer = house.channel(key)) {
                is Good -> answer.value.also { d -> had[key] = d }
                is Failed.Refused -> null
                is Failed -> throw NoGuide(answer)
            }
            if (it == null) ChannelRow(key, name) to emptyList()
            else it.card.let { c -> ChannelRow(c.key, c.title, c.number, c.logo, c.plate, it.channel.hue, it.channel.catchup, c.fav, lock = c.lock) } to
                it.schedule.filter { p -> p.e > request.from && p.s < request.to }.map(::programOf)
        }
        return GuidePage(minOf(request.offset, keys.size), keys.size, rows.map { it.first }, rows.map { it.second }, version = keys.hashCode().toLong())
    }

    override suspend fun indexOf(scope: String, number: Int): Int? = null
}
