package tallylamp.tv.library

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
    val picks = ticked?.let { had -> had intersect takes.flatMap { it.cards }.map { it.id }.toSet() }
    /** Choosing is over. The buttons over the list change with that, and a ring that was on one of them goes back to the one that began it, not to whatever now stands in its place. */
    fun chosen() {
        ticked = null
        if (memory?.last?.startsWith("door/") == true) memory.instead("door/2")
    }
    BackHandler(ticked != null && !tv.sheets.any) { chosen() }
    val doors = StackRow("doors", "door/0") {
        LazyRow(
            Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() },
            contentPadding = PaddingValues(horizontal = space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(space.s8),
        ) {
            if (picks == null) {
                item { Button("History", { tv.open(Page.History()) }, Modifier.focusName("door/0", begins = true), icon = Icon.CLOCK) }
                item { Button("Recordings", { tv.open(Page.Recordings) }, Modifier.focusName("door/1"), icon = Icon.RECORD) }
                if (takes.isNotEmpty()) item { Button("Select multiple", { ticked = emptySet(); memory?.instead("${takes[0].id}/${takes[0].cards[0].id}") }, Modifier.focusName("door/2"), icon = Icon.CHECK) }
                if (rows.any { it.id in KINDS }) item { Button("Clear", { emptiesWhat(acts, rows) }, Modifier.focusName("door/3"), icon = Icon.TRASH) }
            } else {
                item { Button(if (picks.isEmpty()) "Nothing selected" else "Remove ${picks.size}", { if (picks.isNotEmpty()) takeOff(acts, rows, picks); chosen() }, Modifier.focusName("door/0", begins = true), if (picks.isEmpty()) Weight.PLAIN else Weight.PRIMARY, Icon.TRASH) }
                item { Button("Select all", { ticked = takes.flatMap { it.cards }.map { it.id }.toSet() }, Modifier.focusName("door/1")) }
                item { Button("Done", { chosen() }, Modifier.focusName("door/2")) }
            }
        }
    }
    val shelves = (if (picks == null) rows else takes).map { r ->
        StackRow(r.id, "${r.id}/${r.cards[0].id}") {
            CardRow(
                r, head, over = if (picks == null || r.id == PROTECTED) null else { c -> Tick(c.id in picks) },
                onPress = if (picks != null) { c -> if (r.id != PROTECTED) ticked = if (c.id in picks) picks - c.id else picks + c.id }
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
    Stack(Page.MyList, listOf(doors) + shelves + unread + none) { CardHead(head, WATCHLIST, if (picks == null) summary(rows) else "Press OK on the ones to remove.") }
    HoldHint()
}

private fun summary(rows: List<Row>) = rows.joinToString(", ") { r ->
    val n = r.cards.size
    when (r.id) {
        "list-films" -> Say.many(n, "movie")
        "list-shows" -> Say.many(n, "show")
        "list-channels" -> Say.many(n, "channel")
        PROGRAMS -> Say.many(n, "program")
        "list-told" -> Say.many(n, "reminder")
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

private const val PROGRAMS = "list-programs"
private const val PROTECTED = "list-kept"
private const val WATCHLIST = "Watchlist"

/** What can be emptied at once, and what the house calls it. */
private val KINDS = linkedMapOf(PROGRAMS to "programs", "list-films" to "films", "list-shows" to "shows")

/** A whole kind goes at once. The house keeps for a day what that was, so that Undo is not a race. */
private fun emptiesWhat(acts: Acts, rows: List<Row>) = acts.tv.sheets.show("empty") {
    val there = rows.filter { it.id in KINDS }
    SideSheet("Clear watchlist", "You can undo this.") {
        fun empties(kind: String, of: List<Row>, what: String) {
            acts.tv.sheets.close("empty")
            val marks = acts.catalogue.marks
            val keys = of.flatMap { r -> r.cards.map { if (r.id == PROGRAMS) it.id else it.key } }
            keys.forEach { marks.show(Of.LISTED, it, Marked.NO) }
            fun back() = keys.forEach { marks.show(Of.LISTED, it, null) }
            acts.ask({
                // The house empties a whole kind: where something has come to it since the question was put, that would take more than it said.
                when (val now = acts.hub.client.library()) {
                    is Good -> if (Saved.holdsMore(now.value, kind, keys.toSet())) Failed.Refused(409, "changed", "Your watchlist was changed meanwhile, so nothing was removed.") else acts.hub.client.emptyWatchlist(kind)
                    is Failed -> now
                }
            }, ::back) { _ ->
                acts.hub.did("watchlist")
                acts.tv.notices.show("Removed $what from your watchlist", Notices.Kind.INFO, Notices.UNDO, {
                    back()
                    acts.ask({ acts.hub.client.restoreWatchlist(kind) }) { acts.hub.did("watchlist") }
                }, about = listOf(Of.LISTED.what))
            }
        }
        there.forEachIndexed { i, r -> ListRow(r.title, { empties(KINDS.getValue(r.id), listOf(r), said(r)) }, Modifier.focusName("empty/${r.id}", begins = i == 0), end = "${r.cards.size}") }
        if (there.size > 1) ListRow("Everything", { empties("all", there, there.joinToString(", ") { said(it) }) }, Modifier.focusName("empty/all"), "Channels, reminders, and recordings stay", end = "${there.sumOf { it.cards.size }}", subLines = 2)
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
        row("list-films", "Movies", "poster", list.filter { it.kind == "film" }),
        row("list-shows", "Shows", "poster", list.filter { it.kind == "show" }),
        row("list-told", "Upcoming reminders", "event", coming),
        row("list-channels", "Favorite channels", "channel", l.favorites.filter { m.star(it.copy(fav = true)) }.map { it.copy(fav = true) }),
        row(PROTECTED, "Protected recordings", "wide", l.recordings.filter { it.keep && it.state in setOf("done", "partial") }.map { it.card }),
    )
}

/**
 * They leave the page at once. When the house has taken them off, that is said, with Undo: the house gives each back where it was, which putting it on again would not. What it would not take off is back, alone.
 */
private fun takeOff(acts: Acts, rows: List<Row>, ids: Set<String>) {
    val marks = acts.catalogue.marks
    val client = acts.hub.client
    val gone = rows.flatMap { r -> r.cards.filter { it.id in ids }.map { r.id to it } }
    // A recording is not taken off a list by this: it stays or goes on the page of recordings.
    val all = gone.mapNotNull { (row, c) ->
        when (row) {
            PROGRAMS -> Triple(Of.LISTED, c.id, suspend { client.unwatchUndoable(c.id) })
            "list-films", "list-shows" -> Triple(Of.LISTED, c.key, suspend { client.unwatchUndoable(c.key) })
            "list-channels" -> Triple(Of.STAR, c.key, suspend { client.unfavoriteUndoable(c.key) })
            else -> null
        }
    }
    val told = gone.filter { (row, _) -> row == "list-told" }.map { (_, c) -> c.id }
    if (all.isEmpty() && told.isEmpty()) return // nothing went: nothing is said to have
    all.forEach { (of, key, _) -> marks.show(of, key, Marked.NO) }
    acts.tv.scope.launch {
        val answers = all.map { (of, key, send) -> Triple(of, key, send()) }
        val refused = answers.filter { it.third is Failed }
        refused.forEach { marks.show(it.first, it.second, null) }
        val (canceled, not) = acts.tv.keeping.cancels(told)
        val taken = answers.mapNotNull { (of, key, a) -> (a as? Good)?.let { Triple(of, key, it.value.undo) } }
        fun changed() = listOf(Of.LISTED, Of.STAR).filter { of -> taken.any { it.first == of } }.forEach { acts.hub.did(it.what) }
        changed()
        (refused.firstOrNull()?.third as? Failed ?: not)?.let { acts.tv.notices.say(it.say, Notices.Kind.WARN) }
        val many = taken.size + canceled.size
        if (many == 0) return@launch
        val what = gone.singleOrNull()?.second?.title?.ifEmpty { null } ?: Say.count(many)
        acts.tv.notices.show("Removed $what from your watchlist", Notices.Kind.INFO, Notices.UNDO, {
            acts.tv.keeping.restores(canceled)
            for ((of, key, press) in taken) if (press.isNotEmpty()) acts.ask({ client.undo(press) }) {
                marks.show(of, key, null)
                acts.hub.did(of.what)
            }
        }, about = taken.flatMap { (of, key, _) -> about(of, key) } + canceled.map { "$REMINDERS/${it.key}" })
    }
}
