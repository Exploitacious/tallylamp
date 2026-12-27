package tallylamp.tv.kit

import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalFocusManager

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
