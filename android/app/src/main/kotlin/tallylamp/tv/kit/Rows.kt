package tallylamp.tv.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.unit.dp
import tallylamp.core.settings.Kind
import tallylamp.core.settings.Named
import tallylamp.tv.look.look

/** One line of a list or a menu: words, a quieter line, and what stands before and after them. With focus it has the wash, without a ring. */
@Composable
fun ListRow(
    title: String,
    onPress: () -> Unit,
    modifier: Modifier = Modifier,
    sub: String = "",
    onHold: (() -> Unit)? = null,
    icon: Icon? = null,
    /** It is the one that is on, or was chosen. */
    chosen: Boolean = false,
    /** What stands at the end, in quiet words. */
    end: String = "",
    subLines: Int = 1,
    /** Of the words themselves: with large letters a line of a menu may need two, and one that is cut says nothing. */
    lines: Int = 1,
    /** Both are given the color of quiet words, which is another one while the row has focus. */
    before: @Composable (RowScope.(Color) -> Unit)? = null,
    after: @Composable (RowScope.(Color) -> Unit)? = null,
) {
    val tones = look.tones
    val space = look.space
    Pressable(onPress, modifier.fillMaxWidth(), onHold, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(space.control))
                .heightIn(min = 40.dp).padding(horizontal = space.s12, vertical = space.s8),
            Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else tones.ink1
            val quiet = if (focused) tones.onFocus else tones.ink2
            before?.invoke(this, quiet)
            if (icon != null) Drawing(icon, size = 18.dp, color = ink)
            Column(Modifier.weight(1f)) {
                Words(title, style = look.type.label, color = ink, lines = lines)
                if (sub.isNotEmpty()) Words(sub, style = look.type.small, color = quiet, lines = subLines)
            }
            if (end.isNotEmpty()) Words(end, style = look.type.small, color = quiet)
            if (chosen) Drawing(Icon.CHECK, size = 16.dp, color = ink)
            after?.invoke(this, quiet)
        }
    }
}

/** On or off: OK turns it over. */
@Composable
fun SwitchRow(label: String, on: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier, about: String = "") =
    ListRow(label, { onChange(!on) }, modifier, about, subLines = 2, after = { ink -> SwitchMark(on, inFocus = ink == look.tones.onFocus) })

/** One of several: it says which, and OK opens the list of them ([ChoiceSheet]). */
@Composable
fun ChoiceRow(label: String, value: String, onOpen: () -> Unit, modifier: Modifier = Modifier, about: String = "") =
    ListRow(label, onOpen, modifier, about, end = value, subLines = 2, after = { ink -> Drawing(Icon.RIGHT, size = 14.dp, color = ink) })

/** The list of what there is to choose from. */
@Composable
fun <T> ChoiceList(options: List<T>, chosen: T, say: (T) -> String, onChoose: (T) -> Unit) {
    options.forEachIndexed { i, o ->
        ListRow(say(o), { onChoose(o) }, Modifier.focusName("choice/$i", begins = o == chosen), chosen = o == chosen)
    }
}

/** A number that Left and Right change while the row has focus. What it does is seen at once, so it needs no list. */
@Composable
fun NumberRow(label: String, value: Int, kind: Kind.Number, onChange: (Int) -> Unit, modifier: Modifier = Modifier, about: String = "") {
    fun step(by: Int) = kind.beside(value, by).let { if (it != value) onChange(it) }
    ListRow(
        label, { step(1) },
        modifier.onKeyEvent { e ->
            val by = when (e.key) {
                Key.DirectionLeft -> -1
                Key.DirectionRight -> 1
                else -> return@onKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) step(by)
            true // also at the ends: a key that was held too long must not leave the row
        },
        about, subLines = 2,
        after = { ink ->
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s4), verticalAlignment = Alignment.CenterVertically) {
                Drawing(Icon.LEFT, size = 12.dp, color = ink)
                Words(kind.say(value), style = look.type.label, color = ink)
                Drawing(Icon.RIGHT, size = 12.dp, color = ink)
            }
        },
    )
}

/** The words of what can be chosen, for [ChoiceRow] and [ChoiceList]. */
fun wordsOf(n: Named) = n.label
