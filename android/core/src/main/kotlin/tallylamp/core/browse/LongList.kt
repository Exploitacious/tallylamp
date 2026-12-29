package tallylamp.core.browse

import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

/**
 * A list of which only what is in sight is here: 117,000 titles, asked for page by page as somebody moves, and forgotten again behind them. [size] is how many are in a page and [most] how
 * many pages are kept, so it holds a few hundred cards however far somebody goes. Used from one thread.
 *
 * [version] changes with everything that can be drawn, for whoever draws it.
 */
class LongList<T, H>(private val size: Int, private val most: Int, private val changed: () -> Unit = {}) {
    init {
        require(most >= 4) { "a screen can lie over two pages, and one more on each side is asked for before it is needed" }
    }

    /** What the first page says about the whole. */
    var head: H? = null
        private set
    var total: Int = -1
        private set
    var no: Failed? = null
        private set

    private val pages = LinkedHashMap<Int, List<T>>(16, 0.75f, true)
    private val asked = HashSet<Int>()
    private val old = HashSet<Int>()
    private var from = 0
    private var to = 0

    /** Null: not here yet. */
    operator fun get(index: Int): T? = pages[index / size]?.getOrNull(index % size)

    /** What is in sight now. The pages to ask for, the most needed first: those in sight, then one on the side they are going to and one behind. */
    fun sees(first: Int, last: Int): List<Int> {
        val down = first >= from
        from = first
        to = maxOf(first, last)
        val end = if (total < 0) 0 else (total - 1).coerceAtLeast(0) / size
        val here = (first / size..to / size).toList()
        val beside = if (down) listOf(here.last() + 1, here.first() - 1) else listOf(here.first() - 1, here.last() + 1)
        return (here + beside).filter { it in 0..end && (it !in pages || it in old) && it !in asked }
    }

    /** That page is on its way. False when it is already. */
    fun asks(page: Int): Boolean = asked.add(page)

    /** Nobody waits for it any more: it was passed on the way to somewhere else. */
    fun drops(page: Int) {
        asked -= page
    }

    /** Is it worth waiting for: it is in sight, or beside what is. */
    fun wants(page: Int): Boolean = page in from / size - 1..to / size + 1

    fun came(page: Int, answer: Answer<Triple<Int, List<T>, H?>>) {
        asked -= page
        when (answer) {
            is Failed -> no = answer
            is Good -> {
                val (all, cards, head) = answer.value
                no = null
                // The lists of the house are new, and what was read before has other places in them.
                if (total >= 0 && all != total) pages.keys.toList().filter { it != page }.let { old += it }
                total = all
                if (head != null) this.head = head
                old -= page
                pages[page] = cards
                trim()
            }
        }
        changed()
    }

    /** All of it has to be asked for again, and stays until that has come. */
    fun stale() {
        old += pages.keys
        no = null
    }

    /** What somebody did to one of them, in place: an answer that says so too comes later. */
    fun replace(change: (T) -> T) {
        for ((n, cards) in pages.entries.toList().map { it.key to it.value }) pages[n] = cards.map(change)
        changed()
    }

    val held: Int get() = pages.values.sumOf { it.size }

    /** The oldest go, but never what is in sight. */
    private fun trim() {
        val need = from / size - 1..to / size + 1
        val all = pages.keys.iterator()
        while (pages.size > most && all.hasNext()) if (all.next().let { it !in need }) all.remove()
    }
}
