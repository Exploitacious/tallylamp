package tallylamp.tv.titles

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.unit.dp
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.each
import tallylamp.core.browse.Board
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Of
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.wire.EventCard
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.HoldHint
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.Still
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Tabs
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.recordings.RecordMark

/** Games and other events: a board that is read from left to right, the teams somebody follows first, then what is on, then hour by hour. */
@Composable
fun EventsPage() = Browsing { TheBoard() }

private val COLUMN = 262.dp

/** After this many minutes without a key the board may be dealt anew: nobody is reading it. */
private const val QUIET = 2 * 60L

@Composable
private fun TheBoard() {
    val acts = LocalActs.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val say = LocalSay.current
    val now = LocalNow.current
    val space = look.space
    val memory = LocalFocusMemory.current
    var tab by rememberSaveable { mutableIntStateOf(Board.When.TODAY.ordinal) }
    var sport by rememberSaveable { mutableStateOf("") }
    val on = Board.When.entries[tab]
    val asked = acts.catalogue.events(on.id)
    val answer = asked.now()
    val no = asked.why()
    val s by hub.onAir()
    var head by remember { mutableStateOf<EventCard?>(null) }
    val teams = acts.catalogue.library.now()?.teams.orEmpty()

    // A game that begins would go from its hour to "On now" under somebody's thumb. The board is dealt when it is opened, when another part of it is chosen, and after nobody has pressed
    // a key for a while; until then only its tiles change.
    var touched by remember { mutableLongStateOf(0) }
    var dealt by remember(tab, sport, answer == null) { mutableLongStateOf(now) }
    var held by remember(tab, sport, answer == null) { mutableStateOf(answer) }
    LaunchedEffect(now, answer) {
        if (now - touched < QUIET) return@LaunchedEffect
        dealt = now
        held = answer
    }
    LaunchedEffect(now / 60) { if (answer != null && answer.events.any { it.begins in now - 60..now || it.ends in now - 60..now }) asked.stale() }

    fun follows(e: EventCard) = listOfNotNull(e.home, e.away).mapNotNull { marked[Of.FOLLOWED, it.key] }.let { said -> if (said.isEmpty()) e.follow else said.any { it == Marked.YES } }
    val newest = remember(answer) { answer?.events.orEmpty().associateBy { it.key } }
    val columns = remember(held, dealt, sport, tab, marked) {
        val all = held?.events.orEmpty().filter { (on == Board.When.UNDATED || it.ends == 0L || it.ends > dealt) && !it.stale && (sport.isEmpty() || it.sport.equals(sport, ignoreCase = true)) }
        Board.columns(all, on, dealt, say, { id -> held?.sports?.firstOrNull { it.id == id }?.name ?: id.replaceFirstChar { it.uppercase() } }, ::follows)
    }
    val counts = answer?.counts
    // Mostly every game has a time, and then nobody is shown a door to an empty room.
    val parts = Board.When.entries.filter { it != Board.When.UNDATED || (counts?.undated ?: 0) > 0 || on == it }
    val tabs = parts.map { w -> w.label + (counts?.let { c -> when (w) { Board.When.NOW -> c.now; Board.When.TODAY -> c.today; Board.When.WEEK -> c.week; Board.When.UNDATED -> c.undated } }?.let { "  ${Say.count(it)}" } ?: "") }

    Box(Modifier.fillMaxSize().onPreviewKeyEvent { touched = now; false }) {
        Column(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32)) {
            Row(Modifier.fillMaxWidth().padding(start = space.gutterX, end = space.gutterX, top = space.gutterY).height(HEAD), Arrangement.spacedBy(space.s24)) {
                Column(Modifier.weight(1f)) {
                    val e = head
                    Row(horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
                        Words(e?.title ?: "Events", Modifier.weight(1f, fill = false), look.type.title)
                        if (e != null) Words(listOf(Board.league(e), e.note, if (Board.isLive(e, now)) "${Say.span(now - e.begins)} in" else if (e.begins > 0) say.around(e.begins, now) else "").filter { it.isNotEmpty() }.joinToString(", "), style = look.type.label, color = look.tones.ink2)
                    }
                    Row(
                        // Up from anywhere on the board leads to the day, which is what somebody changes there; the rest stands beside it.
                        Modifier.padding(top = space.s12).focusProperties { onEnter = { if (requestedFocusDirection == FocusDirection.Up) memory?.go("when") } }.focusGroup(),
                        Arrangement.spacedBy(space.s8), Alignment.CenterVertically,
                    ) {
                        Tabs(tabs, parts.indexOf(on), { tab = parts[it].ordinal }, Modifier.offset(x = -space.s12).weight(1f, fill = false).focusName("when").onFocusChanged { if (it.hasFocus) head = null })
                        Button(answer?.sports?.firstOrNull { it.id == sport }?.name ?: "All sports", { sports(acts, answer?.sports.orEmpty().map { Triple(it.id, it.name, it.count) }, sport) { sport = it } }, Modifier.focusName("sport"), icon = Icon.FILTER)
                        Button("Teams", { teams(acts) }, Modifier.focusName("teams"), icon = if (teams.isEmpty()) Icon.STAR else Icon.STAR_ON)
                    }
                }
                if (s.card != null && s.phase != Phase.IDLE) SmallPicture(Modifier.size(160.dp, 90.dp))
            }
            val say_ = no
            when {
                answer == null && say_ != null -> Trouble(say_.say, listOf(Answer("Try again", icon = Icon.REFRESH) { asked.stale() }), Modifier.padding(start = space.gutterX, top = space.s32), "The games didn't load")
                answer == null -> {
                    Holder()
                    Waiting(modifier = Modifier.padding(start = space.s8))
                }
                columns.isEmpty() -> Nothing(on, sport.isNotEmpty(), { sport = "" }) { tab = Board.When.WEEK.ordinal }
                else -> Columns(rememberSaveable(tab, sport, saver = LazyListState.Saver) { LazyListState() }, columns) { i, c ->
                    ColumnOf(c, begins = i == 0, byTime = on == Board.When.WEEK && !c.live, now = now, follows = ::follows, newest = newest, onFocus = { head = it }) { g -> press(acts, g, columns) }
                }
            }
        }
        MainRail(Page.Events)
        HoldHint()
    }
}

