package tallylamp.tv.kit

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.qr.Qr
import tallylamp.tv.look.look

/** There is nothing here yet, and what to do about it: one sentence that teaches one thing. */
@Composable
fun Empty(title: String, say: String, modifier: Modifier = Modifier, icon: Icon? = null, answer: Answer? = null) {
    Column(modifier.padding(look.space.s24).widthIn(max = 420.dp), Arrangement.spacedBy(look.space.s12)) {
        if (icon != null) Drawing(icon, size = 28.dp, color = look.tones.ink3)
        Words(title, style = look.type.head, lines = 2)
        Words(say, color = look.tones.ink2, lines = 4)
        if (answer != null) Button(answer.label, answer.onPress, Modifier.padding(top = look.space.s8).focusName("empty", begins = true), Weight.PLAIN, answer.icon)
    }
}

/** It did not work: what happened in one sentence, and at most two buttons, the first in focus. Red is the lamp's, so this is no red box. */
@Composable
fun Trouble(say: String, answers: List<Answer>, modifier: Modifier = Modifier, title: String = "", /** What else can be done, by keys that need no button. */ hint: String = "") {
    require(answers.size <= 2) { "nobody chooses between ${answers.size} things to do about a trouble" }
    Column(modifier.widthIn(max = 460.dp), Arrangement.spacedBy(look.space.s16)) {
        if (title.isNotEmpty()) Words(title, style = look.type.head, lines = 2)
        Words(say, style = look.type.body, lines = 4)
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
            answers.forEachIndexed { i, a -> Button(a.label, a.onPress, Modifier.focusName("trouble/$i", begins = i == 0), if (i == 0) Weight.PRIMARY else Weight.PLAIN, a.icon) }
        }
        if (hint.isNotEmpty()) Words(hint, style = look.type.small, color = look.tones.ink2, lines = 2)
    }
}

/** What is there is shown for as long as it takes, and a word only after a moment: nobody sees a flash of "Loading". */
@Composable
fun Waiting(say: String = "Still looking", modifier: Modifier = Modifier) {
    var late by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(400)
        late = true
    }
    Box(modifier.padding(look.space.s24)) { if (late) Words(say, color = look.tones.ink2) }
}

/** An address for a phone's camera. Dark on light in every theme: many phones do not read one the other way round. */
@Composable
fun QrCode(text: String, size: Dp, says: String, modifier: Modifier = Modifier) {
    val code = remember(text) { Qr.of(text) }
    val ink = look.tones.plateLightInk
    Box(modifier.size(size).background(look.tones.plateLight, RoundedCornerShape(look.space.tubeSmall)).semantics { contentDescription = says }) {
        if (code != null) Canvas(Modifier.fillMaxSize()) {
            val dot = this.size.width / (code.size + 2 * QUIET)
            for ((y, row) in code.withIndex()) {
                var x = 0
                while (x < row.size) { // in runs, so that no seams show between two dark squares
                    var end = x
                    while (end < row.size && row[end]) end++
                    if (end > x) drawRect(ink, Offset((x + QUIET) * dot, (y + QUIET) * dot), Size((end - x) * dot + 0.5f, dot + 0.5f))
                    x = end + 1
                }
            }
        }
    }
}

/** Squares a camera needs free around it. */
private const val QUIET = 3
