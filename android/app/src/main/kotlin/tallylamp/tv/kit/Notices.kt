package tallylamp.tv.kit

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.speaksOf
import tallylamp.core.words.Say
import tallylamp.tv.frame.offTheCaptions
import tallylamp.tv.look.look

/**
 * One sentence in passing, and with it perhaps one thing to do, such as Undo: a person has six seconds for it, and gets there with Down from the end of a page. It never takes focus by
 * itself. A sentence and its Undo stand only while what they speak of is as they say ([heard]).
 */
@Stable
class Notices(private val scope: CoroutineScope) {
    class Notice(
        val id: Long, val say: String, val kind: Kind, val action: String?, val onAction: () -> Unit, /** What it stands for is done when nobody took it back. */ val gone: () -> Unit,
        /** What it speaks of, as the house names a change (tallylamp.core.house.speaksOf): "recordings", "favorites/c:1". */
        val about: List<String> = emptyList(),
        /** Asked when there is news of that: null while it is as it was, "" once it is gone, else what is said of the change. Without one any news of it is enough. */
        val moved: (suspend () -> String?)? = null,
        /** It ended for that, and not by its time: what waited to be done is not done. */
        val lost: (String) -> Unit = {},
        /** News of any of these ends it without asking [moved], which has no way to see them. */
        val ends: List<String> = emptyList(),
    )
    enum class Kind { INFO, GOOD, WARN }

    var now by mutableStateOf<Notice?>(null)
        private set

    /** The button of the notice has focus. The page has none meanwhile, and gets it back where it was. */
    var held by mutableStateOf(false)
        private set
    private var offered = 0L
    private var leaving: Job? = null
    internal val button = FocusRequester()

    /**
     * The first Down after something was taken away. False when there is nothing to take back, or it was offered already. A page whose keys are not Compose's focus, such as the guide, asks this
     * itself, and says [lets] with the next key.
     */
    internal fun offers(): Boolean {
        val n = now?.takeIf { it.action == UNDO && it.id != offered } ?: return false
        offered = n.id
        held = true
        waits()
        return true
    }

    /** The keys are the page's again. */
    internal fun lets() {
        held = false
        waits()
    }

    private var ids = 0L

    fun say(words: String, kind: Kind = Kind.INFO, about: List<String> = emptyList(), moved: (suspend () -> String?)? = null) = show(words, kind, null, {}, {}, about, moved)

    /** Something was taken away, and is really gone after six seconds. */
    fun undo(words: String, back: () -> Unit, gone: () -> Unit, about: List<String> = emptyList(), moved: (suspend () -> String?)? = null, lost: (String) -> Unit = {}) =
        show(words, Kind.INFO, UNDO, back, gone, about, moved, lost)

    fun show(
        words: String, kind: Kind, action: String?, onAction: () -> Unit, gone: () -> Unit = {}, about: List<String> = emptyList(), moved: (suspend () -> String?)? = null, lost: (String) -> Unit = {},
        ends: List<String> = emptyList(),
    ) {
        if (words.isEmpty()) return // whoever left a PIN pad knows what they did (Failed.LEFT)
        now?.gone?.invoke() // the next one takes its place, and nobody can take that back any more
        held = false // its button goes with it: the page has the ring again where it was, and the new one's time runs
        // A whole sentence, as everywhere in the house, whoever wrote it.
        now = Notice(++ids, Say.sentence(words), kind, action, onAction, gone, about, moved, lost, ends)
        waits()
    }

    /**
     * Something was changed on another screen or by another person, or is read anew: the sentence that speaks of it goes, with its Undo, once it is not so any more. The echo of one's own press reads the
     * same, and leaves it be: the house tells a press of its own only of what is checked here ([Notice.moved]).
     */
    fun heard(what: String, key: String = "") {
        val n = now ?: return
        fun of(all: List<String>) = all.any { speaksOf(it, what, key) }
        if (of(n.ends)) return ends(n.id, "")
        if (!of(n.about)) return
        val moved = n.moved ?: return ends(n.id, "")
        scope.launch { moved()?.let { ends(n.id, it) } }
    }

    private fun ends(id: Long, why: String) {
        val n = now?.takeIf { it.id == id } ?: return
        now = null
        held = false
        leaving?.cancel()
        n.lost(why)
    }

    /** Its time runs here and not in what draws it: what was taken away goes for good also when nobody looks any more. */
    private fun waits() {
        leaving?.cancel()
        val n = now?.takeUnless { held } ?: return // nobody is hurried who has a thumb on it
        leaving = scope.launch {
            delay(if (n.action != null) 6000L else 2500L + n.say.length * 45L)
            leave(n.id)
        }
    }