/** The columns move by whole ones, and the one before that with the focus stays in sight: nobody reads half a column. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun Columns(state: LazyListState, all: List<Board.Column>, column: @Composable (Int, Board.Column) -> Unit) {
    val space = look.space
    val inside = LocalBringIntoViewSpec.current
    var at by remember { mutableIntStateOf(-1) }
    LaunchedEffect(at) { if (at >= 0) state.animateScrollToItem(maxOf(0, at - 1)) }
    CompositionLocalProvider(LocalBringIntoViewSpec provides Still) {
        LazyRow(Modifier.fillMaxSize(), state, PaddingValues(start = space.gutterX, end = COLUMN), horizontalArrangement = Arrangement.spacedBy(space.s16)) {
            each(all, { it.id }) { i, c ->
                Box(Modifier.onFocusChanged { if (it.hasFocus) at = i }) { CompositionLocalProvider(LocalBringIntoViewSpec provides inside) { column(i, c) } }
            }
        }
    }
}

private val HEAD = 100.dp

private fun press(acts: Acts, g: Board.Game, among: List<Board.Column>) {
    val all = among.flatMap { c -> c.bunches.flatMap { b -> b.games.map { it.e } } }.distinctBy { it.key }
    when {
        g.parts.isNotEmpty() -> parts(acts, g)
        Board.isLive(g.e, System.currentTimeMillis() / 1000) -> acts.playGame(g.e, all)
        else -> acts.game(g.e, all)
    }
}

/** A tournament opens to its mats. */
private fun parts(acts: Acts, g: Board.Game) = acts.tv.sheets.show("parts") {
    acts.Around {
        SideSheet(g.e.title, "${g.parts.size} events") {
            g.parts.forEachIndexed { i, e -> ListRow(e.note.ifEmpty { "Feed ${i + 1}" }, { acts.tv.sheets.close("parts"); acts.playGame(e, g.parts) }, Modifier.focusName("part/$i", begins = i == 0), onHold = { acts.game(e, g.parts) }) }
        }
    }
}

