package tallylamp.tv.recordings

import tallylamp.tv.kit.ListRow
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.ChoiceList
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.foundation.focusGroup
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import tallylamp.tv.kit.each
import tallylamp.core.keep.Kept
import tallylamp.core.keep.Show
import tallylamp.core.keep.ends
import tallylamp.core.keep.isAhead
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.IconButton
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Tabs
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.keepsInSight
import tallylamp.tv.look.look

private enum class Part(val label: String) { ALL("All"), COMING("Upcoming"), SHOWS("Series"), SINGLE("One-time"), MISSED("Missed") }

/** How many of what is to come stand on the first part; the rest is one step to the side. */
private const val FEW = 4

/** Something in the list that has focus, for the words at the right. */
internal sealed interface Looked {
    data class At(val r: Recording) : Looked
    data class Of(val s: Show) : Looked
}

/**
 * Recordings: what runs, what is to come and what stands in its way, shows with their rule, single ones, and what was missed with the reason. At the right the running picture, and under it all there is
 * to say about the one in focus.
 */
@Composable
fun RecordingsPage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val keeping = tv.keeping
    val playing = hub.onAir().value.let { it.card != null && it.phase != Phase.IDLE }
    LaunchedEffect(hub) { keeping.follow(hub) }
    // Before the rules are known a show would be said not to be recorded any more, and the page to have nothing: both wait for them, or for why they did not come.
    val kept = keeping.kept()?.takeIf { keeping.ruled || keeping.noSeries != null }
    // By its name and not by its place: the parts that have nothing are left out, so a place is another part as soon as one empties or fills.
    var part by rememberSaveable { mutableStateOf(Part.ALL) }
    // Each as it was when it was ticked: that version is what "Delete" takes, and one that was changed since is refused.
    var ticked by remember { mutableStateOf<Map<Long, Recording>?>(null) }
    val parts = Part.entries.filter { it == Part.ALL || kept != null && it.has(kept) }
    val at = if (part in parts) part else Part.ALL
    // What the words at the right are about is in the list of this part: another part begins without them.
    var looked by remember(at) { mutableStateOf<Looked?>(null) }
    // What it showed is gone: it does not jump back there when such a thing comes again.
    if (kept != null && part !in parts) SideEffect { part = Part.ALL }

    val first = kept?.let { k -> if (k.isEmpty) if (keeping.noSeries != null) "series/again" else "empty" else (k.running + k.coming).firstOrNull()?.let { "r/${it.id}" } ?: k.shows.firstOrNull()?.let { "s/${it.id}" } ?: "r/${(k.single + k.missed).first().id}" }
    val begins = remember { first } // null while the house has not said anything yet
    if (begins == null) BeginsAt(first)
    BackHandler(ticked != null && !tv.sheets.any) { ticked = null }
    val rows = RowsOf(
        onLook = { looked = it },
        ticked = ticked?.keys,
        onTick = { r -> ticked = ticked.orEmpty().let { if (r.id in it) it - r.id else it + (r.id to r) } },
        onSeveral = { r -> ticked = mapOf(r.id to r) },
        begins = begins,
        onAway = { looked = null },
    )
    // What is said at the right ends with "OK to ...", which is not so of a button, a tab or the menu.
    val away = Modifier.onFocusChanged { if (it.hasFocus) rows.onAway() }
    // The button under the first few goes away with the press: the ring goes to the first of all that is to come.
    var goesTo by remember { mutableStateOf<String?>(null) }
    val memory = LocalFocusMemory.current
    LaunchedEffect(goesTo) {
        val to = goesTo ?: return@LaunchedEffect
        for (n in 0 until 24) {
            withFrameNanos { }
            if (memory?.go(to) == true) break
        }
        goesTo = null
    }
    Box(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxSize().padding(start = look.space.rail + look.space.gutterX - look.space.s32 + look.space.s12, end = look.space.gutterX), Arrangement.spacedBy(look.space.s24)) {
            Column(Modifier.weight(1f).fillMaxHeight()) {
                Head("Recordings", room(kept, keeping)) {
                    if (kept != null && kept.shows.size + kept.single.size > 1) IconButton(Icon.SORT, "Sort: ${tv.settings.state.collectAsState().value[All.Recordings.order].label}", { sorts(tv) }, away.focusName("do/order"), named = false)
                }
                // A line of their own: beside the name of the page the second one was cut at its edge. With large words and margins it takes a second one.
                if (keeping.grown) FlowRow(away.padding(start = look.space.s12, bottom = look.space.s8), Arrangement.spacedBy(look.space.s12), Arrangement.spacedBy(look.space.s8)) {
                    Button("Record a series", { keeping.show() }, Modifier.focusName("do/show", begins = begins == null), icon = Icon.LOOP)
                    Button("Schedule a recording", { keeping.ownTime() }, Modifier.focusName("do/own"), icon = Icon.CLOCK)
                }
                // Without them a series would stand there without its rule, or not at all.
                if (kept != null) keeping.noSeries?.let { no -> ListRow("Series didn't load", { hub.did("recordings") }, Modifier.focusName("series/again"), no.say, end = "Try again") }
                if (kept != null) Stale(keeping, away)
                when {
                    kept == null -> keeping.trouble?.let { no -> Trouble(no.say, listOf(Answer("Try again", icon = Icon.REFRESH) { hub.did("recordings") }), Modifier.padding(look.space.s24)) } ?: Waiting("Loading recordings")
                    // With the rules unread it is not known that there is nothing: the line above says why, and asks again.
                    kept.isEmpty && keeping.noSeries != null -> Unit
                    kept.isEmpty -> Empty(
                        "No recordings",
                        if (keeping.grown) "To record one program, long press OK on it in the guide and choose Record. To record a series or a set time, use the buttons above."
                        else "Recordings you can watch appear here. Only adults can record.",
                        icon = Icon.RECORD,
                        answer = Answer("Open the guide", icon = Icon.GUIDE) { tv.open(Page.Guide) },
                    )
                    else -> {
                        // With one part beside "All" they say the same, unless that part was opened from the button under the first few: then these lead back.
                        if (parts.size > 2 || at != Part.ALL || kept.coming.size > FEW) Tabs(parts.map { it.label }, parts.indexOf(at), { part = parts[it] }, away.padding(bottom = look.space.s4))
                        Listed(at, kept, rows, Modifier.weight(1f)) {
                            goesTo = "r/${kept.coming.first().id}"
                            part = Part.COMING
                        }
                    }
                }
            }
            Column(Modifier.width(SIDE).fillMaxHeight().padding(top = look.space.gutterY), Arrangement.spacedBy(look.space.s16)) {
                if (playing) SmallPicture(Modifier.size(SIDE, SIDE * 9 / 16))
                val several = ticked
                if (several != null) Several(several, kept) { ticked = null } else looked?.asIn(kept)?.let { Told(it) }
            }
        }
        Box(away) { MainRail(Page.Recordings) }
    }
}

