package tallylamp.tv.guide

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Hand
import tallylamp.core.guide.WholeList

/** The grid while somebody goes through a list of channels to change something about many of them. What the keys do then is said where the details stand. */
sealed interface Editing {
    val title: String

    /** What the keys do, and Back. */
    val say: String
    val list: WholeList
}

/**
 * OK ticks a channel, and the arrows are arrows: whoever has a thumb on them for the guide must not lose a list with one press. All, none and the others are in the menu of a held OK. Every tick is told to the house as it is made, one
 * after the other, so nothing has to be saved in the end; what the menu does with all of them can be taken back.
 */
class Ticking(
    override val title: String, override val list: WholeList, private val began: (ChannelRow) -> Boolean, private val scope: CoroutineScope,
    /** Tells the house that these are ticked or not. False: it says no, and has said why. */
    private val tell: suspend (List<ChannelRow>, Boolean) -> Boolean,
    /** Asked before all of them change at once: how to put back what ticks alone do not bring back, which is their order. */
    private val keeps: suspend () -> (suspend () -> Unit)? = { null },
    /** Everything is told, a moment after somebody has left. */
    private val told: () -> Unit,
) : Editing, Ticks {
    override val say = "OK ticks a channel. Hold OK to tick all of them, or none. Back when you are done."

    /** How it was before the menu changed all of them. */
    internal class Before(val ticked: Set<String>) {
        internal var puts: (suspend () -> Unit)? = null
    }

    private val changed = mutableStateMapOf<String, Boolean>()
    private val asks = Channel<suspend () -> Unit>(Channel.UNLIMITED)

    init {
        scope.launch {
            for (it in asks) it()
            told()
        }
    }

    override fun on(channel: ChannelRow) = changed[channel.key] ?: began(channel)
    override fun turn(c: ChannelRow) = turn(listOf(c), !on(c))

    private fun turn(all: List<ChannelRow>, to: Boolean) {
        val some = all.filter { on(it) != to }
        if (some.isEmpty()) return
        for (c in some) changed[c.key] = to
        does { if (!tell(some, to)) for (c in some) if (changed[c.key] == to) changed[c.key] = !to }
    }

    /** One after the other. Somebody may take something back when they have left already. */
    private fun does(what: suspend () -> Unit) {
        if (!asks.trySend(what).isSuccess) scope.launch {
            what()
            told()
        }
    }

    private val every: List<ChannelRow> get() = (0 until list.total).mapNotNull(list::channel)

    override fun all(to: Boolean) = turn(every, to)
    override fun invert() {
        val (ticked, not) = every.partition(::on)
        turn(ticked, false)
        turn(not, true)
    }

    /** Changes many of them with [how], and returns how it was. */
    internal fun many(how: Ticks.() -> Unit): Before {
        val before = Before(every.filter(::on).map { it.key }.toSet())
        does { before.puts = keeps() }
        how()
        return before
    }

    internal fun back(to: Before) {
        val (then, not) = every.partition { it.key in to.ticked }
        turn(not, false)
        turn(then, true)
        does { to.puts?.invoke() }
    }

    /** No more ticks come; what was ticked is still told. */
    fun done() {
        asks.close()
    }

    override val count: Int get() = every.count(::on)
}

/**
 * OK ticks a channel, and nothing happens with that: what is to be done with all of them is asked for by holding OK ([tallylamp.tv.change.ManySheet]), and told to the house in one piece.
 */
class Marking(override val title: String, override val list: WholeList) : Editing, Ticks {
    override val say = "OK ticks a channel. Hold OK for what to do with them, and to tick all or none. Back when you are done."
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
