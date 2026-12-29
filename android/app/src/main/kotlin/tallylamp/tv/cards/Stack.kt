package tallylamp.tv.cards

import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.browse.Filters
import tallylamp.core.browse.id
import tallylamp.core.browse.titleKey
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.Row as Shelved
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Shelf
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.each
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.once
import tallylamp.tv.look.look

/** One row of a page. [enters]: the name of what has focus in it when the row before it has gone from under somebody's thumb. */
class StackRow(val id: String, val enters: String, val content: @Composable () -> Unit)

/** What the head of a page tells about: the card that has focus. */
@Stable
class Head {
    var card by mutableStateOf<Card?>(null)
        private set

    /** Where in its row it is, "3 of 20". */
    var place by mutableStateOf("")
        private set

    /** Said instead of what the card says by itself, such as what one episode is about. */
    var own by mutableStateOf<Told?>(null)
        private set

    class Told(val title: String, val facts: List<String>, val plot: String)

    fun has(card: Card, place: String = "", own: Told? = null) {
        this.card = card
        this.place = place
        this.own = own
    }

    /** Something has focus that is no card: the head says what page this is. */
    fun rests() {
        card = null
        place = ""
        own = null
    }
}

/** Distances of a page of rows, on 540: the head, and under it the row that has focus, always at the same height, so the eye stays where it is while the rows go by. */
object StackSpace {
    val head = 96.dp
    val gap = 16.dp
    val picture = 160.dp

    /** The height of the screen under the head, without the lowest row there is. */
    val below = 300.dp
}

/**
 * A page of rows, and the menu at the side. At the top is either the [stage], which is something large, or the head: what has focus in words, and the picture that is on, small. The stage
 * makes room for the head as soon as focus goes to the rows, and every row stands in the same place while it has focus. Nothing moves but by a key.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Stack(page: Page, all: List<StackRow>, stage: (@Composable () -> Unit)? = null, state: LazyListState = rememberLazyListState(), head: @Composable () -> Unit) {
    // The house names its shelves, and one of them may be called as another row of the page is.
    val rows = once(all) { it.id }.zip(all) { id, r -> if (id == r.id) r else StackRow(id, r.enters, r.content) }
    val space = look.space
    val memory = LocalFocusMemory.current
    val density = LocalDensity.current
    val top = space.gutterY + StackSpace.head + StackSpace.gap
    val first = if (stage != null) 1 else 0
    // Which row has focus, by its name: rows come and go.
    var at by rememberSaveable { mutableStateOf(if (stage != null) STAGE else rows.firstOrNull()?.id.orEmpty()) }
    var index by remember { mutableStateOf(-1) }
    val onStage = stage != null && at == STAGE
    val here = rows.indexOfFirst { it.id == at }
    val move = look.move

    LaunchedEffect(at, rows.map { it.id }) {
        val pin = with(density) { if (stage != null) top.roundToPx() else 0 } // without a stage the list begins at that height
        if (onStage) {
            if (state.firstVisibleItemIndex > 0) state.scrollToItem(0) else state.animateScrollBy(-state.firstVisibleItemScrollOffset.toFloat(), move.calm())
            return@LaunchedEffect
        }
        if (here < 0) {
            // The row was taken away with its last card: the one that moves up has the focus now.
            if (index >= 0 && rows.isNotEmpty()) {
                withFrameNanos { }
                val next = rows[index.coerceAtMost(rows.lastIndex)]
                state.scrollToItem(first + rows.indexOf(next), -pin)
                withFrameNanos { }
                memory?.instead(next.enters)
            }
            return@LaunchedEffect
        }
        index = here
        val item = state.layoutInfo.visibleItemsInfo.firstOrNull { it.index == first + here }
        if (item == null) state.scrollToItem(first + here, -pin) else state.animateScrollBy((item.offset - pin).toFloat(), move.calm())
    }

    val shown = remember { Animatable(if (onStage) 0f else 1f) }
    LaunchedEffect(onStage) { shown.animateTo(if (onStage) 0f else 1f, move.quick()) }
    val rowsScroll = LocalBringIntoViewSpec.current
    Box(Modifier.fillMaxSize()) {
        // The rows are moved above, by whole rows. What has focus asks for nothing more.
        CompositionLocalProvider(LocalBringIntoViewSpec provides Still) {
            LazyColumn(
                Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32)
                    .drawWithContent { clipRect(top = (top - 10.dp).toPx() * shown.value, left = -size.width, right = size.width * 2) { this@drawWithContent.drawContent() } },
                state,
                // Room for the last row to stand where the others do: without it half a line of the row before is left between it and the head.
                PaddingValues(top = if (stage == null) top else 0.dp, bottom = StackSpace.below), verticalArrangement = Arrangement.spacedBy(space.s24),
            ) {
                if (stage != null) item(STAGE) {
                    Box(Modifier.onFocusChanged { if (it.hasFocus) at = STAGE }) { CompositionLocalProvider(LocalBringIntoViewSpec provides rowsScroll, LocalOnStage provides onStage) { stage() } }
                }
                each(rows, { it.id }) { _, r ->
                    Box(Modifier.fillMaxWidth().onFocusChanged { if (it.hasFocus) at = r.id }) { CompositionLocalProvider(LocalBringIntoViewSpec provides rowsScroll) { r.content() } }
                }
            }
        }
        if (!onStage) Row(
            Modifier.fillMaxWidth().padding(start = space.rail + space.gutterX - space.s32 + space.gutterX, end = space.gutterX, top = space.gutterY).height(StackSpace.head)
                .graphicsLayer { alpha = shown.value },
            Arrangement.spacedBy(space.s24),
        ) {
            Box(Modifier.weight(1f)) { head() }
            SmallPicture(Modifier.size(StackSpace.picture, StackSpace.picture * 9 / 16))
        }
        MainRail(page) // over the page: it opens without moving anything
    }
}

private const val STAGE = "stage"

/** The stage of the page has the focus. Without it, it has gone from sight, and the picture that is on is in the head: there is one, and one place for it. */
val LocalOnStage = staticCompositionLocalOf { true }

