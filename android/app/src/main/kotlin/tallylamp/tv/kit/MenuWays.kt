package tallylamp.tv.kit

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import tallylamp.tv.look.look

/** Where the parts of a menu begin ([MenuPart]), by their names. */
internal class MenuWays {
    val parts = HashMap<String, LayoutCoordinates>()

    /** The lines at which the menu and each of its parts begin, from the top. */
    private fun starts(memory: FocusMemory): List<String> {
        val all = memory.placed().ifEmpty { return emptyList() }
        return (listOf(all.first()) + parts.values.filter { it.isAttached }.map { it.positionInRoot().y }.sorted().mapNotNull { y -> all.firstOrNull { it.second > y } }).map { it.first }.distinct()
    }

    /** The first line of the next part, or of this one and then of the one before. False when there is no other. */
    fun toPart(memory: FocusMemory, ahead: Boolean): Boolean {
        val starts = starts(memory)
        val order = memory.placed().map { it.first }
        val at = order.indexOf(memory.last)
        val to = if (ahead) starts.firstOrNull { order.indexOf(it) > at } else starts.lastOrNull { order.indexOf(it) < at }
        return to != null && memory.go(to)
    }
}

internal val LocalMenuWays = staticCompositionLocalOf<MenuWays?> { null }

/**
 * A menu can be long, and a thumb goes one line at a time: Up from its first line leads to the last, and Down from that to the first, as in every list of this app, and Left and Right go from part to part. In a short one, which is all in sight,
 * a press too many does nothing: whoever goes up to its beginning does not count. Only where the keys have
 * nothing else to do: a dial, a field and what stands beside each other keep theirs.
 */
internal fun Modifier.goesAround(ways: MenuWays): Modifier = composed {
    val memory = LocalFocusMemory.current ?: return@composed this
    val focus = LocalFocusManager.current
    onKeyEvent { e ->
        val way = when (e.key) {
            Key.DirectionUp -> FocusDirection.Up
            Key.DirectionDown -> FocusDirection.Down
            Key.DirectionLeft -> FocusDirection.Left
            Key.DirectionRight -> FocusDirection.Right
            else -> return@onKeyEvent false
        }
        if (e.type != KeyEventType.KeyDown) return@onKeyEvent false
        if (focus.moveFocus(way)) return@onKeyEvent true
        when (way) {
            // Not with a key that is held: it stops at the end, and nobody runs round and round.
            FocusDirection.Up, FocusDirection.Down -> if (e.nativeKeyEvent.repeatCount == 0) memory.placed().takeIf { it.size > SHORT }?.let { all -> memory.go((if (way == FocusDirection.Up) all.last() else all.first()).first) }
            else -> if (e.nativeKeyEvent.repeatCount == 0) ways.toPart(memory, ahead = way == FocusDirection.Right)
        }
        true
    }
}

/** Lines that a sheet shows at once. */
private const val SHORT = 9

/**
 * A list that scrolls comes to rest with a whole line at its head, where there is room for that: half a line reads as broken. What has the ring is moved by the list first, and this goes on from there.
 * [lines]: where they begin, on the screen.
 */
@Composable
internal fun Modifier.restsOnLines(scroll: ScrollState, lines: () -> List<Float>): Modifier {
    var head by remember { mutableFloatStateOf(0f) }
    val room = with(LocalDensity.current) { look.space.ringRoom.toPx() }
    val now by rememberUpdatedState(lines)
    LaunchedEffect(scroll, room) {
        snapshotFlow { scroll.isScrollInProgress }.collect { moving ->
            if (moving) return@collect
            withFrameNanos { }
            val by = toWholeLine(now().map { it - head }, room, (scroll.maxValue - scroll.value).toFloat())
            // On its own, so that a key that moves the list meanwhile ends this way and not the watching.
            if (by >= 1f) coroutineScope { launch { scroll.animateScrollBy(by) } }
        }
    }
    return onGloballyPositioned { head = it.positionInRoot().y }
}

/** How far a list goes on so that no line is cut at its head. [tops]: where its lines begin, from the head. None where nothing is above, or where there is not [left] enough to go. */
internal fun toWholeLine(tops: List<Float>, room: Float, left: Float): Float {
    if (tops.none { it < 0f }) return 0f
    val by = (tops.filter { it >= 0f }.minOrNull() ?: return 0f) - room
    return if (by > 0f && by <= left) by else 0f
}
