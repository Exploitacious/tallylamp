package tallylamp.tv.titles

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.Say
import tallylamp.core.browse.Settle
import tallylamp.core.pages.Page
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
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Movies: a row of ways in, and shelves. All of them are one press away. */
@Composable
fun MoviesPage() = Browsing { Landing(Kind.FILMS) }

/** One way in: what stands on the button, and where it leads. */
private class Way(val id: String, val label: String, val icon: Icon?, val to: Page)

/**
 * The first page of movies and of shows. The ways in begin with everything, then what somebody keeps and has watched, as groups of a list would, then the genres. The shelves keep still while
 * somebody goes through them, as on Home.
 */
@Composable
internal fun Landing(kind: Kind) {
    val acts = LocalActs.current
    val tv = LocalTv.current
    val hub = LocalHub.current
    val marked = LocalMarked.current
    val page = if (kind == Kind.FILMS) Page.Movies else Page.Shows
    val asked = acts.catalogue.shelves(kind)
    val fresh = asked.now()
    val no by asked.no.collectAsState()
    // The wall of everything opens with this page of it, and it has the count and the genres.
    val wall = remember(kind) { acts.catalogue.wall(kind, Filters()) }
    wall.version
    val total = wall.total.takeIf { it >= 0 }
    val still = remember(asked) { Still() }
    val shown = still.shows(fresh)
    val head = remember { Head() }

    val ways = remember(kind, total, wall.head) {
        listOfNotNull(
            Way("all", "Everything", null, Page.Wall(kind.id)),
            Way("search", "Search", Icon.SEARCH, Page.Search(titles = true)),
            Way("listed", "My list", Icon.LIBRARY, Page.MyList),
            Way("history", "Watched", Icon.CLOCK, Page.History(if (kind == Kind.FILMS) "film" else "show")),
            Way("unseen", "Not watched", null, Page.Wall(kind.id, Filters(mapOf("unseen" to "1")))),
            Way("house", "In the house", Icon.IN_HOUSE, Page.Wall(kind.id, Filters(mapOf("house" to "1")))),
            if (kind == Kind.FILMS) Way("uhd", "4K", null, Page.Wall(kind.id, Filters(mapOf(Narrow.UHD.id to "1")))) else null,
        ) + wall.head?.genres.orEmpty().map { Way(it.id, it.name, null, Page.Wall(kind.id, Filters(mapOf(Narrow.GENRE.id to it.id)))) }
    }
    Box(Modifier.fillMaxSize().onPreviewKeyEvent { still.touched = true; false }) {
        if (shown == null) {
            Box(Modifier.fillMaxSize().padding(start = look.space.rail + look.space.gutterX, top = look.space.gutterY)) {
                val say = no
                if (say != null) Trouble(say.say, listOf(Answer("Try again", icon = Icon.REFRESH) { asked.stale() }), Modifier.padding(look.space.s24), "${kind.label} didn't load")
                else {
                    Holder()
                    Waiting()
                }
            }
            MainRail(page)
            return@Box
        }
        val rows = shown.mapNotNull { r -> r.cards.filterNot(marked::away).let { if (it.isEmpty()) null else r.copy(cards = it) } }
        val doors = StackRow("ways", "way/all") {
            LazyRow(
                Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() },
                contentPadding = PaddingValues(horizontal = look.space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(look.space.s8),
            ) { itemsIndexed(ways, key = { _, w -> w.id }) { i, w -> Button(w.label, { tv.open(w.to) }, Modifier.focusName("way/${w.id}", begins = i == 0), icon = w.icon) } }
        }
        val none = if (rows.isEmpty()) listOf(StackRow("none", "empty") {
            val loading = hub.boot.collectAsState().value?.catalog?.state == "loading"
            Empty(
                "No ${kind.label.lowercase()} yet",
                if (loading) "The lists are still coming in. They show up here as they arrive." else "Nothing in your languages came with the lists. Any language may have more.",
                icon = if (kind == Kind.FILMS) Icon.MOVIES else Icon.SHOWS,
                answer = Answer("Look in every language") { tv.open(Page.Wall(kind.id, Filters(mapOf("lang" to "any")))) },
            )
        }) else emptyList()
        Stack(page, listOf(doors) + stackOf(rows, head, begins = false) + none) { CardHead(head, kind.label, total?.let { Say.many(it, kind.one) }.orEmpty()) }
        HoldHint()
    }
}

/** The shelves as they were first shown to somebody who uses them. */
private class Still {
    var touched = false
    private var from: List<Row>? = null
    private var shown: List<Row>? = null
    fun shows(fresh: List<Row>?): List<Row>? {
        val had = shown
        if (fresh != null && fresh !== from) {
            from = fresh
            shown = if (touched && had != null) Settle.rows(had, fresh) else fresh
        }
        return shown
    }
}
