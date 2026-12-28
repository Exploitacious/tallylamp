package tallylamp.tv.kit

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.tv.box.Tv
import tallylamp.tv.look.look
import kotlinx.coroutines.launch

/**
 * What somebody typed, on its way to the server. The form stands, with what was typed and the ring, until the server has said yes; what it says instead is said in the form, and the same can be sent again.
 * The request goes on when the form is left, and then a no is said in passing.
 */
@Stable
class Sending(private val tv: Tv) {
    var busy by mutableStateOf(false)
        private set

    /** Why the last one was not taken, or why nothing was sent; empty while nothing is wrong. */
    var no by mutableStateOf("")

    internal var stands = true

    /** What was said was said of what stood there: once somebody types something else it says nothing about it. */
    fun typed() {
        no = ""
    }

    fun <T> send(what: suspend () -> Answer<T>, yes: (T) -> Unit) {
        if (busy) return
        busy = true
        no = ""
        tv.scope.launch {
            val answer = what()
            busy = false
            when (answer) {
                is Good -> yes(answer.value)
                // Whoever left a PIN pad knows what they did, and there is nothing to say (Failed.LEFT).
                is Failed -> if (stands) no = answer.say else tv.notices.say(answer.say, Notices.Kind.WARN)
            }
        }
    }
}

@Composable
fun rememberSending(tv: Tv): Sending {
    val it = remember { Sending(tv) }
    DisposableEffect(it) { onDispose { it.stands = false } }
    return it
}

/** Where a form says what became of what it sent. */
@Composable
fun Sent(sending: Sending) {
    val say = if (sending.busy) "Saving…" else sending.no
    if (say.isNotEmpty()) Words(say, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), look.type.small, if (sending.busy) look.tones.ink2 else look.tones.warn, lines = 4)
}
