package tallylamp.tv.kit

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.delay
import tallylamp.core.house.Answer as Said
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.tv.look.look

/** What a sheet asks the house as it opens. Until [value] is here [NotYet] stands in its place; [no] is why it is not, for as long as that is so. */
@Stable
class Read<T : Any>(val value: T?, val no: Failed?, val asks: Boolean, val again: () -> Unit)

/**
 * Asks once for each of [keys], and goes on asking by itself while nobody answers: a house that starts anew is back in half a minute, and whoever has the sheet open need not know that. What was answered stays.
 * [ask] gives null while there is nothing to ask for yet.
 */
@Composable
fun <T : Any> rememberRead(vararg keys: Any?, ask: suspend () -> Said<T>?): Read<T> {
    var pressed by remember(*keys) { mutableIntStateOf(0) }
    var asks by remember(*keys) { mutableStateOf(true) }
    val said = remember(*keys) { mutableStateOf<Said<T>?>(null) }
    produceState(Unit, *keys, pressed) {
        while (true) {
            asks = true
            said.value = ask()
            asks = false
            if (said.value !is Failed.Unreachable) break
            delay(AGAIN)
        }
    }
    val it = said.value
    return Read((it as? Good)?.value, it as? Failed, asks) { pressed++ }
}

private const val AGAIN = 4000L

/** In place of what a sheet is about, for as long as that is not here: nothing at first, then a word, and the house's own sentence with a way to ask again where it says no or nothing. */
@Composable
fun NotYet(of: Read<*>) {
    val no = of.no ?: return Waiting()
    Words(no.say, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), color = look.tones.ink2, lines = 4)
    ListRow("Try again", of.again, Modifier.focusName("read/again", begins = true), if (of.asks) "It is asked now" else "It is asked again by itself, too".takeIf { no is Failed.Unreachable }.orEmpty(), icon = Icon.REFRESH)
}
