package tallylamp.tv.titles

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import tallylamp.core.browse.Dial
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Mark
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.Sort
import tallylamp.core.browse.WallWords
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Facet
import tallylamp.core.words.Say
import tallylamp.tv.cards.Browsing
import tallylamp.tv.cards.HoldHint
import tallylamp.tv.cards.Holder
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.cards.LocalSay
import tallylamp.tv.cards.PosterTile
import tallylamp.tv.cards.chosen
import tallylamp.tv.cards.factsOf
import tallylamp.tv.cards.rememberFor
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/**
 * Everything there is of one kind, six across, with what it is narrowed to above it and a dial at its right edge. However many there are, only those around what is in sight are here
 * (tallylamp.tv.cards.WallList); what is not here yet is an empty tile for a moment, and the ring goes over it as over any other.
 */
@Composable
fun WallPage(page: Page.Wall) = Browsing { TheWall(page) }

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun TheWall(page: Page.Wall) {
    val acts = LocalActs.current
    val hub = LocalHub.current
    val space = look.space
    val kind = Kind.of(page.kind)
    val across = if (chosen(All.Titles.rows) > 1) 8 else 6
    val f = page.filters
    val wall = remember(kind, f) { acts.catalogue.wall(kind, f) }
    wall.version
    val total = wall.total
    // What the wall can be narrowed to stands in its first page, and stays while the next answer is on its way.
    var facts by remember(kind) { mutableStateOf(wall.head) }
    wall.head?.let { facts = it }
    val prefs = hub.boot.collectAsState().value?.prefs
    val genres = facts?.genres.orEmpty()

    var at by rememberFor("at/$f") { 0 }
    val state = remember(f) { LazyGridState(at / across * across) } // a wall is its place in it: nothing else has to be kept
    var inWall by remember { mutableStateOf(false) }
    val memory = LocalFocusMemory.current
    val scope = rememberCoroutineScope()

    val free = with(LocalDensity.current) { space.s12.toPx() } // the ring of the first row needs room above it
    val rowOnTop = remember(free) { RowOnTop(free) }

    LaunchedEffect(wall, state) {
        snapshotFlow { state.layoutInfo.visibleItemsInfo.let { v -> (v.firstOrNull()?.index ?: 0) to (v.lastOrNull()?.index ?: 0) } }.distinctUntilChanged().collect { (a, b) -> wall.sees(a, b) }
    }

    /** Somebody went there with the dial, or by a page: the ring goes along. */
    fun goTo(index: Int) {
        val to = index.coerceIn(0, maxOf(0, total - 1))
        at = to
        scope.launch {
            state.scrollToItem(to / across * across)
            withFrameNanos { }
            memory?.go("w/$to")
        }
    }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32)) {
            Row(Modifier.fillMaxWidth().padding(start = space.gutterX, end = space.gutterX, top = space.gutterY).height(HEAD), Arrangement.spacedBy(space.s24)) {
                Column(Modifier.weight(1f)) {
                    val mine = if (prefs?.follow == "spoken") prefs.languages else emptyList()
                    Words(WallWords.heading(kind, total.takeIf { it >= 0 }, f, genres, mine), style = look.type.title)
                    val held = facts?.held ?: 0
                    // Some of it did not come: the empty places say nothing of why.
                    val quiet = wall.no?.takeIf { total >= 0 }?.say ?: WallWords.known(kind, facts, f).ifEmpty { if (held > 0 && f[Narrow.LANG] == null) WallWords.held(held, prefs?.follow.orEmpty(), prefs?.languages.orEmpty()) else "" }
                    Row(Modifier.heightIn(min = 18.dp), Arrangement.spacedBy(space.s12)) {
                        if (total > 0) Words("${Say.count(at + 1)} of ${Say.count(total)}", style = look.type.small, color = look.tones.ink2)
                        // Six across, long names do not fit under their posters: the one with focus is said whole here.
                        val c = wall[at].takeIf { inWall }
                        Words(if (c != null) (listOf(c.title) + factsOf(c, LocalMarked.current, LocalSay.current, 0)).joinToString(", ") else quiet, style = look.type.small, color = if (c != null) look.tones.ink1 else look.tones.ink2)
                    }
                    FilterRow(kind, f, facts?.genres.orEmpty(), facts?.decades.orEmpty(), facts?.langs.orEmpty(), held, (wall::again).takeIf { total >= 0 && wall.no != null })
                }
                val s by hub.onAir()
                if (s.card != null && s.phase != Phase.IDLE) SmallPicture(Modifier.size(PICTURE * 16 / 9, PICTURE))
            }
            when {
                // With no filter on, there is none to remove: what is left to try is the other languages.
                total == 0 && f.active.isEmpty() -> Empty(
                    "Nothing in your languages", "Other languages may have more.", Modifier.padding(start = space.s8, top = space.s24), Icon.FILTER,
                    Answer("Show all languages") { acts.tv.open(Page.Wall(kind.id, f.with(Narrow.LANG, "any"))) },
                )
                total == 0 -> Empty(
                    "Nothing matches", "Remove a filter, or show all languages.", Modifier.padding(start = space.s8, top = space.s24), Icon.FILTER,
                    Answer("Clear filters") { acts.tv.open(Page.Wall(kind.id, f.cleared)) },
                )
                total < 0 && wall.no != null -> Trouble(wall.no!!.say, listOf(Answer("Try again", icon = Icon.REFRESH) { wall.again() }), Modifier.padding(start = space.gutterX, top = space.s32), "This didn't load")
                total < 0 -> Box {
                    Holder()
                    Waiting(modifier = Modifier.padding(start = space.s8))
                }
                else -> Row(Modifier.fillMaxSize().padding(top = space.s4)) {
                    BoxWithConstraints(Modifier.weight(1f).fillMaxHeight().onFocusChanged { inWall = it.hasFocus }.pages(across, 2, { at }, ::goTo)) {
                        val side = space.gutterX
                        val width = (maxWidth - side - space.s16 - space.s16 * (across - 1)) / across
                        CompositionLocalProvider(LocalBringIntoViewSpec provides rowOnTop) {
                            LazyVerticalGrid(
                                GridCells.Fixed(across), Modifier.fillMaxSize().focusRestorer().focusGroup(), state, PaddingValues(start = side, end = space.s16, top = space.s12, bottom = space.s48),
                                horizontalArrangement = Arrangement.spacedBy(space.s16), verticalArrangement = Arrangement.spacedBy(space.s16),
                            ) {
                                items(total, key = { it }) { i ->
                                    wall.version
                                    val card = wall[i]
                                    val m = Modifier.focusName("w/$i", begins = i == at).onFocusChanged { if (it.hasFocus) at = i }
                                    if (card != null) PosterTile(card, width, { acts.press(card) }, { acts.menu(card) }, m) else Coming(width, m)
                                }
                            }
                        }
                    }
                    val marks = remember(wall, total, wall.head) { Dial.marks(wall.head, total) }
                    if (marks.isNotEmpty()) DialStrip(marks, at, { m -> at = m.at; scope.launch { state.scrollToItem(m.at / across * across) } }, { memory?.go("w/$at") }) else Box(Modifier.width(space.gutterX))
                }
            }
        }
        MainRail(if (kind == Kind.FILMS) Page.Movies else Page.Shows)
        HoldHint()
    }
}

