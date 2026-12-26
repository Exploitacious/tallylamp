package tallylamp.tv.library

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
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
import tallylamp.core.browse.Say
import tallylamp.core.browse.id
import tallylamp.core.pages.Page
import tallylamp.core.wire.Card
import tallylamp.core.wire.Library
import tallylamp.core.wire.Reminder
import tallylamp.core.wire.Row
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.CardHead
import tallylamp.tv.cards.CardRow
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.HoldHint
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.Stack
import tallylamp.tv.cards.StackRow
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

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
    val no by asked.no.collectAsState()
    val told = acts.catalogue.reminders.now()
    val lineup by hub.lineup.collectAsState()
    val head = remember { Head() }
    val memory = LocalFocusMemory.current

    /** Null: OK opens. Else what is ticked, and OK ticks. */
    var ticked by remember { mutableStateOf<Set<String>?>(null) }

    if (library == null) {
        Box(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX, top = space.gutterY)) {
            val say = no
            if (say != null) Trouble(say.say, listOf(Answer("Try again", icon = Icon.REFRESH) { asked.stale() }), Modifier.padding(space.s24), "Your list didn't load")
            else {
                Holder()
                Waiting()
            }
        }
        return MainRail(Page.MyList)
    }
    val rows = rowsOf(library, told.orEmpty(), marked, now) { key -> lineup?.get(key) }
    val picks = ticked
    val doors = StackRow("doors", "door/0") {
        LazyRow(
            Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() },
            contentPadding = PaddingValues(horizontal = space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(space.s8),
        ) {
            if (picks == null) {
                item { Button("History", { tv.open(Page.History()) }, Modifier.focusName("door/0", begins = true), icon = Icon.CLOCK) }
                item { Button("Recordings", { tv.open(Page.Recordings) }, Modifier.focusName("door/1"), icon = Icon.RECORD) }
                if (rows.isNotEmpty()) item { Button("Choose several", { ticked = emptySet(); memory?.instead("${rows[0].id}/${rows[0].cards[0].id}") }, Modifier.focusName("door/2"), icon = Icon.CHECK) }
            } else {
                item { Button(if (picks.isEmpty()) "Nothing chosen" else "Take off ${picks.size}", { if (picks.isNotEmpty()) takeOff(acts, rows, picks); ticked = null }, Modifier.focusName("door/0", begins = true), if (picks.isEmpty()) Weight.PLAIN else Weight.PRIMARY, Icon.TRASH) }
                item { Button("Choose all", { ticked = rows.flatMap { it.cards }.map { it.id }.toSet() }, Modifier.focusName("door/1")) }
                item { Button("Done", { ticked = null }, Modifier.focusName("door/2")) }
            }
        }
    }
    val shelves = rows.map { r ->
        StackRow(r.id, "${r.id}/${r.cards[0].id}") {
            CardRow(
                r, head, over = if (picks == null) null else { c -> Tick(c.id in picks) },
                onPress = if (picks == null) null else { c -> ticked = if (c.id in picks) picks - c.id else picks + c.id },
            )
        }
    }
    val none = if (rows.isEmpty()) listOf(StackRow("none", "empty") {
        Empty("Nothing is kept yet", "Hold OK on a movie, a show or a channel and keep it. It is here then, on every screen of the house.", Modifier.padding(start = space.s8), icon = Icon.LIBRARY, answer = Answer("Movies", icon = Icon.MOVIES) { tv.open(Page.Movies) })
    }) else emptyList()
    Stack(Page.MyList, listOf(doors) + shelves + none) { CardHead(head, "My list", if (picks == null) summary(rows) else "Press OK on what you want to take off.") }
    HoldHint()
}

private fun summary(rows: List<Row>) = rows.joinToString(", ") { r ->
    val n = r.cards.size
    when (r.id) {
        "list-films" -> Say.many(n, "movie")
        "list-shows" -> Say.many(n, "show")
        "list-channels" -> Say.many(n, "channel")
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

private fun rowsOf(l: Library, told: List<Reminder>, m: Marked, now: Long, channel: (String) -> Card?): List<Row> {
    fun row(id: String, title: String, shape: String, cards: List<Card>) = if (cards.isEmpty()) null else Row(id, title, shape, cards)
    val list = l.watchlist.filter(m::listed)
    val coming = told.filter { it.start > now - 600 && m.has(Of.REMINDED, it.key, true) }.map { r ->
        // The key of a program is "<channel>@<start>", that of a game is the game's.
        val on = channel(r.channel)
        if (r.key.startsWith("e:")) Card(r.key, "event", r.title, starts = r.start) else Card(r.channel, "program", r.title, sub = on?.title.orEmpty(), hue = on?.hue ?: "general", logo = on?.logo.orEmpty(), plate = on?.plate.orEmpty(), starts = r.start)
    }
    return listOfNotNull(
        row("list-films", "Movies", "poster", list.filter { it.kind == "film" }),
        row("list-shows", "Shows", "poster", list.filter { it.kind == "show" }),
        row("list-told", "You'll be reminded of", "event", coming),
        row("list-channels", "Channels", "channel", l.favorites.filter { m.star(it.copy(fav = true)) }.map { it.copy(fav = true) }),
        row("list-kept", "Recordings that stay", "wide", l.recordings.filter { it.keep && it.state in setOf("done", "partial") }.map { it.card }),
    )
}

/** They go at once, and are really gone when nobody took it back. */
private fun takeOff(acts: Acts, rows: List<Row>, ids: Set<String>) {
    val marks = acts.catalogue.marks
    val client = acts.hub.client
    val gone = rows.flatMap { r -> r.cards.filter { it.id in ids }.map { r.id to it } }
    // A recording is not taken off a list by this: it stays or goes on the page of recordings.
    val all = gone.mapNotNull { (row, c) ->
        when (row) {
            "list-films", "list-shows" -> Triple(Of.LISTED, c.key, suspend { client.watchlist(c.key, false) })
            "list-channels" -> Triple(Of.STAR, c.key, suspend { client.favorite(c.key, false) })
            "list-told" -> Triple(Of.REMINDED, c.id, suspend { client.forgetReminder(c.id) })
            else -> null
        }
    }
    all.forEach { (of, key, _) -> marks.show(of, key, Marked.NO) }
    acts.tv.notices.undo("${Say.count(all.size)} taken off your list", { all.forEach { (of, key, _) -> marks.show(of, key, null) } }) { all.forEach { (of, key, send) -> marks.tell(of, key, null, send) } }
}
