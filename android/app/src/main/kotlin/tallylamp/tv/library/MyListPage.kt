package tallylamp.tv.library

import androidx.compose.runtime.withFrameNanos
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.foundation.layout.Row as Line
import androidx.compose.foundation.layout.Column
import tallylamp.tv.kit.Words
import tallylamp.tv.cards.nameOf
import tallylamp.core.wire.WatchlistRemoved
import tallylamp.core.browse.Taking
import kotlinx.coroutines.launch
import tallylamp.core.house.Good
import tallylamp.core.house.Failed
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Of
import tallylamp.core.browse.Saved
import tallylamp.core.browse.id
import tallylamp.core.pages.Page
import tallylamp.core.wire.Card
import tallylamp.core.wire.Library
import tallylamp.core.wire.Reminder
import tallylamp.core.wire.Row
import tallylamp.core.words.Say
import tallylamp.tv.cards.about
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Blank
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.CardHead
import tallylamp.tv.cards.CardRow
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.HoldHint
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.Stack
import tallylamp.tv.cards.StackRow
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.recordings.REMINDERS

/** What somebody keeps: films, shows, channels, what they want to be reminded of, and recordings that stay. The history by day is one press away. */
@Composable
fun MyListPage() = Browsing { TheList() }

@Composable
private fun TheList() {
    val acts = LocalActs.current
    val tv = LocalTv.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val now = LocalNow.current
    val space = look.space
    val asked = acts.catalogue.library
    val library = asked.now()
    val no = asked.why()
    val lineup by hub.lineup.collectAsState()
    val head = remember { Head() }
    val memory = LocalFocusMemory.current

    /** Null: OK opens. Else what is ticked, and OK ticks. */
    var ticked by remember { mutableStateOf<Set<String>?>(null) }

    if (library == null) {
        return Blank(Page.MyList, WATCHLIST) {
            val say = no
            if (say != null) Trouble(say.say, listOf(Answer("Try again", icon = Icon.REFRESH) { asked.stale() }), title = "Your watchlist didn't load")
            else {
                Holder()
                Waiting()
            }
        }
    }
    val say = LocalSay.current
    val saved = library.programs.filter { marked.has(Of.LISTED, it.key, true) }.let(Saved::ordered)
    val rows = rowsOf(library, saved.map { p -> Saved.card(p, say, now).let { c -> lineup?.get(c.key)?.let { on -> c.copy(sub = on.title, logo = on.logo, plate = on.plate, hue = c.hue.ifEmpty { on.hue }) } ?: c } }, tv.keeping.told, marked, now) { key -> lineup?.get(key) }
    // A protected recording is not taken off a list: it stays or goes on the page of recordings, so it is not among what can be chosen.
    val takes = rows.filter { it.id != PROTECTED }
    val every = takes.flatMap { r -> r.cards.map { Taking.pick(r.id, it) } }
    val picks = ticked?.let { had -> had intersect every.toSet() }
    // The row of buttons over the list comes back a frame after the one over the page has gone.
    var goesTo by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(goesTo) {
        val to = goesTo ?: return@LaunchedEffect
        for (n in 0 until 24) {
            withFrameNanos { }
            if (memory?.go(to) == true) break
        }
        goesTo = null
    }
    /** Choosing is over. The buttons change with that, and a ring that was on one of them goes back to the one that began it, not to whatever now stands in its place. */
    fun chosen() {
        ticked = null
        if (memory?.last?.startsWith("door/") == true) goesTo = "door/2"
    }
    BackHandler(ticked != null && !tv.sheets.any) { chosen() }
    val doors = StackRow("doors", "door/0") {
        LazyRow(
            Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() },
            contentPadding = PaddingValues(horizontal = space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(space.s8),
        ) {
            item { Button("History", { tv.open(Page.History()) }, Modifier.focusName("door/0", begins = true), icon = Icon.CLOCK) }
            item { Button("Recordings", { tv.open(Page.Recordings) }, Modifier.focusName("door/1"), icon = Icon.RECORD) }
            if (takes.isNotEmpty()) item { Button("Select multiple", { ticked = emptySet(); memory?.instead("${takes[0].id}/${takes[0].cards[0].id}") }, Modifier.focusName("door/2"), icon = Icon.CHECK) }
            if (rows.any { it.id in KINDS }) item { Button("Clear", { emptiesWhat(acts, rows) }, Modifier.focusName("door/3"), icon = Icon.TRASH) }
        }
    }
    // While somebody ticks, the buttons and the number stand over the page: the rows go by under them, and neither leaves the screen.
    val choosing = @Composable { some: Set<String> ->
        Column(verticalArrangement = Arrangement.spacedBy(space.s4)) {
            Line(Modifier.focusRestorer().focusGroup(), Arrangement.spacedBy(space.s8)) {
                Button(if (some.isEmpty()) "Nothing selected" else "Remove ${some.size}", { if (some.isNotEmpty()) takeOff(acts, rows, some); chosen() }, Modifier.focusName("door/0"), if (some.isEmpty()) Weight.PLAIN else Weight.PRIMARY, Icon.TRASH)
                Button("Select all", { ticked = every.toSet() }, Modifier.focusName("door/1"))
                Button("Done", { chosen() }, Modifier.focusName("door/2"))
            }
            Words(if (some.isEmpty()) "Press OK on the ones to remove." else "${some.size} selected", style = look.type.head)
            head.card?.let { Words(nameOf(it, say), style = look.type.small, color = look.tones.ink2) }
        }
    }
    val shelves = (if (picks == null) rows else takes).map { r ->
        StackRow(r.id, "${r.id}/${r.cards[0].id}") {
            CardRow(
                r, head, over = if (picks == null || r.id == PROTECTED) null else { c -> Tick(Taking.pick(r.id, c) in picks) },
                onPress = if (picks != null) { c -> Taking.pick(r.id, c).let { ticked = if (it in picks) picks - it else picks + it } }
                // One that was recorded, or that the archive has, plays from its beginning; one that is still to come, or is gone, says what can be done.
                else if (r.id == PROGRAMS) { c -> saved.firstOrNull { it.key == c.id && Saved.plays(it) }?.let { tv.watch(it.card) } ?: acts.menu(c) } else null,
            )
        }
    }
    // The reminders are a read of their own: while they are not here it is not known that there are none.
    val unread = if (tv.keeping.toldRead) emptyList() else listOf(StackRow("unread", "unread/again") {
        tv.keeping.noTold?.let { ListRow("Reminders didn't load", { hub.did("reminders") }, Modifier.padding(horizontal = space.gutterX - space.s12).focusName("unread/again"), it.say, end = "Try again") } ?: Waiting("Loading reminders")
    })
    val none = if (rows.isEmpty() && tv.keeping.toldRead) listOf(StackRow("none", "empty") {
        // Its button is no card: the head names the page again, and not what was taken off last.
        Empty("Your watchlist is empty", "Long press OK on a movie, show, program, or channel to save it here on all your devices.", Modifier.padding(start = space.s8).onFocusChanged { if (it.hasFocus) head.rests() }, icon = Icon.LIBRARY, answer = Answer("Movies", icon = Icon.MOVIES) { tv.open(Page.Movies) })
    }) else emptyList()
    Stack(Page.MyList, listOfNotNull(doors.takeIf { picks == null }) + shelves + unread + none) { if (picks == null) CardHead(head, WATCHLIST, summary(rows)) else choosing(picks) }
    HoldHint()
}