/** A later read that did not come: what is on the page may be old, which it says, with the way to ask again. */
@Composable
internal fun Stale(keeping: Keeping, modifier: Modifier = Modifier) {
    val hub = LocalHub.current
    keeping.trouble?.let { no -> ListRow("Recordings didn't refresh", { hub.did("recordings") }, modifier.focusName("recordings/again"), no.say, end = "Try again") }
}

/** In which order shows and single ones stand. It is the setting, so it stays. */
private fun sorts(tv: tallylamp.tv.box.Tv) = tv.sheets.show("order") {
    val now = tv.settings.state.collectAsState().value[All.Recordings.order]
    SideSheet("Sort recordings") {
        ChoiceList(tallylamp.core.settings.RecordingOrder.entries, now, { it.label }) { tv.sheets.close("order"); tv.settings.choose(All.Recordings.order, it) }
    }
}

internal val SIDE = 248.dp

private fun Part.has(k: Kept) = when (this) {
    Part.ALL -> true
    Part.COMING -> k.coming.isNotEmpty()
    Part.SHOWS -> k.shows.isNotEmpty()
    Part.SINGLE -> k.single.isNotEmpty()
    Part.MISSED -> k.missed.isNotEmpty()
}

private fun room(k: Kept?, keeping: Keeping): String = listOfNotNull(
    k?.bytes?.takeIf { it > 0 }?.let { "${Say.size(it)} used" }, keeping.free?.let { "${Say.size(it)} free" },
).joinToString(", ")

