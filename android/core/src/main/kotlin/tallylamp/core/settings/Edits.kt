package tallylamp.core.settings

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

/** What a page knows of something the house keeps: it is being asked for, it cannot be had ([why]), or it is here ([value]). */
data class Known<T : Any>(val value: T? = null, val why: String = "")

/**
 * Something the house keeps that is changed from here, such as how long before a program recordings begin. A change is seen at once. They are saved one after the other, each on top of what the house
 * last answered, so that a second one does not take back the first, and one that the house refuses is taken back alone. It lives on one thread, as the pages do.
 */
class Edits<T : Any>(private val ask: suspend () -> Answer<T>, private val save: suspend (T) -> Answer<T>) {
    private val said = MutableStateFlow(Known<T>())
    val state: StateFlow<Known<T>> = said.asStateFlow()

    private var there: T? = null
    private val waiting = ArrayDeque<(T) -> T>()
    private val turns = Mutex()

    private fun shows(why: String = "") {
        said.value = Known(there?.let { waiting.fold(it) { v, change -> change(v) } }, why)
    }

    /** Asks the house, the first time and again after it could not say. */
    suspend fun asks() {
        shows() // without the last "why": it is being asked
        when (val a = ask()) {
            is Good -> {
                there = a.value
                shows()
            }
            is Failed -> shows(a.say)
        }
    }

    /** Sees [change] at once and saves it. Returns what the house said against it, or null. */
    suspend fun change(change: (T) -> T): Failed? {
        if (there == null) return null // nobody changes what is not here
        waiting.addLast(change)
        shows()
        return turns.withLock {
            val next = waiting.first()
            val answer = save(next(checkNotNull(there)))
            waiting.removeFirst()
            if (answer is Good) there = answer.value
            shows()
            answer as? Failed
        }
    }
}
