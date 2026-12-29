package tallylamp.core.settings

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

/** What a page knows of something the house keeps: it is being asked for, it cannot be had ([why], with the server's [code]), or it is here ([value]). */
data class Known<T : Any>(val value: T? = null, val why: String = "", val code: String = "") {
    /** It cannot be had before an adult's PIN: what a page says then, and what OK brings, is another thing than after a failure. */
    val locked get() = code == Failed.SETTINGS_LOCKED
}

/**
 * Something the house keeps that is changed from here, such as how long before a program recordings begin. A change is seen at once. They are saved one after the other, each on top of what the house
 * last answered, so that a second one does not take back the first, and one that the house refuses is taken back alone. It lives on one thread, as the pages do.
 */
class Edits<T : Any>(private val ask: suspend () -> Answer<T>, private val save: suspend (was: T, next: T) -> Answer<T>) {
    private val said = MutableStateFlow(Known<T>())
    val state: StateFlow<Known<T>> = said.asStateFlow()

    private var there: T? = null
    private val waiting = ArrayDeque<(T) -> T>()
    private val turns = Mutex()

    private fun shows(why: String = "", code: String = "") {
        said.value = Known(there?.let { waiting.fold(it) { v, change -> change(v) } }, why, code)
    }

    /**
     * Asks the house, the first time and again after it could not say. [how]: for somebody who pressed for it, so that the PIN pad may come first. Whoever leaves that pad has changed nothing, and what the
     * page said before stands.
     */
    suspend fun asks(how: suspend () -> Answer<T> = ask) {
        val before = said.value
        shows() // without the last "why": it is being asked
        when (val a = how()) {
            is Good -> {
                there = a.value
                shows()
            }
            is Failed -> if (a.code == Failed.LEFT) said.value = before else shows(a.say, a.code)
        }
    }

    /** Sees [change] at once and saves it. Returns what the house said against it, or null. */
    suspend fun change(change: (T) -> T): Failed? {
        if (there == null) return null // nobody changes what is not here
        waiting.addLast(change)
        shows()
        return turns.withLock {
            val was = checkNotNull(there)
            val next = waiting.first()(was)
            // What is chosen already is not written: it may have been set otherwise on another screen meanwhile.
            val answer = if (next == was) Good(was) else save(was, next)
            waiting.removeFirst()
            if (answer is Good) there = answer.value
            shows()
            answer as? Failed
        }
    }
}