private val HEAD = 104.dp
private val PICTURE = 90.dp

/** The row with focus stands under the head, and the one after it below: every press moves the wall by one row, and the ring stays where the eye is. */
@OptIn(ExperimentalFoundationApi::class)
private class RowOnTop(private val free: Float) : BringIntoViewSpec {
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float) = offset - free
}

/** A tile that is not here yet. */
@Composable
private fun Coming(width: Dp, modifier: Modifier) = Column(modifier.width(width)) {
    Pressable({}, radius = look.space.tube, lift = true) { Box(Modifier.size(width, width * 3 / 2).background(look.tones.glass1, RoundedCornerShape(look.space.tube))) }
    Words("", Modifier.padding(top = look.space.s8), look.type.label)
    Words("", style = look.type.small)
}

/** Rewind and forward, and the channel keys, go by a screen of rows, as in the guide. */
private fun Modifier.pages(across: Int, rows: Int, at: () -> Int, go: (Int) -> Unit) = onPreviewKeyEvent { e ->
    val by = when (e.key) {
        Key.MediaRewind, Key.PageUp, Key.ChannelUp -> -1
        Key.MediaFastForward, Key.PageDown, Key.ChannelDown -> 1
        else -> return@onPreviewKeyEvent false
    }
    if (e.type == KeyEventType.KeyDown) go(at() + by * across * rows)
    true
}

