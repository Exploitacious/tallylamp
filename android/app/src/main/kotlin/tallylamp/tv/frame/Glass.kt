package tallylamp.tv.frame

import android.view.ViewGroup
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.round
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.zIndex
import tallylamp.player.PictureFrame
import tallylamp.tv.look.look

/**
 * Where the one picture is. There is a single surface for as long as the activity lives; it is moved and made larger or smaller and never made anew, because a new one is black. A page says
 * where it wants it with [PictureSlot]; without one the picture has the whole screen, under whatever the page draws.
 */
@Stable
class PictureRoom {
    private val slots = androidx.compose.runtime.mutableStateListOf<Slot>()

    internal class Slot {
        var rect by mutableStateOf<IntRect?>(null)
    }

    internal fun comes(s: Slot) {
        slots += s
    }

    internal fun goes(s: Slot) {
        slots -= s
    }

    /** Null: the whole screen. */
    internal val rect: IntRect? get() = slots.lastOrNull { it.rect != null }?.rect

    /** What lies over the pictures for a while, in the window's dots, by who says it ([offTheCaptions]). */
    internal val lies = androidx.compose.runtime.mutableStateMapOf<Any, android.graphics.Rect>()
}

val LocalPictureRoom = staticCompositionLocalOf { PictureRoom() }

/**
 * Room for the picture in a page, with the corners of a tube. [content] lies over it, such as the name of a channel that is on its way. [around]: what the page is behind it; null when the
 * page draws something there itself and has left the picture out of it ([leavesOut]).
 */
@Composable
fun PictureSlot(modifier: Modifier = Modifier, radius: Dp = look.space.tubeLarge, around: Color? = look.tones.glass0, content: @Composable BoxScope.() -> Unit = {}) {
    val room = LocalPictureRoom.current
    val slot = remember { PictureRoom.Slot() }
    DisposableEffect(room) {
        room.comes(slot)
        onDispose { room.goes(slot) }
    }
    Box(
        modifier.onGloballyPositioned { at -> slot.rect = at.positionInRoot().round().let { IntRect(it, at.size) } }
            // A surface has square corners, so what is around it is drawn over them.
            .drawBehind {
                if (around == null) return@drawBehind
                val corners = Path().apply {
                    fillType = PathFillType.EvenOdd
                    addRect(Rect(-1f, -1f, size.width + 1, size.height + 1))
                    addRoundRect(RoundRect(0f, 0f, size.width, size.height, CornerRadius(radius.toPx())))
                }
                drawPath(corners, around)
            }
            .border(1.dp, look.tones.line, RoundedCornerShape(radius)),
        content = content,
    )
}

/** This lies over the picture for a while, such as a sentence or a card in the corner: captions that would be under it stand clear of it ([PictureFrame.keeps]). */
@Composable
fun Modifier.offTheCaptions(): Modifier {
    val lies = LocalPictureRoom.current.lies
    val by = remember { Any() }
    DisposableEffect(lies) { onDispose { lies.remove(by) } }
    return onGloballyPositioned { at ->
        val here = at.boundsInWindow().let { android.graphics.Rect(it.left.toInt(), it.top.toInt(), it.right.toInt(), it.bottom.toInt()) }
        // Told only when it has moved: each telling draws the picture anew, and that lays out again what would tell it once more, without end.
        if (lies[by] != here) lies[by] = here
    }
}

/** What is drawn here has a hole with the corners of a tube where [picture] says that the picture is: whatever a page draws lies over it. */
fun Modifier.leavesOut(radius: Dp, picture: Density.(Size) -> Rect?): Modifier = drawWithCache {
    val hole = picture(size)?.let { Path().apply { addRoundRect(RoundRect(it, CornerRadius(radius.toPx()))) } }
    onDrawWithContent { if (hole == null) drawContent() else clipPath(hole, ClipOp.Difference) { this@onDrawWithContent.drawContent() } }
}

/** Draws the surface. [covered]: nothing is on, or the page has no room for it, and it lies under the page's glass. */
@Composable
internal fun PictureGlass(frame: PictureFrame, room: PictureRoom, covered: Boolean) {
    val lies = room.lies.values.toList()
    SideEffect { frame.keeps(lies) }
    AndroidView(
        { frame.also { (it.parent as? ViewGroup)?.removeView(it) } },
        Modifier.zIndex(if (covered) 0f else 2f).layout { measurable, all ->
            val at = room.rect ?: IntRect(IntOffset.Zero, IntSize(all.maxWidth, all.maxHeight))
            val it = measurable.measure(Constraints.fixed(at.width.coerceAtLeast(1), at.height.coerceAtLeast(1)))
            layout(all.maxWidth, all.maxHeight) { it.place(at.topLeft) }
        }.then(Modifier.fillMaxSize()),
    )
}