/** As the page has it now: what was taken away a moment ago has nothing more to say, and one that was locked since only that. */
internal fun Looked.asIn(k: Kept?): Looked? = if (k == null) null else when (this) {
    is Looked.At -> (k.running + k.coming + k.single + k.missed + k.shows.flatMap { it.episodes }).firstOrNull { it.id == r.id }?.let(Looked::At)
    is Looked.Of -> k.show(s.id)?.let(Looked::Of)
}

/** The name of a page and what can be done on it, in one line. */
@Composable
internal fun Head(title: String, sub: String, buttons: @Composable () -> Unit) = Row(
    Modifier.fillMaxWidth().padding(top = look.space.gutterY, bottom = look.space.s8), Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
) {
    Column(Modifier.weight(1f).padding(start = look.space.s12)) {
        Words(title, style = look.type.title)
        if (sub.isNotEmpty()) Words(sub, style = look.type.small, color = look.tones.ink2, lines = 2)
    }
    buttons()
}

/** What the rows of a list tell the page. */
internal class RowsOf(val onLook: (Looked) -> Unit, val ticked: Set<Long>? = null, val onTick: (Recording) -> Unit = {}, val onSeveral: ((Recording) -> Unit)? = null, /** On the page of a show its name says nothing new. */ val own: Boolean = false, /** The page begins there. */ val begins: String? = null, /** The ring is on a line that is no recording. */ val onAway: () -> Unit = {})

@Composable
private fun Listed(part: Part, k: Kept, rows: RowsOf, modifier: Modifier, onAll: () -> Unit) {
    val state = rememberLazyListState()
    val keys = (k.running + k.coming).map { "r/${it.id}" } + k.shows.map { "s/${it.id}" } + (k.single + k.missed).map { "r/${it.id}" }
    KeepsPlace(keys, state)
    // A list holds on to its first line in sight, so what comes in above it pushes the first rows under the tabs. While the ring is not among its rows, it begins at its top.
    var held by remember { mutableStateOf(false) }
    val memory = LocalFocusMemory.current
    LaunchedEffect(part, keys) { if (!held && memory?.last !in keys) state.scrollToItem(0) }
    LazyColumn(modifier.fillMaxWidth().onFocusChanged { held = it.hasFocus }, state, contentPadding = PaddingValues(bottom = look.space.gutterY)) {
        fun head(name: String) = item("h/$name") { Heading(name) }
        when (part) {
            Part.ALL -> {
                running(k, rows)
                if (k.coming.isNotEmpty()) {
                    head("Upcoming")
                    recordings(k.coming.take(FEW), rows)
                    if (k.coming.size > FEW) item("more") { Button("Show all ${k.coming.size} upcoming", onAll, Modifier.onFocusChanged { if (it.hasFocus) rows.onAway() }.padding(start = look.space.s12, top = look.space.s4).focusName("more"), Weight.QUIET, Icon.RIGHT) }
                }
                if (k.shows.isNotEmpty()) {
                    head("By series")
                    each(k.shows, { "s/${it.id}" }) { _, it -> ShowRow(it, rows) }
                }
                if (k.single.isNotEmpty()) {
                    head("One-time recordings")
                    recordings(k.single, rows)
                }
                if (k.missed.isNotEmpty()) {
                    head("Missed")
                    recordings(k.missed, rows)
                }
            }
            // What is being recorded stays where it was: who asked for all that is to come has not asked for it to go.
            Part.COMING -> {
                running(k, rows)
                if (k.running.isNotEmpty() && k.coming.isNotEmpty()) head("Upcoming")
                recordings(k.coming, rows)
            }
            Part.SHOWS -> each(k.shows, { "s/${it.id}" }) { _, it -> ShowRow(it, rows) }
            Part.SINGLE -> recordings(k.single, rows)
            Part.MISSED -> recordings(k.missed, rows)
        }
    }
}