/** The picture in its place on a stage, for as long as that is where it is. */
@Composable
fun StagePicture(modifier: Modifier, around: Color?) = if (LocalOnStage.current) SmallPicture(modifier, around) else Box(modifier)

/** What has focus is not moved into sight by itself: whoever holds the rows does that, by whole ones. */
@OptIn(ExperimentalFoundationApi::class)
internal object Still : BringIntoViewSpec {
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float) = 0f
}

/**
 * As rememberSaveable, for a page that can be opened again as something else while it is on the way back: a wall with other filters, a search for another name. What was kept is kept for
 * [of], and what is opened now begins at its beginning.
 */
@Composable
fun <T : Any> rememberFor(of: String, start: () -> T): MutableState<T> {
    val kept = rememberSaveable { mutableStateOf(arrayListOf<Any>(of, start())) }
    return remember(kept, of) {
        if (kept.value[0] != of) kept.value = arrayListOf(of, start())
        object : MutableState<T> {
            @Suppress("UNCHECKED_CAST") // it was put in here, or saved from here
            override var value: T
                get() = kept.value[1] as T
                set(it) {
                    if (it != kept.value[1]) kept.value = arrayListOf(of, it)
                }
            override fun component1() = value
            override fun component2(): (T) -> Unit = { value = it }
        }
    }
}

/** Something that has the focus while a page has nothing to give it to yet. Without it the menu at the side would open by itself. */
@Composable
fun Holder() = Box(Modifier.size(1.dp).focusName("holder", begins = true).focusable())

/** A page that has nothing to show yet, or did not get it: its name stands where it always does, and under it what there is to say. */
@Composable
fun Blank(page: Page, title: String, content: @Composable () -> Unit) = Box(Modifier.fillMaxSize()) {
    val space = look.space
    Column(Modifier.padding(start = space.rail + space.gutterX - space.s32 + space.gutterX, top = space.gutterY)) {
        Box(Modifier.height(StackSpace.head)) { Words(title, style = look.type.title) }
        content()
    }
    MainRail(page)
}

/** What the head says when it is about a card: its name whole, its facts, and what it is about as soon as that is known. */
@Composable
fun CardHead(head: Head, title: String, sub: String = "") {
    val c = head.card
    val tones = look.tones
    if (c == null) return Column(verticalArrangement = Arrangement.spacedBy(look.space.s4)) {
        Words(title, style = look.type.title)
        if (sub.isNotEmpty()) Words(sub, color = tones.ink2, lines = 2)
    }
    head.own?.let { return Told(it, head.place) }
    val acts = LocalActs.current
    // A page of the house is asked for when somebody has rested on a title, not for each one they pass.
    var plot by remember(c.key) { mutableStateOf(acts.catalogue.knownTitle(c.titleKey)?.title) }
    if (c.kind == "film" || c.kind == "show" || c.kind == "episode") LaunchedEffect(c.key) {
        if (plot != null && plot?.plot?.isNotEmpty() == true) return@LaunchedEffect
        delay(RESTS)
        val asked = acts.catalogue.title(c.titleKey)
        asked.want()
        asked.value.collect { if (it != null) plot = it.title }
    }
    Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
            Words(nameOf(c, LocalSay.current), Modifier.weight(1f, fill = false), look.type.title)
            if (head.place.isNotEmpty()) Words(head.place, style = look.type.small, color = tones.ink3)
        }
        Facts(c, plot?.genres.orEmpty(), plot?.runtimeMin ?: 0)
        plot?.plot?.takeIf { it.isNotEmpty() }?.let { Words(it, style = look.type.small, color = tones.ink2, lines = 2) }
    }
}