private fun sports(acts: Acts, all: List<Triple<String, String, Int>>, now: String, choose: (String) -> Unit) = acts.tv.sheets.show("sport") {
    SideSheet("Sport") {
        val list = listOf(Triple("", "All sports", all.sumOf { it.third })) + all
        for ((id, name, n) in list) ListRow(name, { acts.tv.sheets.close("sport"); choose(id) }, Modifier.focusName("sport/$id", begins = id == now), chosen = id == now, end = Say.count(n))
    }
}

/** Who they follow, with the next game of each. Following begins at a game: that is where the names of teams are. */
private fun teams(acts: Acts) = acts.tv.sheets.show("teams") {
    acts.Around {
        val marked = LocalMarked.current
        val say = LocalSay.current
        val now = LocalNow.current
        val asked = acts.catalogue.library
        val library = asked.now()
        val no = asked.why()
        val all = library?.teams.orEmpty()
        SideSheet("Your teams", if (all.isEmpty()) "" else "Press OK to follow or unfollow. Their games come first here and on Home.") {
            // Teams that could not be read are not no teams.
            if (library == null) {
                if (no == null) SheetWaiting { acts.tv.sheets.close("teams") } else Unavailable(no.say, { acts.tv.sheets.close("teams") }) { asked.stale() }
            } else if (all.isEmpty()) {
                Words("Long press OK on a game to follow one of its teams. Their games then come first, here and on Home.", Modifier.padding(space().s12), color = look.tones.ink2, lines = 4)
                ListRow("Close", { acts.tv.sheets.close("teams") }, Modifier.focusName("team/none", begins = true)) // a sheet without a place for the ring looks as if the remote had died
            }
            all.forEachIndexed { i, t ->
                val on = marked.has(Of.FOLLOWED, t.key, true)
                val next = t.next
                ListRow(
                    t.name, { acts.follow(t.key, t.name, !on, says = false) }, Modifier.focusName("team/${t.key}", begins = i == 0), if (next == null) "No upcoming game" else "${next.title}, ${Say.midway(say.around(next.on?.start ?: next.starts, now))}",
                    onHold = next?.let { { acts.tv.sheets.close("teams"); acts.menu(it) } }, icon = if (on) Icon.STAR_ON else Icon.STAR, subLines = 2,
                )
            }
        }
    }
}

@Composable
private fun space() = look.space

@Composable
private fun Nothing(on: Board.When, narrowed: Boolean, all: () -> Unit, week: () -> Unit) = when {
    narrowed -> Empty("No games in this sport", "Try all sports, or another day.", Modifier.padding(start = look.space.s8), Icon.EVENTS, answer = Answer("All sports", onPress = all))
    on == Board.When.NOW -> Empty("No games right now", "Try This week for upcoming games.", Modifier.padding(start = look.space.s8), Icon.EVENTS, answer = Answer("This week", onPress = week))
    on == Board.When.UNDATED -> Empty("Every game has a start time", "", Modifier.padding(start = look.space.s8), Icon.EVENTS, answer = Answer("This week", onPress = week))
    else -> Empty("No games yet", "Your provider adds games, mostly on the day they are played.", Modifier.padding(start = look.space.s8), Icon.EVENTS, answer = Answer("This week", onPress = week))
}

