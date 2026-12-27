package tallylamp.tv.guide

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Hand
import tallylamp.core.guide.WholeList

/** The grid while somebody goes through a list of channels to change something about many of them. What the keys do then is said where the details stand. */
sealed interface Editing {
    val title: String

    /** What OK, Left and Right do, and Back. */
    val say: String
    val list: WholeList
}

/** OK ticks a channel; Left takes all ticks away and Right sets them all. Every tick is told to the house as it is made, one after the other, so nothing has to be saved in the end. */
class Ticking(
    override val title: String, override val list: WholeList, private val began: (ChannelRow) -> Boolean, scope: CoroutineScope, private val tell: suspend (ChannelRow, Boolean) -> Boolean,
    /** Everything is told, a moment after somebody has left. */
    private val told: () -> Unit,
) : Editing, Ticks {
    override val say = "OK ticks a channel. Left takes all ticks away, Right sets them all. Back when you are done."
    private val changed = mutableStateMapOf<String, Boolean>()
    private val asks = Channel<Pair<ChannelRow, Boolean>>(Channel.UNLIMITED)

    private val work: Job = scope.launch {
        for ((c, on) in asks) if (changed[c.key] == on && !tell(c, on)) changed[c.key] = !on // the house says no, and has said why
        told()
    }

    override fun on(channel: ChannelRow) = changed[channel.key] ?: began(channel)
    override fun turn(c: ChannelRow) = turn(c, !on(c))

    private fun turn(c: ChannelRow, to: Boolean) {
        if (on(c) == to) return
        changed[c.key] = to
        asks.trySend(c to to)
    }

    override fun all(to: Boolean) {
        for (i in 0 until list.total) list.channel(i)?.let { turn(it, to) }
    }

    override fun invert() {
        for (i in 0 until list.total) list.channel(i)?.let(::turn)
    }

    /** No more ticks come; what was ticked is still told. */
    fun done() {
        asks.close()
    }

    override val count: Int get() = (0 until list.total).count { i -> list.channel(i)?.let(::on) == true }
}

/**
 * OK ticks a channel, and nothing happens with that: what is to be done with all of them is asked for by holding OK ([tallylamp.tv.change.ManySheet]), and told to the house in one piece.
 */
class Marking(override val title: String, override val list: WholeList) : Editing, Ticks {
    override val say = "OK ticks a channel, Left takes all ticks away, Right sets them all. Hold OK for what to do with them. Back when you are done."
    private val ticked = mutableStateMapOf<String, Boolean>()

    /** Those that are ticked, in the order of the list. */
    val keys: List<String> get() = list.keys.filter { it in ticked }
    override val count get() = ticked.size
    override fun on(channel: ChannelRow) = channel.key in ticked
    override fun turn(c: ChannelRow) {
        if (ticked.remove(c.key) == null) ticked[c.key] = true
    }

    override fun all(to: Boolean) {
        ticked.clear()
        if (to) for (k in list.keys) ticked[k] = true
    }

    override fun invert() {
        val were = ticked.keys.toSet()
        ticked.clear()
        for (k in list.keys) if (k !in were) ticked[k] = true
    }
}

/**
 * OK picks a channel up and puts it down. While it is up it goes with the arrows, by pages when they are held, with Left to the top and with Right to the end, and digits send it to a place; Back puts it
 * back where it was. [begins]: the channel somebody is on is picked up already.
 */
class Ordering(override val title: String, override val list: WholeList, internal val begins: Boolean = false, private val tell: (List<String>) -> Unit) : Editing {
    var hand by mutableStateOf<Hand?>(null)
        private set
    val carries get() = hand != null
    override val say
        get() = if (carries) "Up and Down move it, held they go by pages. Left takes it to the top, Right to the end, and digits to a place. OK puts it down, Back puts it back." else "OK picks a channel up to move it. Back when you are done."
    private var told = list.keys

    /** [at]: the row somebody is on. [page]: rows in sight. */
    fun turn(at: Int, page: Int) {
        if (carries) {
            hand = null
            keep()
        } else hand = Hand(at, list.total, page)
    }

    /** Where it was before it was picked up. */
    fun putsBack(at: Int): Int {
        val from = hand?.from ?: return at
        hand = null
        return list.move(at, from)
    }

    private fun keep() {
        val now = list.keys
        if (now == told) return
        told = now
        tell(now)
    }

    fun done() {
        hand = null
        keep()
    }
}
