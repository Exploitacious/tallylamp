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
import kotlinx.coroutines.delay
import tallylamp.tv.look.look

/**
 * One sentence in passing, and with it perhaps one thing to do, such as Undo: a person has six seconds for it, and gets there with Down from the end of a page. It never takes focus by
 * itself.
 */
@Stable
class Notices {
    class Notice(val id: Long, val say: String, val kind: Kind, val action: String?, val onAction: () -> Unit, /** What it stands for is done when nobody took it back. */ val gone: () -> Unit)
    enum class Kind { INFO, GOOD, WARN }

    var now by mutableStateOf<Notice?>(null)
        private set

    /** The button of the notice has focus. The page has none meanwhile, and gets it back where it was. */
    var held by mutableStateOf(false)
        internal set
    private var offered = 0L
    internal val button = FocusRequester()

    /**
     * The first Down after something was taken away. False when there is nothing to take back, or it was offered already. A page whose keys are not Compose's focus, such as the guide, asks this
     * itself, and says [lets] with the next key.
     */
    internal fun offers(): Boolean {
        val n = now?.takeIf { it.action == UNDO && it.id != offered } ?: return false
        offered = n.id
        held = true
        return true
    }

    /** The keys are the page's again. */
    internal fun lets() {
        held = false
    }

    private var ids = 0L

    fun say(words: String, kind: Kind = Kind.INFO) = show(words, kind, null, {}, {})

    /** Something was taken away, and is really gone after six seconds. */
    fun undo(words: String, back: () -> Unit, gone: () -> Unit) = show(words, Kind.INFO, UNDO, back, gone)

    fun show(words: String, kind: Kind, action: String?, onAction: () -> Unit, gone: () -> Unit = {}) {
        now?.gone?.invoke() // the next one takes its place, and nobody can take that back any more
        // A whole sentence, as everywhere in the house, whoever wrote it.
        now = Notice(++ids, if (words.isEmpty() || words.last() in ".!?") words else "$words.", kind, action, onAction, gone)
    }

    fun act() {
        val n = now ?: return
        now = null
        held = false
        n.onAction()
    }

    internal fun leave(id: Long) {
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
fun NoticeHost(notices: Notices, modifier: Modifier = Modifier, top: Boolean = false) {
    val n = notices.now
    var last by remember { mutableStateOf(n) }
    if (n != null) last = n
    LaunchedEffect(n?.id, notices.held) {
        if (n == null || notices.held) return@LaunchedEffect // nobody is hurried who has a thumb on it
        delay(if (n.action != null) 6000L else 2500L + n.say.length * 45L)
        notices.leave(n.id)
    }
    val space = look.space
    Box(modifier.fillMaxSize().padding(horizontal = space.gutterX, vertical = space.gutterY), if (top) Alignment.TopCenter else Alignment.BottomCenter) {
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
