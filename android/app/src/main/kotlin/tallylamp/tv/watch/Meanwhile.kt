package tallylamp.tv.watch

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.unit.dp
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Poster
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

// A movie that comes back, or waits to: until its own picture is there it is the title's, and never a black screen.

/** The title's own picture across the screen, dark enough at the lower left for words. Where there is only a poster it stands whole at the right. */
@Composable
private fun OnItsPicture(card: Card, content: @Composable ColumnScope.() -> Unit) = Box(Modifier.fillMaxSize().background(look.tones.glass0)) {
    val glass = look.tones.glass0
    if (card.wide.isNotEmpty()) {
        Art(card.wide, 960.dp, Modifier.fillMaxSize())
        Box(Modifier.fillMaxSize().background(remember(glass) { Brush.horizontalGradient(0f to glass.copy(alpha = 0.92f), 0.45f to glass.copy(alpha = 0.7f), 1f to glass.copy(alpha = 0.15f)) }))
        Box(Modifier.fillMaxSize().background(remember(glass) { Brush.verticalGradient(0.4f to glass.copy(alpha = 0f), 1f to glass.copy(alpha = 0.85f)) }))
    } else if (card.poster.isNotEmpty()) {
        Poster(card, 240.dp, Modifier.align(Alignment.CenterEnd).padding(end = look.space.gutterX * 2))
    }
    Column(Modifier.align(Alignment.BottomStart).padding(horizontal = look.space.gutterX, vertical = look.space.gutterY * 2).widthIn(max = 520.dp), Arrangement.spacedBy(look.space.s12), content = content)
}

/** It is opened anew at its place, and nobody has pressed anything: one quiet line says so. */
@Composable
internal fun BoxScope.ComesBack(card: Card, say: String) = OnItsPicture(card) {
    Words(LocalTv.current.keeping.says.called(card), style = look.type.display, lines = 2)
    Words(say, color = look.tones.ink2, lines = 2)
}

/** What was on when this TV was left, and waits for a word. */
@Composable
internal fun GoOnWith(s: TunerState, left: Card) = OnItsPicture(left) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    Words(tv.keeping.says.called(left), style = look.type.display, lines = 2)
    Words("Saved where you left off.", color = look.tones.ink2)
    Row(Modifier.padding(top = look.space.s8), Arrangement.spacedBy(look.space.s12)) {
        Button("Resume", { hub.tuner.resume() }, Modifier.focusName("left/on", begins = true), Weight.PRIMARY, Icon.PLAY)
        if (s.previous != null || hub.lineup.value != null) Button("Back to live TV", { tv.watch.toTv() }, Modifier.focusName("left/tv"), icon = Icon.TV)
    }
}
