package tallylamp.tv.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/** Parts of one page beside each other: seasons, days, kinds of answers. The one with focus is the one shown, so no press is needed to look. */
@Composable
fun Tabs(names: List<String>, at: Int, onChange: (Int) -> Unit, modifier: Modifier = Modifier, side: Dp = 0.dp, onHold: ((Int) -> Unit)? = null) {
    val tones = look.tones
    val chosen = remember { FocusRequester() } // coming in from above or below leads to the one that is shown, and changes nothing
    val state = rememberLazyListState()
    LaunchedEffect(at) { if (state.layoutInfo.visibleItemsInfo.none { it.index == at && it.offset + it.size <= state.layoutInfo.viewportEndOffset }) state.scrollToItem(at) }
    // The ring of the first and of the last needs room at the ends; where the page gives none the row reaches that far out, so that its first word stays in line with what is above it.
    val room = look.space.ringRoom
    val edge = maxOf(side, room)
    LazyRow(
        modifier.offset(x = side - edge).fades(state).focusRestorer(chosen).focusGroup(), state,
        contentPadding = PaddingValues(horizontal = edge, vertical = room), horizontalArrangement = Arrangement.spacedBy(look.space.s4),
    ) {
        itemsIndexed(names) { i, name ->
            // A tab has a name for the focus as everything else does: without one the ring counted as still on a row of the list, and was taken from the tabs as that row left with the change of tab.
            Pressable({ onChange(i) }, (if (i == at) Modifier.focusRequester(chosen) else Modifier).focusName("tab/$i").onFocusChanged { if (it.isFocused && i != at) onChange(i) }, onHold = onHold?.let { { it(i) } }) { focused ->
                Column(Modifier.padding(horizontal = look.space.s12, vertical = look.space.s8), horizontalAlignment = Alignment.CenterHorizontally) {
                    Words(name, style = look.type.label, color = if (focused || i == at) tones.ink1 else tones.ink2)
                    Box(Modifier.padding(top = look.space.s4).width(20.dp).height(2.dp).background(if (i == at) tones.focus else tones.glass0.copy(alpha = 0f)))
                }
            }
        }
    }
}

/** Where a row goes on beyond its edge it fades there: a name that ends in the middle of a letter looks broken. */
private fun Modifier.fades(state: LazyListState) = graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }.drawWithContent {
    drawContent()
    val wide = 40.dp.toPx()
    if (state.canScrollForward) drawRect(Brush.horizontalGradient(listOf(Color.Black, Color.Transparent), size.width - wide, size.width), Offset(size.width - wide, 0f), Size(wide, size.height), blendMode = BlendMode.DstIn)
    if (state.canScrollBackward) drawRect(Brush.horizontalGradient(listOf(Color.Transparent, Color.Black), 0f, wide), size = Size(wide, size.height), blendMode = BlendMode.DstIn)
}
