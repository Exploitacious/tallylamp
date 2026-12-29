package tallylamp.core.browse

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.Card
import tallylamp.core.wire.Scope

/** What somebody can say about a thing, by the names in which the house says that it was changed (Changed.what). */
enum class Of(val what: String) {
    LISTED("watchlist"),
    SEEN("seen"),
    STAR("favorites"),
    TASTE("taste"),
    HIDDEN("hidden"),

    /** Taken out of Continue watching. */
    FORGOTTEN("progress"),
    FOLLOWED("follows"),
}

/**
 * What was said on this screen, over what the answers of the house say that are on it: a mark is there in the frame of the press, and on every tile of the same thing. An answer that was asked
 * for before it would say otherwise. Compared by what is in it, so a page that shows none of it is not drawn again.
 */
data class Marked(private val said: Map<Pair<Of, String>, String> = emptyMap()) {
    operator fun get(of: Of, key: String): String? = said[of to key]
    fun has(of: Of, key: String, was: Boolean): Boolean = this[of, key]?.let { it == YES } ?: was

    fun listed(c: Card) = has(Of.LISTED, c.titleKey, c.listed)
    fun seen(c: Card) = seen(c.key, c.seen)

    /** A mark on a show or a season is one on every episode in it, until one of them is said to be otherwise. */
    fun seen(key: String, was: Boolean): Boolean = this[Of.SEEN, key]?.let { it == YES } ?: key.split('/').let { p ->
        (if (p.size == 3) this[Of.SEEN, "${p[0]}/${p[1]}"] else null) ?: if (p.size > 1) this[Of.SEEN, p[0]] else null
    }?.let { it == YES } ?: was

    fun star(c: Card) = has(Of.STAR, c.key, c.fav)

    /** "more", "less" or "". */
    fun taste(c: Card): String = this[Of.TASTE, c.titleKey] ?: c.taste

    /** Somebody has just taken it off the page, or said no to it. */
    fun away(c: Card): Boolean = this[Of.HIDDEN, c.key] == YES || said[Of.TASTE to c.titleKey] == LESS || c.about.isNotEmpty() && said[Of.TASTE to c.about] == LESS

    /** In Continue watching a card goes too when its place was forgotten, or it was marked as watched. */
    fun over(c: Card): Boolean = away(c) || said[Of.FORGOTTEN to (c.play?.key ?: c.key)] == YES || said[Of.SEEN to (c.play?.key ?: c.key)] == YES

    internal fun with(of: Of, key: String, value: String?) = Marked(if (value == null) said - (of to key) else said + ((of to key) to value))
    internal fun without(of: Of) = Marked(said.filterKeys { it.first != of })

    companion object {
        const val YES = "yes"
        const val NO = "no"
        const val MORE = "more"
        const val LESS = "less"
        fun of(on: Boolean) = if (on) YES else NO
    }
}

/** Of a list of somebody's own that waits to be deleted, by what the house has [now]: null while it has the [stamp] it was pressed on, "" once it is gone, and else what is said of it. */
fun listMoved(stamp: String, now: Scope?, name: String): String? = when {
    now == null -> ""
    now.stamp == stamp -> null
    else -> "$name was changed meanwhile, so it was not deleted."
}

/**
 * A list that is read anew while somebody works down it: what they have [turned] here keeps its place also where the house no longer names it, so that it can be turned back; the rest is as the house has it
 * now, and what is new stands behind.
 */
fun <T> readAnew(was: List<T>, now: List<T>, turned: Set<String>, key: (T) -> String): List<T> {
    val fresh = now.associateBy(key)
    val had = was.map(key).toSet()
    return was.mapNotNull { fresh[key(it)] ?: it.takeIf { x -> key(x) in turned } } + now.filter { key(it) !in had }
}

/**
 * Marks as they are made: shown at once, told to the house, and taken back with its words when it says no. Two presses on the same thing are told one after the other, so the last one holds.
 */
class Marks(private val scope: CoroutineScope, private val no: (Failed) -> Unit, private val told: (Of) -> Unit) {
    private val now = MutableStateFlow(Marked())
    val all: StateFlow<Marked> = now.asStateFlow()
    private val last = HashMap<Pair<Of, String>, Job>()

    /** Shown at once and not told yet: something that is taken away can be taken back for a moment. */
    fun show(of: Of, key: String, value: String?) = now.update { it.with(of, key, value) }

    /** [yes]: the house has it, and it is still what was said last. Only then is there something to say about it, and something to offer to undo. */
    fun <T> set(of: Of, key: String, value: String, yes: (T) -> Unit = {}, send: suspend () -> Answer<T>) {
        val was = now.value[of, key]
        show(of, key, value)
        tell(of, key, was, yes, send)
    }

    /** What is shown already goes to the house. [was]: what it is again when the house says no. */
    fun <T> tell(of: Of, key: String, was: String?, yes: (T) -> Unit = {}, send: suspend () -> Answer<T>) {
        val before = last[of to key]
        last[of to key] = scope.launch {
            before?.join()
            when (val it = send()) {
                is Good -> {
                    told(of)
                    if (last[of to key] === coroutineContext[Job]) yes(it.value)
                }
                is Failed -> {
                    if (last[of to key] === coroutineContext[Job]) show(of, key, was) // somebody has pressed again since, and that is told next
                    no(it)
                }
            }
            if (last[of to key] === coroutineContext[Job]) last.remove(of to key)
        }
    }

    /** What the house says about these is newer than what was said here: another screen has changed it. */
    fun yields(of: Of) {
        if (last.keys.none { it.first == of }) now.update { it.without(of) }
    }

    fun clear() {
        now.value = Marked()
    }
}
