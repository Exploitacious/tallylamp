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
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.tv.look.look

/**
 * One sentence in passing, and with it perhaps one thing to do, such as Undo: a person has six seconds for it, and gets there with Down from the end of a page. It never takes focus by
 * itself.
 */
@Stable
class Notices(private val scope: CoroutineScope) {
    class Notice(val id: Long, val say: String, val kind: Kind, val action: String?, val onAction: () -> Unit, /** What it stands for is done when nobody took it back. */ val gone: () -> Unit)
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

    fun say(words: String, kind: Kind = Kind.INFO) = show(words, kind, null, {}, {})

    /** Something was taken away, and is really gone after six seconds. */
    fun undo(words: String, back: () -> Unit, gone: () -> Unit) = show(words, Kind.INFO, UNDO, back, gone)

    fun show(words: String, kind: Kind, action: String?, onAction: () -> Unit, gone: () -> Unit = {}) {
        if (words.isEmpty()) return // whoever left a PIN pad knows what they did (Failed.LEFT)
        now?.gone?.invoke() // the next one takes its place, and nobody can take that back any more
        // A whole sentence, as everywhere in the house, whoever wrote it.
        now = Notice(++ids, if (words.isEmpty() || words.last() in ".!?") words else "$words.", kind, action, onAction, gone)
        waits()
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

@Composable
fun NoticeHost(notices: Notices, modifier: Modifier = Modifier, top: Boolean = false, /** A sheet stands at the right, and what is said in passing beside it: on its title neither could be read. */ aside: Boolean = false) {
    val n = notices.now
    var last by remember { mutableStateOf(n) }
    if (n != null) last = n
    val space = look.space
    Box(modifier.fillMaxSize().padding(end = if (aside) space.sheetWidth + space.gutterX - space.s24 else 0.dp).padding(horizontal = space.gutterX, vertical = space.gutterY), if (top) Alignment.TopCenter else Alignment.BottomCenter) {
        AnimatedVisibility(n != null, enter = fadeIn(tween(if (look.move.still) 0 else 120)), exit = fadeOut(tween(if (look.move.still) 0 else 200))) {
            val it = last ?: return@AnimatedVisibility
            Row(
                Modifier.widthIn(max = 620.dp).background(look.tones.glass3, RoundedCornerShape(space.control)).padding(horizontal = space.s16, vertical = space.s8),
                Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
            ) {
                if (it.kind == Notices.Kind.WARN) Drawing(Icon.WARN, size = 18.dp, color = look.tones.warn)
                Words(it.say, Modifier.weight(1f, fill = false).padding(vertical = space.s4), look.type.label, lines = 2)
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
    }
}
