package tallylamp.tv.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Marked
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.Head
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.LocalMarked
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Below this many films and shows watched, saved or judged there is too little to pick by. */
private const val LITTLE = 5
private fun hint(acts: Acts) = "ask:${acts.hub.boot.value?.profile?.id}"

/**
 * Whether Home asks what they like: only with little to go by, never a child, never somebody who said "Not now" here, and it does not come into a page that somebody uses already.
 */
@Composable
internal fun wantsToAsk(house: Boolean, touched: Boolean): Boolean {
    val acts = LocalActs.current
    if (!house || acts.hub.boot.value?.profile?.kind == "kid" || (acts.tv.known.hints[hint(acts)] ?: 0) > 0) return false
    val taste = acts.catalogue.taste.now()
    var came by rememberSaveable { mutableStateOf(false) }
    if (!came && taste != null && !touched && taste.from < LITTLE && taste.offer.isNotEmpty()) came = true
    return came
}

/** A slim row under what they were watching. */
@Composable
internal fun AskRow(head: Head) {
    val acts = LocalActs.current
    val space = look.space
    Row(
        Modifier.padding(horizontal = space.gutterX).fillMaxWidth().background(look.tones.glass1, RoundedCornerShape(space.sheet)).padding(space.s16).onFocusChanged { if (it.hasFocus) head.rests() },
        Arrangement.spacedBy(space.s16), Alignment.CenterVertically,
    ) {
        Drawing(Icon.THUMB, size = 24.dp, color = look.tones.ink2)
        Column(Modifier.weight(1f)) {
            Words("What do you like?", style = look.type.label)
            Words("Choose a few titles, and Home picks for you.", style = look.type.small, color = look.tones.ink2)
        }
        Button("Choose some", { acts.tv.sheets.show("ask") { acts.Around { Picker() } } }, Modifier.focusName("ask/choose"))
        Button("Not now", { acts.tv.knows(acts.tv.known.let { k -> k.copy(hints = k.hints + (hint(acts) to 1)) }); acts.catalogue.taste.stale() }, Modifier.focusName("ask/no"), Weight.QUIET)
    }
}

/** Well-known titles of many kinds: OK says "more like this", OK again takes it back, and each is kept at once. */
@Composable
private fun Picker() {
    val acts = LocalActs.current
    val marked = LocalMarked.current
    val taste = acts.catalogue.taste.now()
    // What was chosen leaves the offer of the next answer; here it stays where it was pressed.
    val offer = remember(taste != null) { taste?.offer.orEmpty().distinctBy { it.key } }
    val space = look.space
    Column(Modifier.fillMaxSize().background(look.tones.glass0).padding(start = space.gutterX + space.s48, end = space.gutterX + space.s48, top = space.gutterY), Arrangement.spacedBy(space.s12)) {
        Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, Alignment.CenterVertically) {
            Column {
                Words("What do you like?", style = look.type.title)
                Words(offer.count { marked.taste(it) == Marked.MORE }.let { if (it == 0) "Press OK on what you like. Back when you are done." else "$it chosen. Back when you are done." }, color = look.tones.ink2)
            }
            Button("Done", { acts.tv.sheets.close("ask") }, Modifier.focusName("ask/done"), Weight.PRIMARY)
        }
        LazyVerticalGrid(
            GridCells.Fixed(6), Modifier.fillMaxSize(), contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(space.s16), verticalArrangement = Arrangement.spacedBy(space.s16),
        ) {
            itemsIndexed(offer, key = { _, c -> c.key }) { i, c ->
                val on = marked.taste(c) == Marked.MORE
                Column(Modifier.width(112.dp)) {
                    Pressable({ acts.likes(c, !on) }, Modifier.focusName("ask/${c.key}", begins = i == 0), radius = space.tube, lift = true, says = c.title) {
                        Poster(c, 112.dp)
                        if (on) Box(Modifier.align(Alignment.TopEnd).padding(space.s8).size(28.dp).background(look.tones.focus, CircleShape), Alignment.Center) { Drawing(Icon.THUMB, size = 16.dp, color = look.tones.onFocus) }
                    }
                    Words(c.title, Modifier.padding(top = space.s4), look.type.small)
                }
            }
        }
    }
}

