package tallylamp.core.tune

import kotlin.time.Duration
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** What the parts of a [Tuner] share: its one thread, its clock, and one way to change something, so that the state on the screen is never old. */
internal class Desk(val scope: CoroutineScope, val clock: TuneClock, private val changed: () -> Unit) {
    inline fun act(what: () -> Unit) {
        what()
        publish()
    }

    fun publish() = changed()

    fun later(wait: Duration, what: () -> Unit): Job = scope.launch {
        delay(wait)
        act(what)
    }
}
