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
    private var ids = 0L

    /** Gives focus to what can be done about it, for a page whose keys are not Compose's focus. */
    val doing = FocusRequester()

    /** False on such a page: Android gives focus to whatever can have it, and then a ring would stand on something the keys are not with. */
    var reachable by mutableStateOf(true)

    fun say(words: String, kind: Kind = Kind.INFO) = show(words, kind, null, {}, {})

    /** Something was taken away, and is really gone after six seconds. */
    fun undo(words: String, back: () -> Unit, gone: () -> Unit) = show(words, Kind.INFO, "Undo", back, gone)

    fun show(words: String, kind: Kind, action: String?, onAction: () -> Unit, gone: () -> Unit = {}) {
        now?.gone?.invoke() // the next one takes its place, and nobody can take that back any more
        now = Notice(++ids, words, kind, action, onAction, gone)
    }

    fun act() {
        val n = now ?: return
        now = null
        n.onAction()
    }

    internal fun leave(id: Long) {
        val n = now?.takeIf { it.id == id } ?: return
        now = null
        n.gone()
    }
}

@Composable
fun NoticeHost(notices: Notices, modifier: Modifier = Modifier, top: Boolean = false) {
    val n = notices.now
    var last by remember { mutableStateOf(n) }
    if (n != null) last = n
    LaunchedEffect(n?.id) {
        if (n == null) return@LaunchedEffect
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
                if (it.action != null) Button(it.action, notices::act, Modifier.focusProperties { canFocus = notices.reachable }.focusRequester(notices.doing))
            }
        }
    }
}