internal fun LazyListScope.recordings(list: List<Recording>, rows: RowsOf) = each(list, { "r/${it.id}" }) { _, it -> RecordingRow(it, rows) }

private fun LazyListScope.running(k: Kept, rows: RowsOf) {
    if (k.running.isEmpty()) return
    item("h/Recording now") { Heading("Recording now") }
    each(k.running, { "on/${it.id}" }) { _, it -> RunningRow(it, rows) }
}

@Composable
internal fun Heading(name: String) = Words(name, Modifier.padding(start = look.space.s12, top = look.space.s16, bottom = look.space.s4), look.type.head, look.tones.ink2)

/** Where a page begins that has to ask the house first: there as soon as it is known, once, and not when somebody comes back to the page. Whoever has gone somewhere meanwhile stays there. */
@Composable
internal fun BeginsAt(name: String?) {
    val memory = LocalFocusMemory.current ?: return
    var begun by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(name != null) {
        if (name == null || begun) return@LaunchedEffect
        begun = true
        for (n in 0 until 40) {
            androidx.compose.runtime.withFrameNanos { }
            if (memory.last?.startsWith("do/") == false && !memory.last.orEmpty().startsWith("rail/")) return@LaunchedEffect
            if (memory.go(name)) return@LaunchedEffect
        }
    }
}

/** When what had focus is gone, the one that moved into its place has it, and not whatever stands first on the page. [keys] in the order of the list. */
@Composable
internal fun KeepsPlace(keys: List<String>, state: androidx.compose.foundation.lazy.LazyListState? = null) {
    val memory = LocalFocusMemory.current ?: return
    val were = remember { mutableListOf<String>() }
    val since = remember { System.currentTimeMillis() }
    // Seen while the list is drawn anew, before Compose gives the focus to whatever comes first.
    val lost = remember(keys) {
        val last = memory.last
        val i = were.indexOf(last)
        // The page has just been opened with what was there last time, and before anything had focus the house knew better: nobody has gone anywhere yet.
        val fresh = System.currentTimeMillis() - since < 2500 && (last == null || last.startsWith("rail/"))
        if (last in keys || keys.isEmpty() || i < 0 && !(fresh && were.isNotEmpty())) null
        else if (i < 0) keys.first()
        else were.drop(i + 1).firstOrNull { it in keys } ?: were.take(i).lastOrNull { it in keys } ?: keys.first()
    }
    LaunchedEffect(keys) {
        were.clear()
        were += keys
        if (lost == null) {
            memory.last?.takeIf { it in keys }?.let { state?.keepsInSight(it.substring(it.indexOf('/'))) }
            return@LaunchedEffect
        }
        // Twice: what had the focus may only now be taken off, and then Android gives it to whatever stands first.
        for (n in 0 until 24) {
            if (n % 8 == 0 && n > 0 && memory.last == lost) break
            memory.go(lost)
            androidx.compose.runtime.withFrameNanos { }
        }
    }
}