@Composable
private fun Told(it: Head.Told, place: String) = Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
        Words(it.title, Modifier.weight(1f, fill = false), look.type.title)
        if (place.isNotEmpty()) Words(place, style = look.type.small, color = look.tones.ink3)
    }
    Row(Modifier.heightIn(min = 20.dp), Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically) { for (f in it.facts) Words(f, style = look.type.label, color = look.tones.ink2) }
    if (it.plot.isNotEmpty()) Words(it.plot, style = look.type.small, color = look.tones.ink2, lines = 2)
}

/** How long somebody rests on a title before the house is asked what it is about. */
private const val RESTS = 800L

/** The facts in one line, with a star before how good it is. */
@Composable
fun Facts(c: Card, genres: List<String> = emptyList(), runtime: Int = 0, modifier: Modifier = Modifier) {
    val tones = look.tones
    Row(modifier.heightIn(min = 20.dp), Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically) {
        if (Say.rating(c.rating).isNotEmpty() && c.kind in setOf("film", "show", "episode")) Row(horizontalArrangement = Arrangement.spacedBy(3.dp), verticalAlignment = Alignment.CenterVertically) {
            Drawing(Icon.STAR_ON, size = 12.dp, color = tones.ink2)
            Words(Say.rating(c.rating), style = look.type.label)
        }
        for (f in factsOf(c, LocalMarked.current, LocalSay.current, LocalNow.current, genres, runtime)) Words(f, style = look.type.label, color = tones.ink2)
    }
}

/**
 * A shelf as every page has it: its title with how many there are, its cards, and behind the last one the way to all of them where there is a wall. OK and hold are [Acts]'.
 */
@Composable
fun CardRow(
    row: Shelved,
    head: Head,
    begins: Boolean = false,
    form: Form = Form.of(row.shape, small = chosen(All.Titles.rows) > 1),
    onPress: ((Card) -> Unit)? = null,
    /** Over a tile, such as a tick. */
    over: (@Composable (Card) -> Unit)? = null,
) {
    val acts = LocalActs.current
    val wall = remember(row.more) { Filters.path(row.more) }
    val cards = remember(row.cards, wall) { if (wall != null && row.cards.size >= 12) row.cards + Card(ALL, "more", "See all") else row.cards }
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
        Words(if (row.id == "watchlist") "From your watchlist" else row.title, Modifier.padding(start = look.space.gutterX), look.type.head, look.tones.ink1)
        Shelf(row.id, "", cards, {}, begins = begins) { card, m ->
            var ringed by remember { mutableStateOf(false) }
            val place = "${row.cards.indexOf(card) + 1} of ${row.cards.size}"
            // The row can change under the ring, as when one comes back with Undo: the head counts what is there now.
            if (ringed && card.key != ALL) SideEffect { head.has(card, place) }
            val here = m.onFocusChanged {
                ringed = it.hasFocus
                if (it.hasFocus) if (card.key == ALL) head.rests() else head.has(card, place)
            }
            if (card.key == ALL) MoreTile(form, { wall?.let { (k, f) -> acts.tv.open(Page.Wall(k.id, f)) } }, here)
            else Box {
                CardTile(card, form, { onPress?.invoke(card) ?: acts.press(card) }, { acts.menu(card) }, here)
                over?.invoke(card)
            }
        }
    }
}

private const val ALL = "all"

/** The rows of the house as rows of a page. */
@Composable
fun stackOf(rows: List<Shelved>, head: Head, begins: Boolean, onPress: (Shelved) -> ((Card) -> Unit)? = { null }): List<StackRow> =
    // A row without anything in it is none: there would be nothing to give the focus to.
    rows.filter { it.cards.isNotEmpty() }.mapIndexed { i, r -> StackRow(r.id, "${r.id}/${r.cards.first().id}") { CardRow(r, head, begins && i == 0, onPress = onPress(r)) } }

/** "Long press OK for more", the first three times somebody comes to a page of cards. */
@Composable
fun HoldHint() {
    val tv = LocalTv.current
    LaunchedEffect(Unit) {
        delay(2500)
        if (tv.hints("hold")) tv.notices.say("Long press OK on anything for more options")
    }
}