    /** The app is left. Nobody can take anything back any more, so it is done now: the process may not be there in six seconds. */
    fun finish() {
        now?.let { leave(it.id) }
    }

    fun act() {
        val n = now ?: return
        now = null
        held = false
        n.onAction()
    }

    private fun leave(id: Long) {
        val n = now?.takeIf { it.id == id } ?: return
        now = null
        held = false
        n.gone()
    }

    companion object {
        const val UNDO = "Undo"
    }
}

/**
 * Around a page: the first Down after something was taken away goes to Undo, which would be a long way down otherwise, and the next one is an ordinary Down again. Whoever does not want it
 * is back on the tile they were on with any other key.
 */
fun Modifier.leadsToUndo(notices: Notices): Modifier = onPreviewKeyEvent { e -> e.key == Key.DirectionDown && e.type == KeyEventType.KeyDown && e.nativeKeyEvent.repeatCount == 0 && notices.offers() }

/**
 * What of a screen of [wide] by [high] a sentence may lie in while [over] (a sheet, a question, a pad) lies there: beside it where that is wide enough to read in, else under it or over it, and as the last
 * resort in the strip beside it, narrow as it is. Never on it, because its rows and its foot are what somebody is about to press.
 */
internal fun roomBeside(wide: Float, high: Float, over: Rect?, gutterX: Float, gutterY: Float, gap: Float, narrowest: Float, lowest: Float): Rect {
    val all = Rect(gutterX, gutterY, wide - gutterX, high - gutterY)
    if (over == null) return all
    val beside = Rect(all.left, all.top, minOf(all.right, over.left - gap), all.bottom)
    if (beside.width >= narrowest) return beside
    val under = Rect(all.left, over.bottom + gap, all.right, all.bottom)
    if (under.height >= lowest) return under
    val above = Rect(all.left, all.top, all.right, over.top - gap)
    return if (above.height >= lowest) above else beside
}

/** [over]: what lies on the page that the sentence must keep off, in the root's pixels. */
@Composable
fun NoticeHost(notices: Notices, modifier: Modifier = Modifier, top: Boolean = false, over: Rect? = null) {
    val n = notices.now
    var last by remember { mutableStateOf(n) }
    if (n != null) last = n
    val space = look.space
    // In the room that is left: centered in it, and at its foot, or at its head over the picture.
    var narrow by remember { mutableStateOf(false) }
    Layout({
        AnimatedVisibility(n != null, enter = fadeIn(tween(if (look.move.still) 0 else 120)), exit = fadeOut(tween(if (look.move.still) 0 else 200))) {
            val it = last ?: return@AnimatedVisibility
            Row(
                Modifier.widthIn(max = 620.dp).offTheCaptions().background(look.tones.glass3, RoundedCornerShape(space.control)).padding(horizontal = space.s16, vertical = space.s8),
                Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
            ) {
                if (it.kind == Notices.Kind.WARN) Drawing(Icon.WARN, size = 18.dp, color = look.tones.warn)
                // Read whole or not at all: your server's own sentences run to three lines, and a cut one loses what to do.
                Words(it.say, Modifier.weight(1f, fill = false).padding(vertical = space.s4), look.type.label, lines = if (narrow) 6 else 4)
                if (it.action != null) {
                    Button(it.action, notices::act, Modifier.focusRequester(notices.button).onPreviewKeyEvent { e ->
                        val leaves = e.key in listOf(Key.DirectionUp, Key.DirectionDown, Key.DirectionLeft, Key.DirectionRight, Key.Back)
                        if (leaves && notices.held && e.type == KeyEventType.KeyDown) notices.lets()
                        leaves
                    }.focusProperties { canFocus = notices.held })
                    if (notices.held) LaunchedEffect(it.id) { notices.button.requestFocus() }
                }
            }
        }
    }, modifier.fillMaxSize()) { all, constraints ->
        val free = roomBeside(constraints.maxWidth.toFloat(), constraints.maxHeight.toFloat(), over, space.gutterX.toPx(), space.gutterY.toPx(), space.s12.toPx(), 220.dp.toPx(), 64.dp.toPx())
        narrow = free.width < 360.dp.toPx()
        val made = all.map { it.measure(Constraints(maxWidth = free.width.toInt().coerceAtLeast(0))) }
        layout(constraints.maxWidth, constraints.maxHeight) {
            made.forEach { it.place((free.left + (free.width - it.width) / 2).toInt(), (if (top) free.top else free.bottom - it.height).toInt()) }
        }
    }
}