/** What is known about the one in focus, whole: its row has room for a line. */
@Composable
internal fun Told(at: Looked) {
    val tv = LocalTv.current
    val says = tv.keeping.says
    val now = LocalNow.current
    when (at) {
        is Looked.At -> {
            val r = at.r
            Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
                Words(r.card.title, style = look.type.head, lines = 3)
                Words(listOf(if (Say.byChannel(r.card)) "" else r.channelName, "${Say.midway(says.day(r.start, now))} ${says.times(r.start, if (r.state == "recording") r.ends else r.stop)}").filter { it.isNotEmpty() }.joinToString(", ").replaceFirstChar { it.uppercase() }, style = look.type.small, color = look.tones.ink2, lines = 3)
                val episode = listOf(tallylamp.core.keep.episodeOf(r), r.code).filter { it.isNotEmpty() }.joinToString(", ")
                if (episode.isNotEmpty()) Words(episode, style = look.type.label, lines = 2)
                for (say in listOf(r.clash, r.note, r.plan, r.goes).filter { it.isNotBlank() }.map(Say::sentence).distinct()) Words(say, style = look.type.small, color = look.tones.ink2, lines = 5)
                if (r.about.isNotEmpty()) Words(r.about, style = look.type.small, lines = 6)
                val hint = hintOf(r, tv.keeping.grown)
                if (hint.isNotEmpty()) Words(hint, Modifier.padding(top = look.space.s4), look.type.small, look.tones.ink3, lines = 2)
            }
        }
        is Looked.Of -> Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
            Words(at.s.title, style = look.type.head, lines = 3)
            Words(ruleOf(at.s), style = look.type.small, color = look.tones.ink2, lines = 6)
            Words("OK to open. Long press OK for options.", Modifier.padding(top = look.space.s4), look.type.small, look.tones.ink3, lines = 2)
        }
    }
}

/** The rule without the name, which stands above it. */
internal fun ruleOf(s: Show): String = s.series?.say?.removePrefix("${s.series!!.title}, ")?.replaceFirstChar { it.uppercase() } ?: if (s.unsure) "On ${s.channel}." else "On ${s.channel}. New episodes are not recorded."

private fun hintOf(r: Recording, grown: Boolean) = when {
    r.card.lock == LockShut -> "OK asks for the PIN."
    r.state == "recording" && r.since > 0 -> "OK to watch from the beginning. Long press OK for options."
    r.state == "recording" -> "OK to watch the channel. Long press OK for options."
    (r.isAhead || r.state == "missed") && !grown -> ""
    r.isAhead -> "OK to change or cancel."
    r.state == "missed" -> "OK for other airings."
    else -> "OK to play. Long press OK for more."
}

/** Several at once, instead of the words about one. */
@Composable
private fun Several(ticked: Map<Long, Recording>, k: Kept?, done: () -> Unit) {
    val tv = LocalTv.current
    val memory = LocalFocusMemory.current
    val all = k?.let { it.coming + it.shows.flatMap { s -> s.episodes } + it.single + it.missed }.orEmpty().filter { it.id in ticked }
    // Coming from the list the ring goes to the first button, wherever it stands: with no picture above them both are near the top.
    val first = remember { FocusRequester() }
    Column(Modifier.focusRestorer(first).focusGroup(), Arrangement.spacedBy(look.space.s12)) {
        Words("${all.size} selected", style = look.type.head)
        Words(all.sumOf { it.bytes }.let { if (it > 0) Say.size(it) else "Press OK to select or clear." }, style = look.type.small, color = look.tones.ink2)
        Button(
            "Delete ${all.size}", {
                // This button goes with them, and focus back to the list, to the first one that stays.
                k?.let { (it.running + it.coming + it.single + it.missed).firstOrNull { r -> r.id !in ticked } }?.let { memory?.instead("r/${it.id}") }
                done()
                if (all.isNotEmpty()) tv.keeping.remove(all.map { ticked.getValue(it.id) })
            },
            Modifier.focusRequester(first).focusName("several/delete"), Weight.PLAIN, Icon.TRASH, wide = true,
        )
        Button("Cancel", done, Modifier.focusName("several/done"), Weight.QUIET, wide = true)
    }
}
