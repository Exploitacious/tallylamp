package tallylamp.tv.kit

import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import tallylamp.tv.look.look

/** For a test that goes through all pages: told of every text whose last line is cut through, which no "…" says. Null in the hands of people. */
object Clipped {
    @Volatile var hears: ((String) -> Unit)? = null
}

/** Text in one of the styles of the look. What does not fit ends in "…". */
@Composable
fun Words(
    text: String,
    modifier: Modifier = Modifier,
    style: TextStyle = look.type.body,
    color: Color = look.tones.ink1,
    lines: Int = 1,
    align: TextAlign = TextAlign.Unspecified,
) = BasicText(
    text, modifier, style.copy(color = color, textAlign = align), overflow = TextOverflow.Ellipsis, maxLines = lines,
    onTextLayout = Clipped.hears?.let { tell -> { r ->
        // Letters of a tall script may miss a dot or two of the air around them, and nobody sees that.
        if (r.didOverflowHeight && (0 until r.lineCount).none(r::isLineEllipsized) && r.multiParagraph.height - r.size.height > r.multiParagraph.getLineHeight(0) / 5) tell(text)
    } },
)

/** As wide as the widest of [words] in [style]: for a column that has to hold each of them whole, also with large text. */
@Composable
fun widest(style: TextStyle, words: List<String>): Dp {
    val measurer = rememberTextMeasurer()
    val px = words.maxOfOrNull { measurer.measure(it, style, maxLines = 1).size.width } ?: 0
    return with(LocalDensity.current) { px.toDp() } + 1.dp
}
