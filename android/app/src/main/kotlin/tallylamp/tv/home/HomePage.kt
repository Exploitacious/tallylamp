package tallylamp.tv.home

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Settle
import tallylamp.core.pages.Page
import tallylamp.core.wire.Card
import tallylamp.core.wire.Home
import tallylamp.core.wire.Row
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.CardHead
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.HoldHint
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.Stack
import tallylamp.tv.cards.StackRow
import tallylamp.tv.cards.stackOf
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.MainRail
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.look.look

/** Home: the one thing that leads, and the rows of the house under it. */
@Composable
fun HomePage() = Browsing { HomeRows() }

@Composable
private fun HomeRows() {
    val acts = LocalActs.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val now = LocalNow.current
    val asked = acts.catalogue.home
    val fresh = asked.now()
    val no by asked.no.collectAsState()
    val line by hub.line.collectAsState()
    val still = remember(asked) { StillHome() }
    val shown = still.shows(fresh, now, marked) { h -> h.lead?.action == "Join" && line?.card?.key != h.lead?.card?.key }

    // A program ended or began: what is on now is a question for the house, once a minute at most.
    LaunchedEffect(now / 60) { if (shown != null && Settle.outrun(shown.rows.flatMap { it.cards }, now)) asked.stale() }

    val head = remember { Head() }
    Box(Modifier.fillMaxSize().onPreviewKeyEvent { still.touched = true; false }) {
        val lead = shown?.let { h -> Settle.lead(h) { marked.over(it) } }
        val rows = shown?.rows.orEmpty().mapNotNull { r ->
            // What leads is not said twice in the row right under it.
            val cards = r.cards.filter { c -> if (r.id == "continue") !marked.over(c) && c.key != lead?.card?.key else !marked.away(c) }
            if (cards.isEmpty()) null else r.copy(cards = cards)
        }
        if (shown == null || lead == null && rows.isEmpty()) return@Box NothingYet(shown, no?.say) { asked.stale() }
        // Under what they were watching, never above it.
        val asks = wantsToAsk(shown.ask, still.touched)
        val all = stackOf(rows, head, begins = lead == null) { r -> if (r.id == "continue") acts::play else null }.toMutableList()
        if (asks) all.add(minOf(all.size, (rows.indexOfFirst { it.id == "continue" }.takeIf { it >= 0 } ?: 0) + 1), StackRow("ask", "ask/choose") { AskRow(head) })
        Stack(Page.Home, all, stage = lead?.let { { LeadStage(it) } }) { CardHead(head, "Home") }
        HoldHint()
    }
}

/** What Home shows: the first answer as it is, and from the first key on only what does not move anything ([Settle]). */
internal class StillHome {
    var touched = false
    private var from: Home? = null
    private var shown: Home? = null

    fun shows(fresh: Home?, now: Long, marked: Marked, over: (Home) -> Boolean): Home? {
        val had = shown
        if (fresh != null && fresh !== from) {
            from = fresh
            shown = if (touched && had != null) Settle.home(had, fresh, over(had), now, marked::away) else fresh
        }
        shown = shown?.let { Settle.current(it, now) }
        return shown
    }
}

@Composable
private fun NothingYet(home: Home?, no: String?, again: () -> Unit) {
    val hub = LocalHub.current
    val lists = hub.boot.collectAsState().value?.catalog
    val space = look.space
    Box(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX, top = space.gutterY)) {
        when {
            no != null -> Trouble(no, listOf(Answer("Try again", icon = Icon.REFRESH, onPress = again)), Modifier.padding(space.s24), "Home didn't load")
            home == null -> {
                Holder()
                Waiting()
            }
            lists?.state == "loading" -> {
                Holder()
                Empty("The channels are coming in", lists.problem.ifEmpty { "This page fills itself as channels and movies arrive from the provider." }, icon = Icon.HOME)
            }
            else -> Empty("Nothing to show yet", "This page fills itself as channels and movies arrive from the provider.", icon = Icon.HOME, answer = Answer("Look again", icon = Icon.REFRESH, onPress = again))
        }
    }
    MainRail(Page.Home)
}
