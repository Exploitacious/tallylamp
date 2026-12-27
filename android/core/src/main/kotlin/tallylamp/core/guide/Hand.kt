package tallylamp.core.guide

/**
 * A row that is carried through a list: where it came from, and where the keys take it. Digits send it to a place by its number in the list, as "1 2" for the twelfth. A key that is held for two seconds
 * goes by whole pages, because a list may have hundreds of rows. It knows no list, only how long one is.
 */
class Hand(val from: Int, private val total: Int, private val page: Int) {
    /** Where it is. */
    var at = from
        private set

    /** The digits so far; empty while nobody types. */
    var typed = ""
        private set

    /** [by]: rows, down is more. [held]: how long the key has been down, in milliseconds. */
    fun move(by: Int, held: Long = 0): Int {
        typed = ""
        return to(at + if (held >= BY_PAGES) by * page else by)
    }

    fun pages(by: Int): Int = move(by * page)

    fun to(place: Int): Int {
        at = place.coerceIn(0, maxOf(0, total - 1))
        return at
    }

    fun digit(d: Int): Int {
        // One that would lead past the end begins a new number: nobody has to wait until an old one is forgotten.
        val next = (typed + d).trimStart('0')
        typed = if ((next.toIntOrNull() ?: 0) <= total) next else "$d".trimStart('0')
        return typed.toIntOrNull()?.let { to(it - 1) } ?: at
    }

    companion object {
        const val BY_PAGES = 2000L
    }
}
