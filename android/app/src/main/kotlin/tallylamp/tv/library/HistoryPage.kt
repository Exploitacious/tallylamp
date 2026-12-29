package tallylamp.tv.library

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.unit.dp
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.each
import tallylamp.core.browse.Do
import tallylamp.core.browse.Entry
import tallylamp.core.browse.HistoryView
import tallylamp.core.browse.byDay
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.HistoryItem
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.chosen
import tallylamp.tv.cards.nameOf
import tallylamp.tv.cards.rememberFor
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.ChoiceList
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.IconButton
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.keepsInSight
import tallylamp.tv.look.look

/** What was watched on every screen of the house, day by day, newest first. What the page leaves out is only not shown. */
@Composable
fun HistoryPage(page: Page.History) = Browsing { TheHistory(page) }

private val KINDS = listOf("" to "Everything", "film" to "Movies", "show" to "Shows", "channel" to "Channels")

@Composable
private fun TheHistory(page: Page.History) {
    val acts = LocalActs.current
    val tv = LocalTv.current
    val hub = LocalHub.current
    val say = LocalSay.current
    val now = LocalNow.current
    val space = look.space
    val memory = LocalFocusMemory.current
    var kind by rememberFor("kind/${page.kind}") { page.kind }
    var withoutNow by rememberSaveable { mutableStateOf(false) }
    val days = chosen(All.Banner.historyDays)
    val list = acts.catalogue.history()
    list.version
    val onlyPlayable = hub.boot.collectAsState().value?.prefs?.historyPlayable == true
    LaunchedEffect(list, onlyPlayable) { list.playable = onlyPlayable }
    val view = HistoryView(kind, withoutNow, days)
    val shown = list.items.filter { it.id !in list.gone && view.has(it, now, say) }
    val state = rememberLazyListState()
    val s by hub.onAir()

    // Opened anew it begins on its first line, and that is the newest there is: what was watched since the last visit comes a moment after the page, and stands above the line that was first until then. On the way back from
    // what was opened here it is where it was. Whoever has gone somewhere already stays there, in sight.
    val before = remember { list.answers }
    var anew by rememberSaveable { mutableStateOf(true) }
    var mine by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(shown.firstOrNull()?.id, list.answers) {
        val first = shown.firstOrNull()?.let { "h/${it.id}" } ?: return@LaunchedEffect
        if (anew && (mine == null || memory?.last == mine)) {
            mine = first
            state.scrollToItem(0)
            for (n in 0 until 20) {
                withFrameNanos { }
                if (memory?.go(first) == true) break
            }
        } else memory?.last?.takeIf { it.removePrefix("h/").toLongOrNull() != null }?.let { state.keepsInSight(it.removePrefix("h")) }
        if (list.answers > before) anew = false
    }
    // The house does not say that something was watched on this very screen, so who opens the page asks.
    LaunchedEffect(list) {
        list.again()
        hub.changed.collect { if (it in setOf("history", "progress", "seen", "all")) list.again() }
    }
    // More is asked for when somebody comes near the end, and when what is here shows less than a screen.
    LaunchedEffect(list, view, shown.size) {
        snapshotFlow { (state.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0) >= state.layoutInfo.totalItemsCount - 10 }.collect { near -> if (near && !view.ends(list.items, now, say)) list.more() }
    }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32)) {
            Row(Modifier.fillMaxWidth().padding(start = space.gutterX, end = space.gutterX, top = space.gutterY), Arrangement.spacedBy(space.s24)) {
                Words("History", Modifier.weight(1f), look.type.title)
                if (s.card != null && s.phase != Phase.IDLE) SmallPicture(Modifier.size(160.dp, 90.dp))
            }
            // Under the title and the small picture, and as wide as the page: beside the picture the last button was cut off.
            Row(
                // A line of the list is as wide as the page, so nothing stands over it: Up leads to the first of them.
                Modifier.padding(start = space.gutterX, end = space.gutterX, top = space.s8, bottom = space.s8).focusProperties { onEnter = { if (requestedFocusDirection == FocusDirection.Up) memory?.go("h/kind") } }.focusGroup()
                    // With large words they are wider than the page. The ring lies around the first one, and is not to be cut.
                    .offset(x = (-5).dp).horizontalScroll(rememberScrollState()).padding(horizontal = 5.dp, vertical = 5.dp),
                Arrangement.spacedBy(space.s8), Alignment.CenterVertically, // the round one is taller than the others
            ) {
                Button(KINDS.first { it.first == kind }.second, { pick(acts, "Show", KINDS, kind) { kind = it } }, Modifier.focusName("h/kind"), icon = Icon.FILTER)
                Button(All.Banner.historyDays.kind.say(days), { pick(acts, "How far back", (All.Banner.historyDays.kind as tallylamp.core.settings.Kind.Number).offered.map { it to All.Banner.historyDays.kind.say(it) }, days) { tv.settings.choose(All.Banner.historyDays, it) } }, Modifier.focusName("h/days"), icon = Icon.CALENDAR)
                Button("Hide what's on now", { withoutNow = !withoutNow }, Modifier.focusName("h/now"), icon = if (withoutNow) Icon.CHECK else null)
                Button("Only still available", { hub.prefer { it.copy(historyPlayable = !onlyPlayable) } }, Modifier.focusName("h/playable"), icon = if (onlyPlayable) Icon.CHECK else null)
                IconButton(Icon.TRASH, "Clear", { clear(acts, list) }, Modifier.focusName("h/clear"), named = false)
            }
            val no = list.no
            when {
                // Nothing to show of what did not all come: that there is nothing is not known.
                no != null && (!list.asked || shown.isEmpty()) -> Trouble(no.say, listOf(Answer("Try again", icon = Icon.REFRESH) { list.retry() }), Modifier.padding(start = space.gutterX, top = space.s32), "The history didn't load")
                !list.asked -> {
                    Holder()
                    Waiting(modifier = Modifier.padding(start = space.s8))
                }
                // What "only still available" leaves out, the server does not send at all: an empty answer under it does not mean that nothing was watched.
                shown.isEmpty() && list.items.isEmpty() && list.renewing -> Waiting(modifier = Modifier.padding(start = space.s8))
                shown.isEmpty() && list.items.isEmpty() && !onlyPlayable -> Empty(
                    "Nothing watched yet", "Channels appear after 2 minutes of watching, movies and episodes after 30 seconds.", Modifier.padding(start = space.s8), Icon.CLOCK,
                    answer = Answer("Home", icon = Icon.HOME) { tv.open(Page.Home) },
                )
                shown.isEmpty() -> Empty(
                    "Nothing matches", if (onlyPlayable && list.items.isEmpty()) "Nothing you watched can still be played." else "Try a longer period, or show everything.",
                    Modifier.padding(start = space.s8), Icon.CLOCK,
                    answer = Answer("Show everything") {
                        kind = ""
                        withoutNow = false
                        if (onlyPlayable) hub.prefer { it.copy(historyPlayable = false) }
                        val longest = (All.Banner.historyDays.kind as tallylamp.core.settings.Kind.Number).offered.max()
                        if (days < longest) tv.settings.choose(All.Banner.historyDays, longest)
                    },
                )
                else -> LazyColumn(Modifier.fillMaxSize(), state, PaddingValues(start = space.gutterX - space.s12, end = space.gutterX, bottom = space.s48)) {
                    byDay(shown, now, say).forEachIndexed { d, day ->
                        item("day/$d") {
                            Row(Modifier.fillMaxWidth().padding(start = space.s12, end = space.s12, top = if (d == 0) 0.dp else space.s16, bottom = space.s8), Arrangement.spacedBy(space.s12), Alignment.CenterVertically) {
                                Words(day.name, style = look.type.head)
                                Words(Say.span(day.secs.toLong()), style = look.type.small, color = look.tones.ink2)
                            }
                        }
                        each(day.items, { "$d/${it.id}" }) { _, it ->
                            Line(it, begins = it === shown[0]) {
                                // The one that moves up has the ring, or the last one.
                                val at = shown.indexOf(it)
                                (shown.getOrNull(at + 1) ?: shown.getOrNull(at - 1))?.let { next -> memory?.instead("h/${next.id}") }
                                list.remove(acts, it)
                            }
                        }
                    }
                    no?.let { item("no") { ListRow("Try again", list::retry, Modifier.focusName("h/again"), it.say, icon = Icon.REFRESH) } }
                }
            }
        }
        MainRail(Page.MyList)
    }
}

