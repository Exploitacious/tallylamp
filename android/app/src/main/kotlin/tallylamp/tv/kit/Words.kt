package tallylamp.tv.kit

import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import tallylamp.tv.look.look

/** Text in one of the styles of the look. What does not fit ends in "…". */
@Composable
fun Words(
    text: String,
    modifier: Modifier = Modifier,
    style: TextStyle = look.type.body,
    color: Color = look.tones.ink1,
    lines: Int = 1,
    align: TextAlign = TextAlign.Unspecified,
) = BasicText(text, modifier, style.copy(color = color, textAlign = align), overflow = TextOverflow.Ellipsis, maxLines = lines)
