package tallylamp.core.house

import java.io.IOException
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.GuidePage
import tallylamp.core.guide.GuideSource
import tallylamp.core.guide.PageRequest
import tallylamp.core.guide.Program
import tallylamp.core.wire.GuideChannel
import tallylamp.core.wire.GuideSync
import tallylamp.core.wire.GuidePlace

/** The house did not give a page of the guide. The store keeps what it has and asks again; [why] has the words for people. */
class NoGuide(val why: Failed) : IOException(why.code)

/** The guide of the house for the guide's store, which knows nothing of the wire. [sort] and [all] as in [HouseClient.guide]. */
class HouseGuide(private val house: HouseClient, var sort: String = "", var all: Boolean = false, /** "first" or "only", as [HouseClient.guide] has it. */ private val favs: String = "", private val bare: Boolean = false) : GuideSource {
    override suspend fun page(request: PageRequest): GuidePage {
        val hours = (request.to - request.from) / 3600.0
        return when (val answer = house.guide(request.scope, request.offset, request.limit, request.from, hours, sort = sort, all = all, favs = favs, bare = bare)) {
            is Failed -> throw NoGuide(answer)
            is Good -> answer.value.let { GuidePage(it.offset, it.total, it.channels.map(::rowOf), it.rows.map { row -> row.map(::programOf) }, it.version, it.first, it.last) }
        }
    }

    override suspend fun indexOf(scope: String, number: Int): Int? = place { house.place(scope, number = number, sort = sort, all = all, favs = favs) }

    /** The row a channel is on, to open the guide at what plays. Null when it is not in this list. */
    suspend fun indexOf(scope: String, channel: String): Int? = place { house.place(scope, channel = channel, sort = sort, all = all, favs = favs) }

    private suspend fun place(ask: suspend () -> Answer<GuidePlace>): Int? = when (val answer = ask()) {
        is Good -> answer.value.index
        is Failed -> if (answer is Failed.Refused && answer.status == 404) null else throw NoGuide(answer)
    }
}

fun rowOf(c: GuideChannel) = ChannelRow(c.key, c.name, c.number, c.logo, c.plate, c.hue, c.catchup, c.fav, c.spec, c.lock)
fun programOf(p: tallylamp.core.wire.Program) = Program(p.s, p.e, p.t, p.sub, p.n, p.h, p.f)

/** A whole list, as one page of the guide. */
fun pageOf(s: GuideSync) = GuidePage(0, s.channels.size, s.channels.map(::rowOf), s.rows.map { row -> row.map(::programOf) }, first = s.from, last = s.to)