@Composable
private fun Line(it: HistoryItem, begins: Boolean, takeOut: () -> Unit) {
    val acts = LocalActs.current
    val say = LocalSay.current
    val marked = LocalMarked.current
    val c = it.card
    // A channel was watched for what was on. Where that can be had again it is what OK plays, and the channel as it is now stands in the menu.
    val again = it.replay
    fun replays() = acts.tv.watch(c.copy(play = again))
    ListRow(
        if (it.then.isNotEmpty()) it.then else nameOf(c, say), { if (again != null) replays() else acts.press(c) }, Modifier.focusName("h/${it.id}", begins),
        listOf(if (it.then.isNotEmpty()) nameOf(c, say) else if (Say.byChannel(c)) say.day(c.starts, LocalNow.current) else if (c.kind == "channel" || c.kind == "episode") c.sub else "", Say.span(it.secs.toLong()), it.where, if (again != null) "available to watch again" else "").filter { w -> w.isNotEmpty() }.joinToString(", "),
        onHold = {
            acts.menu(c, listOfNotNull(if (again != null) Entry(Do.RESTART, "Watch again", it.then) to ::replays else null, Entry(Do.FORGET_ENTRY, "Remove from history") to takeOut))
        },
        end = say.clock(it.at),
        chosen = c.kind != "channel" && marked.seen(c),
        before = { Small(c) },
    )
}

/** What it was, small: a plate for a channel, else its picture. */
@Composable
private fun Small(c: Card) = Box(Modifier.width(56.dp), Alignment.Center) {
    if (c.kind == "channel" || c.kind == "event" || c.kind == "program") Plate(c.title, c.logo, c.plate, c.hue, 56.dp)
    else Box(Modifier.size(56.dp, 35.dp).clip(RoundedCornerShape(4.dp))) { Art(c.wide.ifEmpty { c.poster }, 56.dp, Modifier.fillMaxSize()) { Plate(c.title, "", "", c.hue, 56.dp) } }
}

private fun <T> pick(acts: Acts, title: String, all: List<Pair<T, String>>, now: T, choose: (T) -> Unit) = acts.tv.sheets.show("pick") {
    SideSheet(title) { ChoiceList(all.map { it.first }, now, { v -> all.first { it.first == v }.second }) { acts.tv.sheets.close("pick"); choose(it) } }
}

private fun clear(acts: Acts, list: HistoryList) = acts.tv.sheets.show("clear") {
    QuestionSheet(
        "Clear the whole history?", "It's removed from all devices, and Home will know less about what you like. Your places in movies and shows stay.",
        listOf(Answer("Cancel", primary = true) { acts.tv.sheets.close("clear") }, Answer("Clear history", icon = Icon.TRASH) { acts.tv.sheets.close("clear"); list.clear(acts) }),
    )
}
