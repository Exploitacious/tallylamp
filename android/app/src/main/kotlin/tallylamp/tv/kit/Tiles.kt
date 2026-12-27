package tallylamp.tv.kit

import tallylamp.core.words.Say
import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.id
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockShut
import tallylamp.tv.look.look

/** The shapes a shelf comes in, by the words the server has for them (Row.shape). */
enum class Shape(val width: Dp) {
    POSTER(136.dp),
    WIDE(208.dp),
    CHANNEL(176.dp),
    ;

    companion object {
        fun of(word: String) = when (word) {
            "poster" -> POSTER
            "channel" -> CHANNEL
            else -> WIDE
        }
    }
}

/** A poster or a wide picture with its name under it. */
@Composable
fun Tile(card: Card, shape: Shape, onPress: () -> Unit, modifier: Modifier = Modifier, onHold: (() -> Unit)? = null, now: Long = 0) {
    if (shape == Shape.CHANNEL) return ChannelTile(card, onPress, modifier, onHold, now)
    Column(modifier.width(shape.width)) {
        Pressable(onPress, onHold = onHold, radius = look.space.tube, lift = true, says = card.title) { if (shape == Shape.POSTER) Poster(card, shape.width) else Wide(card, shape.width) }
        Words(card.title, Modifier.padding(top = look.space.s8), look.type.label)
        Words(card.why.ifEmpty { card.sub.ifEmpty { factsOf(card) } }, style = look.type.small, color = look.tones.ink2)
    }
}

/** The quiet line under a poster: "1972, 9.2, Korean". */
fun factsOf(c: Card): String = listOfNotNull(Say.year(c.year).ifEmpty { null }, Say.rating(c.rating).ifEmpty { null }, c.speech.ifEmpty { null } ?: c.badges.firstOrNull()).joinToString(", ")

/** A channel: its plate, its name, what is on and how much of that is over. */
@Composable
fun ChannelTile(card: Card, onPress: () -> Unit, modifier: Modifier = Modifier, onHold: (() -> Unit)? = null, now: Long = 0, named: Boolean = true) {
    val tones = look.tones
    val space = look.space
    val bar = tones.bar(card.hue)
    Pressable(onPress, modifier.width(Shape.CHANNEL.width), onHold, radius = space.tube, lift = true, says = card.title) {
        Column(Modifier.clip(RoundedCornerShape(space.tube)).background(bar.wash).fillMaxWidth().padding(space.s12), Arrangement.spacedBy(space.s8)) {
            Row(horizontalArrangement = Arrangement.spacedBy(space.s8), verticalAlignment = Alignment.CenterVertically) {
                Plate(card.title, card.logo, card.plate, card.hue, 48.dp)
                if (named) Words(card.title, Modifier.weight(1f), look.type.cell, tones.ink1, lines = 2)
                if (card.fav) Drawing(Icon.STAR_ON, size = 12.dp, color = tones.ink2)
            }
            val on = card.on
            Words(if (card.lock == LockShut) "Locked" else on?.title ?: "No program information", style = look.type.cell, color = if (on != null) tones.ink1 else tones.ink2)
            if (on != null && now > 0 && on.stop > on.start) Passed((now - on.start).toFloat() / (on.stop - on.start), bar.mark, Modifier.fillMaxWidth()) else Box(Modifier.height(3.dp))
        }
    }
}

/** The tile that has focus, or had it last. Nothing is drawn by it. */
private class Held(var key: String = "", var index: Int = 0)

/**
 * A row of tiles with its title. It remembers where focus was when somebody comes back to it from the row above or below, and when the page is opened again; when the tile that has
 * focus goes away, the one that moves up has it.
 */
@Composable
fun Shelf(
    /** What the row is called for the page's memory, such as Row.id. */
    id: String,
    title: String,
    cards: List<Card>,
    onPress: (Card) -> Unit,
    modifier: Modifier = Modifier,
    shape: Shape = Shape.WIDE,
    onHold: ((Card) -> Unit)? = null,
    now: Long = 0,
    /** The page begins here. */
    begins: Boolean = false,
    state: LazyListState = rememberLazyListState(),
    /** What is free before the first and behind the last one, where the row is not as wide as the page. */
    side: Dp = look.space.gutterX,
    tile: @Composable (Card, Modifier) -> Unit = { card, m -> Tile(card, shape, { onPress(card) }, m, onHold?.let { { it(card) } }, now) },
) {
    val space = look.space
    val memory = LocalFocusMemory.current
    val held = remember { Held() }
    var here by remember { mutableStateOf(false) }
    // Two showings of one program go by the key of the same channel, and a list may name something twice: neither may end the app.
    val shown = remember(cards) { cards.distinctBy { it.id } }
    val keys = remember(shown) { shown.map { it.id } }
    fun name(key: String) = "$id/$key"
    // What had focus was taken away under somebody's thumb: the one that moves up has it now, or the last one. It is noted while the row is drawn anew, before Compose gives focus to whatever
    // comes first. It may have been taken away from its menu, which had the focus for as long as it was open.
    val gap = remember(keys) { if ((here || memory?.last == name(held.key)) && held.key.isNotEmpty() && held.key !in keys) held.index else -1 }
    LaunchedEffect(keys) {
        if (gap < 0 || keys.isEmpty()) return@LaunchedEffect
        val next = gap.coerceAtMost(keys.lastIndex)
        state.scrollToItem(next)
        withFrameNanos { }
        memory?.instead(name(keys[next]))
    }
    Column(modifier.fillMaxWidth().onFocusChanged { here = it.hasFocus }, Arrangement.spacedBy(space.s12)) {
        if (title.isNotEmpty()) Words(title, Modifier.padding(start = side), look.type.head, if (here) look.tones.ink1 else look.tones.ink2)
        LazyRow(
            Modifier.fillMaxWidth().focusRestorer().focusGroup(), state,
            contentPadding = PaddingValues(horizontal = side, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(space.s16),
        ) {
            each(shown, { it.id }) { i, card ->
                tile(card, Modifier.onFocusChanged {
                    if (it.hasFocus) {
                        held.key = card.id
                        held.index = i
                    }
                }.focusName(name(card.id), begins && i == 0))
            }
        }
    }
}
