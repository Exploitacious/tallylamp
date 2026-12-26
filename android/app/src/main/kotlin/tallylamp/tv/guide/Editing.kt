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

    fun turn(c: ChannelRow, to: Boolean = !on(c)) {
        if (on(c) == to) return
        changed[c.key] = to
        asks.trySend(c to to)
    }

    fun all(to: Boolean) {
        for (i in 0 until list.total) list.channel(i)?.let { turn(it, to) }
    }

    /** No more ticks come; what was ticked is still told. */
    fun done() {
        asks.close()
    }

    val count: Int get() = (0 until list.total).count { i -> list.channel(i)?.let(::on) == true }
}

/** OK picks a channel up and puts it down; while it is up it goes with the arrows, with Left to the top and with Right to the end. */
class Ordering(override val title: String, override val list: WholeList, private val tell: (List<String>) -> Unit) : Editing {
    var carries by mutableStateOf(false)
        private set
    override val say
        get() = if (carries) "Up and Down move it, Left takes it to the top and Right to the end. OK puts it down." else "OK picks a channel up to move it. Back when you are done."
    private var told = list.keys

    fun turn() {
        carries = !carries
        if (!carries) keep()
    }

    private fun keep() {
        val now = list.keys
        if (now == told) return
        told = now
        tell(now)
    }

    fun done() {
        carries = false
        keep()
    }
}
