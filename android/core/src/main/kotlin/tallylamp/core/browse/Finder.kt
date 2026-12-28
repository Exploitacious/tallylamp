package tallylamp.core.browse

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.orNull
import tallylamp.core.wire.Card
import tallylamp.core.wire.Results

/** What a search asks the house. */
interface FinderHouse {
    suspend fun search(words: String, all: Boolean): Answer<Results>

    /** Channels by the beginning of their number, best first. */
    suspend fun numbers(digits: String): Answer<List<Card>>
}

/**
 * What somebody looks for. Every letter asks at once, because the house answers in milliseconds. What was found stays until something newer is here, so nothing blinks between two letters; an
 * answer that comes late, after a newer one, is thrown away, and on a slow network the letters in between are skipped and not queued.
 */
class Finder(private val scope: CoroutineScope, private val house: FinderHouse, private val titlesFirst: Boolean = false) {
    data class State(
        val words: String = "",
        /** With what was held back: other languages, other countries, hidden channels. */
        val all: Boolean = false,
        val answers: Answers? = null,
        /** What the answers are to. */
        val to: String = "",
        val fixed: String = "",
        val hidden: Int = 0,
        /** It takes long enough to say so. */
        val slow: Boolean = false,
        val no: Failed? = null,
    ) {
        /** The answer to exactly what stands in the field is here. */
        val settled get() = answers != null && to == Looked.clean(words)
        val empty get() = settled && answers!!.top == null && answers.rows.isEmpty()
    }

    private val now = MutableStateFlow(State())
    val state: StateFlow<State> = now.asStateFlow()

    private var turn = 0
    private var shown = 0
    private var flying = 0
    private var again = false
    private var late: Job? = null

    fun type(words: String) {
        if (words == now.value.words) return
        val same = Looked.clean(words) == Looked.clean(now.value.words)
        now.update { it.copy(words = words, all = it.all && same) }
        if (!same) ask()
    }

    /** What was found may name something that has shut since: it goes from the screen, and is asked for again. */
    fun forgets() {
        now.update { it.copy(answers = null, to = "") }
        ask()
    }

    fun everything() {
        now.update { it.copy(all = true) }
        ask()
    }

    fun again() {
        now.update { it.copy(no = null) }
        ask()
    }

    private fun ask() {
        val words = Looked.clean(now.value.words)
        val all = now.value.all
        val mine = ++turn
        if (words.isEmpty()) {
            shown = mine
            calm()
            now.update { it.copy(answers = null, to = "", no = null, fixed = "", hidden = 0) }
            return
        }
        if (flying >= FLYING) {
            again = true
            return
        }
        if (late == null) late = scope.launch {
            delay(SLOW)
            now.update { it.copy(slow = true) }
        }
        flying++
        scope.launch {
            val digits = async { if (words.length <= 5 && words.all { it.isDigit() }) house.numbers(words).orNull().orEmpty() else emptyList() }
            val answer = house.search(words, all)
            val numbers = digits.await()
            flying--
            if (mine >= shown) when (answer) {
                is Good -> {
                    shown = mine
                    now.update { it.copy(answers = Answers.of(answer.value, numbers, words, titlesFirst), to = words, fixed = answer.value.fixed, hidden = answer.value.hidden, no = null) }
                    if (mine == turn) calm()
                }
                is Failed -> if (mine == turn) {
                    now.update { it.copy(no = answer) }
                    calm()
                }
            }
            if (again) {
                again = false
                ask()
            }
        }
    }

    private fun calm() {
        late?.cancel()
        late = null
        now.update { it.copy(slow = false) }
    }

    private companion object {
        /** Two questions on their way are enough. */
        const val FLYING = 2
        const val SLOW = 400L
    }
}
