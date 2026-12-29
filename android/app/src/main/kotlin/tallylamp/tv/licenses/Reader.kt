package tallylamp.tv.licenses

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.settings.All
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** A long text over everything, to be read with two keys. [end]: it begins at its end, where the newest stands. */
@Composable
internal fun Reader(title: String, text: String?, end: Boolean = false) {
    val tv = LocalTv.current
    val space = look.space
    val state = rememberLazyListState()
    val scope = rememberCoroutineScope()
    // In paragraphs, of which only those in sight are laid out: the notices of the server have thousands of lines.
    val parts = remember(text) { text?.split(Regex("\n{2,}"))?.flatMap { p -> p.lines().chunked(LINES).map { it.joinToString("\n") } }.orEmpty() }
    LaunchedEffect(parts) { if (end && parts.isNotEmpty()) state.scrollToItem(parts.lastIndex) }
    Box(
        Modifier.fillMaxSize().background(look.tones.glass0).onPreviewKeyEvent { e ->
            val by = when (e.key) {
                Key.DirectionDown -> 0.55f
                Key.DirectionUp -> -0.55f
                Key.DirectionRight, Key.PageDown, Key.ChannelDown -> 0.9f
                Key.DirectionLeft, Key.PageUp, Key.ChannelUp -> -0.9f
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) scope.launch {
                val far = state.layoutInfo.viewportSize.height * by
                if (e.nativeKeyEvent.repeatCount > 0 || tv.settings.now[All.Look.still]) state.scrollBy(far) else state.animateScrollBy(far)
            }
            true
        },
    ) {
        Column(Modifier.fillMaxSize().padding(horizontal = space.gutterX + space.s24).padding(top = space.gutterY)) {
            Row(Modifier.fillMaxWidth().padding(bottom = space.s12), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                Words(title, Modifier.weight(1f), look.type.title)
                Pressable({ tv.sheets.close() }, Modifier.focusName("reader", begins = true), ring = false, says = "$title. Press Up or Down to scroll. OK closes it") {
                    Words("Press Up or Down to scroll. OK or Back closes it.", Modifier.padding(space.s4), look.type.small, look.tones.ink2)
                }
            }
            if (text == null) Waiting() else LazyColumn(Modifier.fillMaxSize(), state, PaddingValues(bottom = 48.dp), verticalArrangement = Arrangement.spacedBy(space.s12)) {
                items(parts) { BasicText(it, Modifier.fillMaxWidth(), look.type.small.copy(color = look.tones.ink1, fontFamily = FontFamily.Monospace)) }
            }
        }
    }
}

private const val LINES = 24