/**
 * The dial at the right edge: letters, years, or how far down it is. Right leads there from the last tile, Up and Down turn it and the wall goes along, Left goes back into the wall where it
 * stands now.
 */
@Composable
private fun DialStrip(marks: List<Mark>, at: Int, onTurn: (Mark) -> Unit, onLeave: () -> Unit) {
    val space = look.space
    val tones = look.tones
    val here = Dial.of(marks, at)
    var focused by remember { mutableStateOf(false) }
    var turned by remember { mutableIntStateOf(here) }
    val shown = if (focused) turned else here
    Box(
        Modifier.width(space.gutterX + 24.dp).fillMaxHeight().padding(bottom = space.gutterY).focusName("dial").onFocusChanged {
            if (it.isFocused && !focused) turned = here
            focused = it.isFocused
        }.onPreviewKeyEvent { e ->
            val by = when (e.key) {
                Key.DirectionUp -> -1
                Key.DirectionDown -> 1
                Key.DirectionLeft, Key.DirectionCenter, Key.Enter -> {
                    if (e.type == KeyEventType.KeyDown) onLeave()
                    return@onPreviewKeyEvent true
                }
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) {
                val to = (turned + by).coerceIn(0, marks.lastIndex)
                if (to != turned) {
                    turned = to
                    onTurn(marks[to])
                }
            }
            true
        }.focusable(),
        Alignment.TopCenter,
    ) {
        Column(Modifier.fillMaxHeight().width(44.dp).clip(RoundedCornerShape(space.control)).background(if (focused) tones.glass2 else tones.glass0.copy(alpha = 0f)).padding(vertical = 4.dp), Arrangement.SpaceEvenly, Alignment.CenterHorizontally) {
            marks.forEachIndexed { i, m ->
                val on = i == shown
                Box(Modifier.weight(1f, fill = false).background(if (on && focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(4.dp)).padding(horizontal = 5.dp), Alignment.Center) {
                    Words(m.name, style = look.type.small, color = if (on && focused) tones.onFocus else if (on) tones.ink1 else tones.ink3, align = TextAlign.Center)
                }
            }
        }
    }
}

// ---- what it is narrowed to ----

@Composable
private fun FilterRow(kind: Kind, f: Filters, genres: List<Facet>, decades: List<Facet>, langs: List<Facet>, held: Int, again: (() -> Unit)?) {
    val tv = LocalTv.current
    val acts = LocalActs.current
    val space = look.space
    fun to(next: Filters) = tv.open(Page.Wall(kind.id, next))
    fun <T> pick(title: String, now: T, all: List<Triple<T, String, String>>, choose: (T) -> Unit) = tv.sheets.show("narrow") {
        acts.Around {
            SideSheet(title) {
                all.forEachIndexed { i, (value, label, count) ->
                    ListRow(label, { tv.sheets.close("narrow"); if (value != now) choose(value) }, Modifier.focusName("narrow/$i", begins = value == now || i == 0 && all.none { it.first == now }), chosen = value == now, end = count)
                }
            }
        }
    }
    fun counted(all: List<Facet>, none: String, label: (Facet) -> String = { it.name }) =
        listOf(Triple<String?, String, String>(null, none, "")) + all.map { Triple(it.id, label(it), Say.count(it.count)) }

    val formats = Narrow.FORMATS.filter(f::has)
    LazyRow(
        // Reaching out by the room of a ring, so that the first button stands in line with the heading and keeps all of its ring.
        Modifier.fillMaxWidth().padding(top = space.s8).offset(x = -space.ringRoom).focusRestorer().focusGroup(),
        contentPadding = PaddingValues(start = space.ringRoom, end = space.s8, top = space.ringRoom, bottom = space.ringRoom), horizontalArrangement = Arrangement.spacedBy(space.s8),
    ) {
        item("sort") { Choice("sort", f.sort.label, Icon.SORT, false) { pick("Sort by", f.sort, Sort.entries.map { Triple(it, it.label, "") }) { to(f.with(it)) } } }
        item("genre") { Choice("genre", f[Narrow.GENRE]?.let { Filters.word(Narrow.GENRE, it, genres) } ?: "Genre", null, f.has(Narrow.GENRE)) { pick("Genre", f[Narrow.GENRE], counted(genres, "All genres")) { to(f.with(Narrow.GENRE, it)) } } }
        item("decade") { Choice("decade", f[Narrow.DECADE]?.let { "${it}s" } ?: "Years", null, f.has(Narrow.DECADE)) { pick("Years", f[Narrow.DECADE], counted(decades, "All years")) { to(f.with(Narrow.DECADE, it)) } } }
        item("rating") {
            Choice("rating", f[Narrow.RATING]?.let { "$it and up" } ?: "Rating", null, f.has(Narrow.RATING)) {
                pick("Rating", f[Narrow.RATING], listOf(Triple<String?, String, String>(null, "Any rating", "")) + listOf("9", "8", "7", "6", "5").map { Triple(it, "$it and up", "") }) { to(f.with(Narrow.RATING, it)) }
            }
        }
        item("lang") {
            Choice("lang", f[Narrow.LANG]?.let { Filters.word(Narrow.LANG, it) } ?: "Language", null, f.has(Narrow.LANG)) {
                val mine = Triple<String?, String, String>(null, "Preferred languages", "")
                pick("Language", f[Narrow.LANG], listOf(mine, Triple("any", "Any language", if (held > 0) "${Say.count(held)} more" else "")) + langs.map { Triple(it.id, it.name, Say.count(it.count)) }) { to(f.with(Narrow.LANG, it)) }
            }
        }
        item("file") {
            Choice("file", if (formats.isEmpty()) "Quality" else formats.joinToString(", ") { it.switch!! }, null, formats.isNotEmpty()) {
                tv.sheets.show("narrow") {
                    acts.Around {
                        SideSheet("Video and audio") {
                            Narrow.FORMATS.forEachIndexed { i, n -> ListRow(n.switch!!, { tv.sheets.close("narrow"); to(f.turned(n)) }, Modifier.focusName("narrow/${n.id}", begins = i == 0), chosen = f.has(n)) }
                        }
                    }
                }
            }
        }
        for (n in listOf(Narrow.UNSEEN, Narrow.HOUSE)) item(n.id) { Choice(n.id, n.label, null, f.has(n)) { to(f.turned(n)) } }
        for (n in listOf(Narrow.COLLECTION, Narrow.WORDS)) f[n]?.let { v -> item(n.id) { Choice(n.id, Filters.word(n, v), Icon.CLOSE, true) { to(f.with(n, null)) } } }
        if (f.active.isNotEmpty()) item("clear") { Choice("clear", "Clear", Icon.CLOSE, false) { to(f.cleared) } }
        if (again != null) item("again") { Choice("again", "Try again", Icon.REFRESH, false, again) }
    }
}

/** A choice that is made has a check before it, so that somebody sees from the sofa why the wall is so small. The light fill is the ring's, as on every button. */
@Composable
private fun Choice(id: String, label: String, icon: Icon?, on: Boolean, onPress: () -> Unit) {
    val tones = look.tones
    Pressable(onPress, Modifier.focusName("f/$id"), says = label, align = Alignment.Center) { focused ->
        val back = if (focused) tones.focus else if (on) tones.glass4 else tones.glass2
        val ink = if (focused) tones.onFocus else tones.ink1
        Row(Modifier.background(back, RoundedCornerShape(look.space.control)).height(30.dp).padding(horizontal = look.space.s12), Arrangement.spacedBy(6.dp), Alignment.CenterVertically) {
            (icon ?: Icon.CHECK.takeIf { on })?.let { Drawing(it, size = 14.dp, color = ink) }
            Words(label, style = look.type.label, color = ink)
        }
    }
}