private fun summary(rows: List<Row>) = rows.joinToString(", ") { r ->
    val n = r.cards.size
    when (r.id) {
        Taking.FILMS -> Say.many(n, "movie")
        Taking.SHOWS -> Say.many(n, "show")
        Taking.CHANNELS -> Say.many(n, "channel")
        PROGRAMS -> Say.many(n, "program")
        Taking.REMINDERS -> Say.many(n, "reminder")
        else -> Say.many(n, "recording")
    }
}

/** A tick over a tile, for choosing several. */
@Composable
private fun Tick(on: Boolean) {
    val tones = look.tones
    Box(Modifier.padding(look.space.s8).size(26.dp).background(if (on) tones.focus else tones.over, CircleShape).border(1.5.dp, if (on) tones.focus else tones.overInk2, CircleShape), Alignment.Center) {
        if (on) Drawing(Icon.CHECK, size = 15.dp, color = tones.onFocus)
    }
}

private const val PROGRAMS = Taking.PROGRAMS
private const val PROTECTED = "list-kept"
private const val WATCHLIST = "Watchlist"

/** What can be emptied at once. */
private val KINDS = listOf(PROGRAMS, Taking.FILMS, Taking.SHOWS)

/** What the sheet counts as it opens is what goes: what has been added since stays, and Undo brings back this removal and no other. */
private fun emptiesWhat(acts: Acts, rows: List<Row>) = acts.tv.sheets.show("empty") {
    val there = remember { rows.filter { it.id in KINDS } }
    SideSheet("Clear watchlist", "You can undo this.") {
        fun empties(of: List<Row>) {
            acts.tv.sheets.close("empty")
            takeOff(acts, of, of.flatMap { r -> r.cards.map { Taking.pick(r.id, it) } }.toSet(), said = of.joinToString(", ") { said(it) })
        }
        there.forEachIndexed { i, r -> ListRow(r.title, { empties(listOf(r)) }, Modifier.focusName("empty/${r.id}", begins = i == 0), end = "${r.cards.size}") }
        if (there.size > 1) ListRow("Everything", { empties(there) }, Modifier.focusName("empty/all"), "Channels, reminders, and recordings stay", end = "${there.sumOf { it.cards.size }}", subLines = 2)
    }
}

private fun said(r: Row) = summary(listOf(r))

