package tallylamp.tv.kit

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/**
 * Whatever can be pressed. It has focus visibly, by a light ring with a gap, and [lift] makes it a little larger; [onHold] is what holding OK does, everywhere the menu of the thing. [content] is
 * told whether it has focus.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Pressable(
    onPress: () -> Unit,
    modifier: Modifier = Modifier,
    onHold: (() -> Unit)? = null,
    radius: Dp = look.space.control,
    lift: Boolean = false,
    ring: Boolean = true,
    /** For a screen reader, where what is drawn does not say it. */
    says: String? = null,
    align: Alignment = Alignment.TopStart,
    content: @Composable BoxScope.(Boolean) -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val area = LocalFocusMemory.current
    val size by animateFloatAsState(if (focused && lift) look.move.lift else 1f, look.move.quick(), label = "lift")
    Box(
        modifier
            .graphicsLayer { scaleX = size; scaleY = size }
            .onFocusChanged { focused = it.isFocused }
            .then(if (ring) Modifier.ring(focused, radius) else Modifier.rim(focused))
            // Also after somebody has used a mouse or an air remote: Android then thinks of a touch screen, where buttons have no focus.
            .focusProperties { canFocus = area?.open != false }
            .combinedClickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button, onLongClick = onHold, onClick = onPress)
            // The menu key does what holding OK does, for the remotes that have one.
            .then(if (onHold == null) Modifier else Modifier.onKeyEvent { e -> (e.key == Key.Menu).also { if (it && e.type == KeyEventType.KeyDown && e.nativeKeyEvent.repeatCount == 0) onHold() } })
            .then(if (says != null) Modifier.semantics { contentDescription = says } else Modifier),
        align,
    ) { content(focused) }
}

/** Over the picture the ring, or the lit row, needs dark around it too: on a white one a pale color of focus is lost. */
@Composable
private fun Modifier.rim(on: Boolean): Modifier {
    val dark = LocalUnder.current
    if (!on || dark == null) return this
    return drawBehind {
        val out = 5.dp.toPx() // as far as a ring reaches
        under(dark, 0f, -out, size.width, size.height + out, side = out)
    }
}

/** The ring lies outside of what it is around, with a gap, so that a light tile has it as visibly as a dark one. */
@Composable
fun Modifier.ring(on: Boolean, radius: Dp, color: Color = look.tones.focus): Modifier {
    val gap = look.space.ringGap
    val wide = look.space.ring
    return rim(on).drawWithContent {
        drawContent()
        if (!on) return@drawWithContent
        val out = (gap + wide / 2).toPx()
        drawRoundRect(color, Offset(-out, -out), Size(size.width + 2 * out, size.height + 2 * out), CornerRadius(radius.toPx() + out), Stroke(wide.toPx()))
    }
}
