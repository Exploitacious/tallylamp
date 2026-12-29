package tallylamp.tv.frame

import android.view.KeyEvent
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.dp
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.watch.STRAY
import tallylamp.core.watch.Shows
import tallylamp.core.watch.isStill
import tallylamp.core.wire.Prompt
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.Words
import tallylamp.tv.look.look
import tallylamp.tv.recordings.here
import tallylamp.tv.remind.ReminderCard
import tallylamp.tv.watch.PromptCard
import tallylamp.tv.watch.StillThere

/**
 * What asks something in the corner by itself: another person who wants the line, a recording that is due, a reminder. There is one at a time, the house's question before a reminder, because that has less
 * time. None of them ever takes a key that was meant for something else: somebody goes to it, and what stands first in it leaves everything as it is.
 *
 * - Over the picture OK or Down goes to it. While the bar is open, Down past its last row.
 * - In the guide and in the lists over the picture, where the arrows move, OK goes to it.
 * - On a page, an arrow to the right or down that leads nowhere else.
 * - For the first moment it hears no key at all: that one was on its way to something else.
 */
@Stable
class CornerDesk(private val tv: Tv) {
    /** Somebody has gone to it: the keys are its own. */
    var entered by mutableStateOf(false)
        private set

    /** Where the card lies, in the root's pixels, for what must not lie on it. */
    var panel by mutableStateOf<Rect?>(null)
        internal set

    private val prompt: Prompt? get() = tv.hub.value?.tuner?.state?.value?.prompt

    /** "Still watching?" lies over everything and takes any key as a yes, so there is nothing to go to. */
    private val asks get() = prompt?.let { !isStill(it) } ?: (tv.reminders.card != null)
    private var since = 0L

    /** Another one stands there. */
    internal fun comes() {
        entered = false
        since = BoxClock.now
    }

    internal fun leaves() {
        entered = false
    }

    /** Goes to it. False when there is nothing to go to. */
    internal fun enters(): Boolean {
        if (!asks || entered || !tv.isShown) return false
        entered = true
        return true
    }

    /** How somebody gets to it from where they are, in words that stand in it. */
    internal val way: String get() = when {
        entered -> ""
        tv.keys.place == null -> "Press Right to answer."
        tv.pages.top == Page.Watching && tv.watch.over.shows == Shows.BAR -> "Press Down to answer."
        tv.pages.top == Page.Watching && tv.watch.list == null -> "Press OK or Down to answer."
        else -> "Press OK to answer."
    }

    private val taken = HashSet<Int>()

    /** Sees every key before anything else does. Whoever takes a press takes its release too. */
    internal fun takes(e: KeyEvent): Boolean {
        if (e.action == KeyEvent.ACTION_UP) return taken.remove(e.keyCode)
        if (e.repeatCount > 0) return e.keyCode in taken
        if (!asks || entered || !tv.isShown || tv.sheets.any) return false
        val place = tv.keys.place
        val alone = tv.pages.top == Page.Watching && tv.watch.list == null
        val does = when (e.keyCode) {
            KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER -> place != null && !(alone && tv.watch.over.shows == Shows.BAR)
            KeyEvent.KEYCODE_DPAD_DOWN -> alone && place in setOf(Place.WATCHING, Place.PANEL) && tv.watch.over.shows != Shows.BAR
            // A reminder is sent away with one press from anywhere, because it lies on top. A question of the house is not: Back would say something in the name of whoever pressed it.
            KeyEvent.KEYCODE_BACK -> if (prompt == null) {
                tv.reminders.notNow()
                taken += e.keyCode
                return true
            } else false
            else -> false
        }
        if (!does || BoxClock.now - since < STRAY) return false
        taken += e.keyCode
        return enters()
    }
}

/** What is left of the time, as a ring that runs down. The number in it says how many seconds. */
@Composable
internal fun Ring(left: Float, seconds: Int) {
    val tones = look.tones
    Box(Modifier.size(40.dp), Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val pen = 3.dp.toPx()
            val box = Size(size.width - pen, size.height - pen)
            drawArc(tones.track, 0f, 360f, false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
            drawArc(tones.ink1, -90f, -360f * left.coerceIn(0f, 1f), false, Offset(pen / 2, pen / 2), box, style = Stroke(pen))
        }
        Words("$seconds", style = look.type.label)
    }
}

/** How wide what lies in the corner gets, for what stands in the middle of the picture and has to leave it its room. */
internal val CORNER_WIDE = 400.dp

/** What lies in the corner over everything: glass of its own, so that it is read over a bright picture. */
@Composable
internal fun CornerCard(modifier: Modifier = Modifier, content: @Composable () -> Unit) =
    Box(modifier.widthIn(max = CORNER_WIDE).offTheCaptions().background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(look.space.s16)) { content() }

/** On every page, over everything but what the box itself asks. */
@Composable
internal fun Corner(tv: Tv, hub: Hub) {
    val desk = tv.corner
    // With its times on this clock: the house writes them by its own.
    val prompt = hub.onAir().value.prompt?.let { it.here(tv.keeping.says, System.currentTimeMillis() / 1000) }
    if (prompt != null && isStill(prompt)) return StillThere(prompt)
    val due = tv.reminders.card?.due
    if (prompt == null && (due == null || !tv.isShown)) return
    if (desk.entered) {
        TakesKeys(null, Layer.SHEET + 1) { false }
        BackHandler { if (prompt != null) desk.leaves() else tv.reminders.notNow() }
    }
    // Beside a sheet at the right, and not under it.
    Box(Modifier.fillMaxSize().padding(horizontal = look.space.gutterX, vertical = look.space.gutterY).padding(end = if (tv.sheets.any) look.space.sheetWidth else 0.dp), Alignment.BottomEnd) {
        FocusArea(active = desk.entered, closed = desk.entered) { CornerCard(Modifier.onGloballyPositioned { desk.panel = it.boundsInRoot() }) { if (prompt != null) PromptCard(prompt) else ReminderCard(tv.reminders, due!!, desk.way) } }
        DisposableEffect(Unit) { onDispose { desk.panel = null } }
    }
}