@Composable
private fun ColumnOf(
    c: Board.Column, begins: Boolean, byTime: Boolean, now: Long, follows: (EventCard) -> Boolean, newest: Map<String, EventCard>, onFocus: (EventCard) -> Unit, onPress: (Board.Game) -> Unit,
) {
    val acts = LocalActs.current
    val space = look.space
    Column(Modifier.width(COLUMN).fillMaxHeight()) {
        Row(Modifier.fillMaxWidth().height(34.dp), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
            Words(c.title, style = look.type.head)
            if (c.note.isNotEmpty()) Words(c.note, style = look.type.small, color = look.tones.ink2)
            Box(Modifier.weight(1f))
            Words(Say.count(c.count), style = look.type.small, color = look.tones.ink3)
        }
        LazyColumn(Modifier.fillMaxSize().focusGroup(), rememberLazyListState(), PaddingValues(top = 6.dp, bottom = space.s48), verticalArrangement = Arrangement.spacedBy(space.s8)) {
            c.bunches.forEachIndexed { b, bunch ->
                if (bunch.label.isNotEmpty()) item("label/$b") { Words(bunch.label, Modifier.padding(top = if (b == 0) 0.dp else space.s8), look.type.small, look.tones.ink2) }
                each(bunch.games, { "$b/${it.e.key}" }) { _, g ->
                    val e = newest[g.e.key] ?: g.e
                    GameTile(
                        g.copy(e = e), c, byTime, now, follows(e), { onPress(g.copy(e = e)) }, { if (g.parts.isEmpty()) acts.game(e, bunch.games.map { it.e }) else onPress(g) },
                        Modifier.focusName("${c.id}/${e.key}", begins = begins && b == 0 && g === bunch.games[0]).onFocusChanged { if (it.hasFocus) onFocus(e) },
                    )
                }
            }
        }
    }
}

/** One game: who plays, and only what its place on the board does not say already. What is on has the wash of its bar and the lamp. */
@Composable
private fun GameTile(g: Board.Game, c: Board.Column, byTime: Boolean, now: Long, follow: Boolean, onPress: () -> Unit, onHold: () -> Unit, modifier: Modifier) {
    val e = g.e
    val tones = look.tones
    val space = look.space
    val say = LocalSay.current
    val marked = LocalMarked.current
    val keeping = LocalTv.current.keeping
    val live = Board.isLive(e, now)
    val over = Board.isOver(e, now)
    val shape = RoundedCornerShape(space.tubeSmall)
    val state = when {
        live -> if (now - e.begins < 120) "Just started" else "${Say.span(now - e.begins)} in"
        over -> "Ended"
        e.begins == 0L || byTime -> ""
        c.at > 0 && e.begins == c.at -> ""
        c.at > 0 -> say.clock(e.begins)
        else -> say.time(e.begins, now)
    }
    val small = listOf(if (byTime || c.id == "mine") Board.league(e) else "", if (g.parts.isNotEmpty()) "${g.parts.size} events" else e.note, if (g.parts.isEmpty() && e.feeds.size > 1) "${e.feeds.size} feeds" else "").filter { it.isNotEmpty() }.joinToString(", ")
    Pressable(onPress, modifier.fillMaxWidth(), onHold, radius = space.tubeSmall, says = e.title) { focused ->
        Row(
            Modifier.fillMaxWidth().clip(shape).background(if (live) tones.bar(e.hue).wash else if (focused) tones.glass3 else tones.glass1).border(0.5.dp, tones.line, shape).padding(horizontal = space.s12, vertical = space.s8),
            Arrangement.spacedBy(space.s8), Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                val away = e.away
                val home = e.home
                if (away != null && home != null) {
                    Words(away.name, style = look.type.label, color = if (over) tones.ink3 else tones.ink1)
                    Words(home.name, style = look.type.label, color = if (over) tones.ink3 else tones.ink1)
                } else Words(e.title, style = look.type.label, color = if (over) tones.ink3 else tones.ink1, lines = 2)
                if (small.isNotEmpty()) Words(small, style = look.type.small, color = tones.ink2)
                // Under the names, and not beside them: "1 hour 23 minutes in" beside them leaves a team's name a few letters.
                if (state.isNotEmpty()) Row(horizontalArrangement = Arrangement.spacedBy(5.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (live) Lamp(LampState.ON, size = 8.dp)
                    Words(state, style = look.type.small, color = if (live) tones.ink1 else tones.ink2)
                }
            }
            Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(space.s4)) {
                Row(horizontalArrangement = Arrangement.spacedBy(space.s4)) {
                    if (follow) Drawing(Icon.STAR_ON, size = 12.dp, color = tones.ink2)
                    if (keeping.isTold(e.key)) Drawing(Icon.BELL_ON, size = 12.dp, color = tones.ink2)
                    val booked = keeping.of(e)
                    if (booked != null) RecordMark(booked, now, 12.dp) else keeping.partsOf(e).firstOrNull()?.let { RecordMark(it, now, 12.dp, part = true) }
                }
            }
        }
    }
}