private fun rowsOf(l: Library, programs: List<Card>, told: List<Reminder>, m: Marked, now: Long, channel: (String) -> Card?): List<Row> {
    fun row(id: String, title: String, shape: String, cards: List<Card>) = if (cards.isEmpty()) null else Row(id, title, shape, cards)
    val list = l.watchlist.filter(m::listed)
    val coming = told.filter { it.start > now - 600 }.map { r ->
        // The key of a program is "<channel>@<start>", that of a game is the game's.
        val on = channel(r.channel)
        if (r.key.startsWith("e:")) Card(r.key, "event", r.title, starts = r.start) else Card(r.channel, "program", r.title, sub = on?.title.orEmpty(), hue = on?.hue ?: "general", logo = on?.logo.orEmpty(), plate = on?.plate.orEmpty(), starts = r.start)
    }
    return listOfNotNull(
        row(PROGRAMS, "Saved programs", "event", programs),
        row(Taking.FILMS, "Movies", "poster", list.filter { it.kind == "film" }),
        row(Taking.SHOWS, "Shows", "poster", list.filter { it.kind == "show" }),
        row(Taking.REMINDERS, "Upcoming reminders", "event", coming),
        row(Taking.CHANNELS, "Favorite channels", "channel", l.favorites.filter { m.star(it.copy(fav = true)) }.map { it.copy(fav = true) }),
        row(PROTECTED, "Protected recordings", "wide", l.recordings.filter { it.keep && it.state in setOf("done", "partial") }.map { it.card }),
    )
}

/**
 * They leave the page at once. The watchlist and the reminders go in one request, favorite channels by their own; one sentence says how many went, also when some did not, and one Undo brings back exactly
 * those. [said]: what the sentence names instead of the number, where all of them went.
 */
private fun takeOff(acts: Acts, rows: List<Row>, picks: Set<String>, said: String? = null) {
    val marks = acts.catalogue.marks
    val client = acts.hub.client
    val (listed, stars) = Taking.of(rows, picks)
    val kept = listed.titles + listed.programs
    if (kept.isEmpty() && listed.reminders.isEmpty() && stars.isEmpty()) return // nothing went: nothing is said to have
    val one = said ?: rows.flatMap { r -> r.cards.filter { Taking.pick(r.id, it) in picks } }.singleOrNull()?.title?.ifEmpty { null }
    kept.forEach { marks.show(Of.LISTED, it, Marked.NO) }
    stars.forEach { marks.show(Of.STAR, it, Marked.NO) }
    val told = acts.tv.keeping.drops(listed.reminders)
    fun back(listedToo: Boolean) {
        if (listedToo) kept.forEach { marks.show(Of.LISTED, it, null) }
        stars.forEach { marks.show(Of.STAR, it, null) }
    }
    fun changed() = listOf("watchlist", REMINDERS, Of.STAR.what).forEach(acts.hub::did)
    acts.tv.scope.launch {
        var no: Failed? = null
        var stayed = 0
        var removed: WatchlistRemoved? = null
        val presses = ArrayList<Pair<String, String>>()
        // One question after the other: whoever is chosen next waits for the last of them.
        client.inOneGo {
            if (kept.isNotEmpty() || listed.reminders.isNotEmpty()) when (val a = client.removeListed(listed)) {
                is Good -> removed = a.value
                is Failed -> {
                    no = a
                    stayed = kept.size + listed.reminders.size
                    kept.forEach { marks.show(Of.LISTED, it, null) }
                    told()
                }
            }
            for (key in stars) when (val a = client.unfavoriteUndoable(key)) {
                is Good -> presses += key to a.value.undo
                is Failed -> {
                    no = no ?: a
                    stayed++
                    marks.show(Of.STAR, key, null)
                }
            }
        }
        changed()
        val went = presses.size + (removed?.let { it.titles + it.programs + it.reminders } ?: 0)
        val words = Taking.said(went, picks.size, one, stayed, no?.say.orEmpty())
        if (went == 0) return@launch acts.tv.notices.say(no?.say ?: words, if (no == null) Notices.Kind.INFO else Notices.Kind.WARN)
        val undo = listOfNotNull(removed?.undo?.ifEmpty { null }) + presses.map { it.second }.filter { it.isNotEmpty() }
        acts.tv.notices.show(
            words, if (no == null) Notices.Kind.INFO else Notices.Kind.WARN, if (undo.isEmpty()) null else Notices.UNDO, {
                acts.tv.scope.launch {
                    val refused = undo.mapNotNull { client.undo(it) as? Failed }.firstOrNull()
                    back(listedToo = true)
                    changed()
                    refused?.let { acts.tv.notices.say(it.say, Notices.Kind.WARN) }
                }
            },
            about = kept.map { "watchlist/$it" } + presses.map { "${Of.STAR.what}/${it.first}" } + listed.reminders.map { "$REMINDERS/$it" },
        )
    }
}
