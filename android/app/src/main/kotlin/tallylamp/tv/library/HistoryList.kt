package tallylamp.tv.library

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import tallylamp.core.wire.LockOpen
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.wire.HistoryItem
import tallylamp.tv.cards.Acts

/** The history as far as somebody has gone back in it, sixty at a time. It outlives the page, so that who comes back from a film is at the line they left. */
class HistoryList(private val client: HouseClient, private val scope: CoroutineScope) {
    /** Read by whoever draws it. */
    var version by mutableIntStateOf(0)
        private set
    var items: List<HistoryItem> = emptyList()
        private set

    /** Taken out here, and not told to the house yet. */
    var gone: Set<Long> = emptySet()
        private set
    var no: Failed? = null
        private set

    /** The question that had no answer: from which entry back. */
    private var unanswered = 0L
    fun retry() = ask(unanswered)

    /** How often the newest were asked for and the house has answered, or not. */
    var answers by mutableIntStateOf(0)
        private set

    /** The first answer was here. */
    var asked = false
        private set
    private var ends = false

    /** Only what can still be played. What was left out is not here, so the list begins anew with it; what is on the page stays until that has come. */
    var playable: Boolean? = null
        set(only) {
            if (field == only) return
            val first = field == null
            field = only
            if (first) return
            job?.cancel()
            anew = true
            ask(0)
        }
    private var anew = false
    private var job: Job? = null

    /** The list is being asked for from the beginning, because what it keeps to has changed. */
    val renewing get() = anew && job?.isActive == true

    /** The newest are asked for again; what is known further back stays. */
    fun again() = ask(0)
    fun more() {
        if (asked && !ends) items.lastOrNull()?.let { ask(it.id) }
    }

    private fun ask(before: Long) {
        if (job?.isActive == true) return
        job = scope.launch {
            when (val it = client.history(before, playable)) {
                is Good -> {
                    no = null
                    val fresh = it.value.items
                    if (before == 0L) {
                        // What the new page reaches back to is known already: the rest behind it is as it was.
                        val rest = items.dropWhile { i -> fresh.isEmpty() || i.id >= fresh.last().id }
                        val joins = !anew && items.any { i -> fresh.any { f -> f.id == i.id } }
                        items = if (joins && it.value.more) fresh + rest else fresh
                        if (!joins || !it.value.more) ends = !it.value.more
                        anew = false
                    } else {
                        items = items + fresh
                        ends = !it.value.more
                    }
                    asked = true
                }
                is Failed -> {
                    no = it
                    unanswered = before
                }
            }
            if (before == 0L) answers++
            version++
        }
    }

    /** What a PIN had opened has shut: the list is not shown as it was read while it was open, and begins anew. */
    fun forgetsOpened() {
        if (items.none { it.card.lock == LockOpen }) return
        items = emptyList()
        job?.cancel()
        asked = false
        anew = true
        version++
        ask(0)
    }

    fun remove(acts: Acts, item: HistoryItem) {
        gone = gone + item.id
        version++
        acts.tv.notices.undo("Removing ${acts.tv.keeping.says.called(item.card)} from history.", { gone = gone - item.id; version++ }, gone = {
            acts.ask({ client.forgetHistory(item.id) }, { gone = gone - item.id; version++ }) {
                items = items.filter { it.id != item.id }
                version++
                acts.hub.did("history")
            }
        })
    }

    fun clear(acts: Acts) = acts.ask({ client.forgetAllHistory() }) {
        items = emptyList()
        ends = true
        version++
        acts.tv.notices.say("History cleared")
        acts.hub.did("history")
    }
}
