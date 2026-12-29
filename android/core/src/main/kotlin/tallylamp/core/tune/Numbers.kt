package tallylamp.core.tune

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.Card

/**
 * A channel's number as it is typed. All of it is here, from the first digit to the channel: whoever reads the keys only says which digit
 * was pressed. The house says what the digits can still become, that is shown, and the first of it is taken after a moment, or with OK.
 */
internal class Numbers(private val desk: Desk, private val house: TuneHouse, private val tune: (Card) -> Unit, private val say: (String) -> Unit) {
    var typed: Typed? = null
        private set
    private var asking: Job? = null
    private var timer: Job? = null

    fun digit(d: Int) {
        val had = typed?.takeUnless { it.none }?.digits.orEmpty()
        if (had.isEmpty() && d == 0 || had.length >= LONGEST) return // no channel begins with 0, and none goes on after this
        look(had + d)
        if (had.length + 1 == LONGEST) take()
    }

    fun erase() {
        val digits = typed?.digits?.dropLast(1).orEmpty()
        clear()
        if (digits.isNotEmpty()) look(digits)
    }

    fun clear() {
        asking?.cancel()
        timer?.cancel()
        typed = null
    }

    fun take() {
        val now = typed ?: return
        timer?.cancel()
        val asked = asking
        if (asked?.isActive == true) { // the house has not answered yet
            timer = desk.scope.launch {
                asked.join()
                desk.act { if (typed?.digits == now.digits) take() }
            }
            return
        }
        val hit = now.matches.firstOrNull()
        if (hit != null) {
            clear()
            tune(hit)
        } else {
            typed = now.copy(none = true)
            timer = desk.later(WAIT) { clear() }
        }
    }

    private fun look(digits: String) {
        typed = Typed(digits)
        asking?.cancel()
        timer?.cancel()
        asking = desk.scope.launch {
            val answer = house.numbers(digits)
            desk.act {
                if (typed?.digits != digits) return@act
                when (answer) {
                    is Good -> typed = typed?.copy(matches = answer.value)
                    is Failed -> {
                        clear()
                        say(answer.say)
                    }
                }
            }
        }
        timer = desk.later(WAIT) { take() }
    }

    private companion object {
        val WAIT = 1400.milliseconds
        const val LONGEST = 5
    }
}
