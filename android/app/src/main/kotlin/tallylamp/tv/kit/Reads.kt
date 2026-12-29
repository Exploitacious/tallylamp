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
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.look.look

/** What a sheet asks the house as it opens. Until [value] is here [NotYet] stands in its place; [no] is why the last asking brought nothing, for as long as that is so. */
@Stable
class Read<T : Any>(val value: T?, val no: Failed?, val asks: Boolean, val again: () -> Unit)

/**
 * Asks once for each of [keys], and goes on asking by itself while nobody answers: a house that starts anew is back in half a minute, and whoever has the sheet open need not know that. What was answered stays.
 * [ask] gives null while there is nothing to ask for yet. [anew]: asked again when it moves on, with what is here standing until the new answer is.
 */
@Composable
fun <T : Any> rememberRead(vararg keys: Any?, anew: Int = 0, ask: suspend () -> Said<T>?): Read<T> {
    var pressed by remember(*keys) { mutableIntStateOf(0) }
    var asks by remember(*keys) { mutableStateOf(true) }
    var value by remember(*keys) { mutableStateOf<T?>(null) }
    var no by remember(*keys) { mutableStateOf<Failed?>(null) }
    produceState(Unit, *keys, pressed, anew) {
        while (true) {
            asks = true
            val new = ask()
            if (new is Good) value = new.value
            no = new as? Failed
            asks = false
            if (no !is Failed.Unreachable) break
            delay(AGAIN)
        }
    }
    return Read(value, no, asks) { pressed++ }
}

/** Milliseconds before the server is asked again for what it did not answer. */
internal const val AGAIN = 4000L

/**
 * In place of what a sheet is about, for as long as that is not here: a word while it is on its way, then the house's own sentence with a way to ask again where it says no or nothing. A way out stands
 * under the ring in both: a sheet with no place for the ring looks as if the remote had died. What waits is named so that the ring goes to where the sheet begins when the content comes ([WAITING]).
 */
@Composable
fun NotYet(of: Read<*>) {
    val tv = LocalTv.current
    val out: () -> Unit = { tv.sheets.close() }
    val no = of.no ?: return SheetWaiting(close = out)
    Words(no.say, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), color = look.tones.ink2, lines = 4)
    // Named apart from the row that waited: whoever stood on its Close is taken to Try again, which is what the failure asks for.
    ListRow("Try again", of.again, Modifier.focusName("read/again", begins = true), if (of.asks) "Trying now" else "It also retries by itself".takeIf { no is Failed.Unreachable }.orEmpty(), icon = Icon.REFRESH)
    ListRow("Close", out, Modifier.focusName("read/close"))
}
