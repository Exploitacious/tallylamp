package tallylamp.tv.kit

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInRoot

/**
 * Which thing of a page has focus, by a name of its own, so that it has it again when somebody comes back to the page, also after the page was away and is drawn anew. There is one for
 * each page and each sheet ([FocusArea]); things say their name with [Modifier.focusName].
 */
@Stable
class FocusMemory(private val saved: MutableState<String?>) {
    private class Thing(val requester: FocusRequester, val begins: Boolean) {
        var place: LayoutCoordinates? = null
    }

    internal fun stands(name: String, requester: FocusRequester, at: LayoutCoordinates) {
        here[name]?.takeIf { it.requester === requester }?.place = at
    }

    /** Everything that can have the focus, from the top to the bottom, with how far down it is. */
    internal fun placed(): List<Pair<String, Float>> = here.entries.mapNotNull { (name, it) -> it.place?.takeIf { p -> p.isAttached }?.let { p -> name to p.positionInRoot().y } }.sortedBy { it.second }

    private val here = LinkedHashMap<String, Thing>()

    /** What a page begins with: what says so, or else what came first. The menu at the side is on every page, and none begins with it while anything else may still come. */
    private val first: String? get() {
        val (menu, page) = here.entries.partition { it.key.startsWith(MENU) }
        // Where there is nothing but the menu, it is the entry of the page they are on, and not whoever stands at its top.
        return (page.firstOrNull { it.value.begins } ?: page.firstOrNull() ?: menu.firstOrNull { it.value.begins } ?: menu.firstOrNull())?.key
    }

    /** What of the page itself had focus last, for whoever comes out of the menu. */
    private var page: String? = saved.value?.takeUnless { it.startsWith(MENU) }

    /** From the menu to the page beside it. False when there is nothing of it that had focus. */
    internal fun beside(): Boolean = page?.let(::go) == true || here.keys.firstOrNull { !it.startsWith(MENU) } != null && first?.let(::go) == true

    /** What had focus before a sheet lay over it, or before the page was away: whatever gets focus by itself in between does not count. */
    private var parked: String? = saved.value

    /**
     * Whether anything in here can have focus. While a sheet lies over a page nothing of the page can: Android gives focus to whatever it finds first when the thing that had it is gone, and
     * that must not be something under the sheet.
     */
    var open by mutableStateOf(true)
        internal set

    /** Something of this area has focus now. */
    var alive by mutableStateOf(false)
        internal set

    /** What had it last. */
    val last: String? get() = saved.value

    internal fun comes(name: String, requester: FocusRequester, begins: Boolean) {
        here[name] = Thing(requester, begins)
    }

    /** Unless something else has taken the name over: the next question has a first answer too. */
    internal fun goes(name: String, requester: FocusRequester) {
        if (here[name]?.requester === requester) here.remove(name)
    }

    internal fun has(name: String) {
        saved.value = name
        if (!name.startsWith(MENU)) page = name
    }

    /** Focus is on its way to something by its name. Whatever else it gets into then was not what somebody wanted ([Rail]). */
    internal var goes = false
        private set

    /** False when nothing of that name is on the screen. */
    fun go(name: String): Boolean {
        goes = true
        return try {
            val to = here[name]?.requester
            // A row that has a place of its own to begin at (Modifier.focusRestorer) sends whoever comes in there. Asked a second time they are in it already, and it lets them go where they want.
            // The menu does the same, and there it is right: it is entered at the page somebody is on.
            if (to?.requestFocus() != true) false else last == name || name.startsWith(MENU) || to.requestFocus()
        } finally {
            goes = false
        }
    }

    /** What had focus is gone for good, and this stands in its place: focus goes there, now or when the sheet over this page is closed. */
    fun instead(name: String) {
        saved.value = name
        if (open) go(name) else parked = name
    }

    /** Said as a page is drawn again: not what had the focus as it was left has it now, but this. */
    fun returnsTo(name: String) {
        saved.value = name
        page = name
        parked = name
    }

    internal fun park() {
        parked = last
    }

    /** Back to where it was, or to what a page begins with. A list needs some frames until it is there, so it is tried for a moment. */
    suspend fun comeBack() {
        val to = parked
        parked = null
        for (n in 0 until PATIENCE) {
            withFrameNanos { }
            if (to != null && go(to)) return
            if (to != null && n < GONE_AFTER) continue
            if (to != null && alive) return
            if (n < PATIENCE - 1 && first?.startsWith(MENU) != false && last?.startsWith(MENU) != false) continue
            if (first?.let(::go) == true || alive) return
        }
    }

    private companion object {
        const val PATIENCE = 60

        /** The names of what is in the menu ([Rail]). */
        const val MENU = "rail/"

        /** Frames after which what had focus is taken to be gone for good. */
        const val GONE_AFTER = 8
    }
}

val LocalFocusMemory = compositionLocalOf<FocusMemory?> { null }

/** The name under which the page remembers this. [begins]: focus is here when the page is opened for the first time. */
fun Modifier.focusName(name: String, begins: Boolean = false): Modifier = composed {
    val memory = LocalFocusMemory.current ?: return@composed this
    val requester = remember { FocusRequester() }
    DisposableEffect(memory, name) {
        memory.comes(name, requester, begins)
        onDispose { memory.goes(name, requester) }
    }
    onPlaced { memory.stands(name, requester, it) }.focusRequester(requester).onFocusChanged { if (it.hasFocus) memory.has(name) }
}

/**
 * A page or a sheet, for focus. While it is [active] something in it has focus; it comes back to what had it. [closed]: focus stays inside, as in a sheet that lies over a page.
 */
@Composable
fun FocusArea(modifier: Modifier = Modifier, active: Boolean = true, closed: Boolean = false, content: @Composable BoxScope.() -> Unit) {
    val saved = rememberSaveable { mutableStateOf<String?>(null) }
    val memory = remember { FocusMemory(saved) }
    if (memory.open != active) SideEffect {
        if (!active) memory.park() // before what has focus loses it
        memory.open = active
    }
    CompositionLocalProvider(LocalFocusMemory provides memory) {
        Box(
            modifier.onFocusChanged { memory.alive = it.hasFocus }
                .focusProperties {
                    if (closed) onExit = { cancelFocusChange() }
                }
                .focusGroup(),
            content = content,
        )
    }
    LaunchedEffect(active) { if (active) memory.comeBack() }
    // What had focus is gone, such as faces that make room for a pad: nobody presses a key into nothing.
    LaunchedEffect(active, memory.alive) {
        if (!active || memory.alive) return@LaunchedEffect
        repeat(4) { withFrameNanos { } } // it is on its way to something else, mostly
        memory.comeBack()
    }
}
