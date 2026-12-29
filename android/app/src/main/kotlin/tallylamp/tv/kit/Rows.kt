package tallylamp.tv.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.ui.layout.SubcomposeLayout
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Constraints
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
    /** What is chosen, at the right or under the name ([NameAndValue]). */
    end: String = "",
    subLines: Int = 2,
    /** Both are given the color of quiet words, which is another one while the row has focus. */
    before: @Composable (RowScope.(Color) -> Unit)? = null,
    after: @Composable (RowScope.(Color) -> Unit)? = null,
) {
    val tones = look.tones
    val space = look.space
    Pressable(onPress, modifier.fillMaxWidth(), onHold, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(space.control))
                .heightIn(min = space.menuRow).padding(horizontal = space.s12, vertical = space.s8),
            Arrangement.spacedBy(space.s12), Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else tones.ink1
            val quiet = if (focused) tones.onFocus else tones.ink2
            before?.invoke(this, quiet)
            if (icon != null) Drawing(icon, size = 18.dp, color = ink)
            NameAndValue(title, end, ink, quiet, Modifier.weight(1f), sub, subLines)
            if (chosen) Drawing(Icon.CHECK, size = 16.dp, color = ink)
            after?.invoke(this, quiet)
        }
    }
}

/** How wide what is chosen may be beside its name. */
private val VALUE_MOST = 160.dp

/**
 * A name, a quieter line under it, and what is chosen. The name has two lines, and the value stands at the right in two lines at most. A value that needs more, or that would leave the name no room
 * for its two lines or its longest word, stands under the name instead: nothing of a name or a choice is cut off.
 */
@Composable
fun NameAndValue(name: String, value: String, ink: Color, quiet: Color, modifier: Modifier = Modifier, sub: String = "", subLines: Int = 2) {
    val type = look.type
    val gap = look.space.s12
    val measurer = rememberTextMeasurer()
    SubcomposeLayout(modifier) { constraints ->
        val wide = constraints.maxWidth
        val free = constraints.copy(minWidth = 0, minHeight = 0, maxHeight = Constraints.Infinity)
        val most = minOf(VALUE_MOST.roundToPx(), wide)
        var besides = 0
        if (value.isNotEmpty()) {
            val choice = measurer.measure(value, type.value, constraints = Constraints(maxWidth = most))
            val left = wide - choice.size.width - gap.roundToPx()
            val words = name.split(' ').all { measurer.measure(it, type.label).size.width <= left } // two lines can also be one word in two halves
            if (choice.lineCount <= 2 && left > 0 && words && measurer.measure(name, type.label, constraints = Constraints(maxWidth = left)).lineCount <= 2) besides = choice.size.width
        }
        val narrow = free.copy(maxWidth = if (besides > 0) wide - besides - gap.roundToPx() else wide)
        val title = subcompose("name") { Words(name, style = type.label, color = ink, lines = 2) }.first().measure(narrow)
        val under = subcompose("sub") { if (sub.isNotEmpty()) Words(sub, style = type.small, color = quiet, lines = subLines) }.firstOrNull()?.measure(narrow)
        // At the right it ends where the row does, also with two lines; under the name both of them begin where the name does.
        val end = if (besides > 0) TextAlign.End else TextAlign.Start
        val chosen = subcompose(end) { if (value.isNotEmpty()) Words(value, style = type.value, color = quiet, lines = 2, align = end) }.firstOrNull()?.measure(free.copy(maxWidth = if (besides > 0) besides else wide))
        val beside = chosen.takeIf { besides > 0 }
        val below = chosen.takeIf { besides == 0 }
        val tall = title.height + (below?.height ?: 0) + (under?.height ?: 0)
        val high = maxOf(tall, beside?.height ?: 0, constraints.minHeight)
        layout(wide, high) {
            var y = (high - tall) / 2
            title.placeRelative(0, y)
            y += title.height
            below?.let {
                it.placeRelative(0, y)
                y += it.height
            }
            under?.placeRelative(0, y)
            beside?.let { it.placeRelative(wide - it.width, (high - it.height) / 2) }
        }
    }
}

/** On or off: OK turns it over. */
@Composable
fun SwitchRow(label: String, on: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier, about: String = "") =
    ListRow(label, { onChange(!on) }, modifier, about, subLines = 14, after = { ink -> SwitchMark(on, inFocus = ink == look.tones.onFocus) }) // what a switch does is read whole, also with large words: the longest takes eight lines in a sheet, and more when large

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
        about, subLines = 3,
        after = { ink ->
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s4), verticalAlignment = Alignment.CenterVertically) {
                Drawing(Icon.LEFT, size = 12.dp, color = ink)
                Words(kind.say(value), style = look.type.value, color = ink)
                Drawing(Icon.RIGHT, size = 12.dp, color = ink)
            }
        },
    )
}

/** The words of what can be chosen, for [ChoiceRow] and [ChoiceList]. */
fun wordsOf(n: Named) = n.label
