package tallylamp.tv.titles

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.unit.dp
import tallylamp.tv.kit.each
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.NoShelves
import tallylamp.core.browse.noShelves
import tallylamp.core.browse.Settle
import tallylamp.core.pages.Page
import tallylamp.core.wire.Row
import tallylamp.core.words.Say
import tallylamp.tv.cards.Blank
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
    val no = asked.why()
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
            Way("listed", "Watchlist", Icon.LIBRARY, Page.MyList),
            Way("history", "Watched", Icon.CLOCK, Page.History(if (kind == Kind.FILMS) "film" else "show")),
            Way("unseen", "Unwatched", null, Page.Wall(kind.id, Filters(mapOf("unseen" to "1")))),
            Way("house", "Saved on server", Icon.IN_HOUSE, Page.Wall(kind.id, Filters(mapOf("house" to "1")))),
            if (kind == Kind.FILMS) Way("uhd", "4K", null, Page.Wall(kind.id, Filters(mapOf(Narrow.UHD.id to "1")))) else null,
        ) + wall.head?.genres.orEmpty().map { Way(it.id, it.name, null, Page.Wall(kind.id, Filters(mapOf(Narrow.GENRE.id to it.id)))) }
    }
    Box(Modifier.fillMaxSize().onPreviewKeyEvent { still.touched = true; false }) {
        if (shown == null) {
            Blank(page, kind.label) {
                val say = no
                if (say != null) Trouble(say.say, listOf(Answer("Try again", icon = Icon.REFRESH) { asked.stale() }), title = "${kind.label} didn't load")
                else {
                    Holder()
                    Waiting()
                }
            }
            return@Box
        }
        val rows = shown.mapNotNull { r -> r.cards.filterNot(marked::away).let { if (it.isEmpty()) null else r.copy(cards = it) } }
        val doors = StackRow("ways", "way/all") {
            LazyRow(
                Modifier.focusRestorer().focusGroup().onFocusChanged { if (it.hasFocus) head.rests() },
                contentPadding = PaddingValues(horizontal = look.space.gutterX, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(look.space.s8),
            ) {
                each(ways, { it.id }) { i, w -> Button(w.label, { tv.open(w.to) }, Modifier.focusName("way/${w.id}", begins = i == 0), icon = w.icon) }
                // The genres come with the wall's first page: where that did not come, their place says so.
                wall.no?.takeIf { wall.head == null }?.let { no -> item("genres") { Button("Genres didn't load: try again", wall::again, Modifier.focusName("way/again"), icon = Icon.REFRESH, note = no.say) } }
            }
        }
        // No shelf is not no titles: that there are none is said only once the server has said how many there are, and that is none.
        val none = if (rows.isEmpty()) listOf(StackRow("none", "empty") {
            val boot = hub.boot.collectAsState().value
            val loading = boot?.catalog?.state == "loading"
            val no_ = wall.no
            val says = noShelves(total)
            val name = kind.label.lowercase()
            val icon = if (kind == Kind.FILMS) Icon.MOVIES else Icon.SHOWS
            when {
                !loading && says == NoShelves.RECOMMENDED -> Empty("No recommendations yet", "Open Everything to see all available $name.", icon = icon, answer = Answer("Open Everything") { tv.open(Page.Wall(kind.id)) })
                !loading && says == NoShelves.WAIT && no_ != null -> Trouble(no_.say, listOf(Answer("Try again", icon = Icon.REFRESH) { wall.again() }), title = "${kind.label} didn't load")
                !loading && says == NoShelves.WAIT -> {
                    Holder()
                    Waiting()
                }
                else -> Empty(
                    "No $name yet",
                    if (loading) "Still loading from your provider. Titles appear here as they arrive."
                    else if (boot?.profile?.kind == "kid") "There are none for this profile yet." else "Your provider has nothing in your languages. Other languages may have more.",
                    icon = icon, answer = if (loading || boot?.profile?.kind == "kid") null else Answer("Show all languages") { tv.open(Page.Wall(kind.id, Filters(mapOf("lang" to "any")))) },
                )
            }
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
