package tallylamp.tv.cards

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import tallylamp.core.wire.LockOpen
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

/**
 * One question to the house and its last answer, which outlives the page: whoever comes back sees what was there in the first frame, and the new answer when it is here. [stale] says that the
 * answer is not good any more; it is asked again by whoever shows it, and by nobody when nobody does.
 */
class Asked<T : Any>(private val scope: CoroutineScope, private val ask: suspend () -> Answer<T>) {
    private val last = MutableStateFlow<T?>(null)
    val value: StateFlow<T?> = last.asStateFlow()

    /** Why the last question had no answer. What was known before is still shown. */
    private val failed = MutableStateFlow<Failed?>(null)
    val no: StateFlow<Failed?> = failed.asStateFlow()

    private val turns = MutableStateFlow(1)
    private var answered = 0
    private var job: Job? = null

    /** Asks, unless the answer that is here is good or on its way. */
    fun want() {
        val turn = turns.value
        if (answered == turn || job?.isActive == true) return
        job = scope.launch {
            when (val it = ask()) {
                is Good -> {
                    answered = turn
                    failed.value = null
                    last.value = it.value
                }
                is Failed -> failed.value = it
            }
            job = null
            if (turns.value != turn && failed.value == null) want() // it was not good any more before it was here
        }
    }

    fun stale() = turns.update { it + 1 }

    /**
     * What a PIN had opened has shut: an answer that named any of it is not shown any more, not for a moment, and is asked for anew. By the words of the answer, which a data class writes out with every
     * card's lock in them: a title that reads like it only costs one more question. [all]: the answer does not say which of it was locked.
     */
    fun forgetsOpened(all: Boolean = false) {
        if (!all && last.value?.toString()?.contains("lock=$LockOpen") != true) return
        last.value = null
        stale()
    }

    /** The answer came another way. */
    fun came(value: T) {
        answered = turns.value
        failed.value = null
        last.value = value
    }

    /** What was here last time, before anybody has been asked. */
    fun remembers(value: T) {
        if (last.value == null) last.value = value
    }

    /** What is known now, and the question on its way when that is not good any more. Null as long as nothing is known. */
    @Composable
    fun now(): T? = key(this) { // a page may ask something else at the same place, and collectAsState would go on saying the last answer to the other question for a moment
        val turn by turns.collectAsState()
        LaunchedEffect(this, turn) { want() }
        // Nobody answered: it is asked again for as long as somebody looks at it, and not only when they press.
        val why by failed.collectAsState()
        if (why is Failed.Unreachable) LaunchedEffect(this, why) {
            delay(5.seconds)
            stale()
        }
        last.collectAsState().value
    }

    /** Why there is no answer, of this very question. */
    @Composable
    fun why(): Failed? = key(this) { failed.collectAsState().value }
}
