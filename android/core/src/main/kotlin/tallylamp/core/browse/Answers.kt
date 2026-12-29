package tallylamp.core.browse

import kotlinx.serialization.Serializable
import tallylamp.core.wire.Card
import tallylamp.core.wire.ResultGroup
import tallylamp.core.wire.Results

/** What a search found, as it stands on the page: the best answer, and then one row for each kind, always in the same order, so that nobody looks for the movies again after each letter. */
data class Answers(val top: Card?, val rows: List<Found>) {
    /** [total]: all there are, shown or not. */
    data class Found(val id: String, val title: String, val cards: List<Card>, val total: Int)

    /** What can be asked for alone. */
    enum class Only(val label: String, val rows: Set<String>) {
        ALL("Everything", emptySet()),
        CHANNELS("Channels", setOf("channels", "numbers")),
        TV("On TV", setOf("on-now", "upcoming", "past", "events")),
        MOVIES("Movies", setOf("films")),
        SHOWS("Shows", setOf("shows")),
        PEOPLE("Cast and crew", setOf("people")),
    }

    fun of(only: Only): List<Found> = if (only == Only.ALL) rows else rows.filter { it.id in only.rows }

    /** Only what has answers can be chosen, and what is chosen stays while somebody goes on typing. */
    fun kinds(chosen: Only): List<Pair<Only, Int>> = Only.entries.map { it to of(it).sumOf { r -> r.total } }.filter { (k, n) -> k == Only.ALL || k == chosen || n > 0 }

    companion object {
        /** What is on comes before what is to come, and the shelves of titles after the television: that is the order of an evening. */
        private val ORDER = listOf("numbers", "on-now", "events", "upcoming", "past", "channels", "films", "shows", "people")

        /**
         * [numbers]: channels whose number begins with the [digits] that were typed. Somebody who types 19 may want channel 19, channel 190, or "1917". [titlesFirst]: they came from Movies or
         * Shows, and look for one.
         */
        fun of(found: Results, numbers: List<Card> = emptyList(), digits: String = "", titlesFirst: Boolean = false): Answers {
            val exact = numbers.firstOrNull { "${it.number}" == digits }
            val top = exact ?: (if (titlesFirst) found.groups.filter { it.id == "films" || it.id == "shows" }.firstNotNullOfOrNull { it.cards.firstOrNull() } else null) ?: found.top
            val others = numbers.filter { it != exact }
            val groups = found.groups + if (others.isEmpty()) emptyList() else listOf(ResultGroup("numbers", "Channels by number", others, others.size))
            val said = mutableSetOf<String>()
            top?.let { said += named(it) }
            val titles = setOf("films", "shows", "people")
            val rows = groups.sortedBy { g ->
                val at = ORDER.indexOf(g.id).let { if (it < 0) ORDER.size else it }
                if (titlesFirst && g.id in titles) at - ORDER.size else at
            }.mapNotNull { g ->
                val left = g.cards.filter { named(it) !in said }
                val cards = if (g.id == "upcoming") eachOnce(left) else left
                if (g.id == "channels" || g.id == "numbers") said += cards.map(::named)
                if (cards.isEmpty()) null else Found(g.id, g.title, cards, maxOf(cards.size, g.total - (g.cards.size - cards.size)))
            }
            return Answers(top, rows)
        }

        private fun named(c: Card) = "${c.kind}:${c.id}"

        /** Every program once before any of them again: a game that repeats all night does not hide the others. */
        private fun eachOnce(cards: List<Card>): List<Card> {
            val times = HashMap<String, Int>()
            return cards.map { c -> c to (times[c.title] ?: 0).also { times[c.title] = it + 1 } }.sortedBy { it.second }.map { it.first }
        }
    }
}

/** What somebody looked for lately on this screen, newest first. */
@Serializable
data class Looked(val words: List<String> = emptyList()) {
    /** Words that were typed on the way to longer ones ("har" before "harbor") are one search. */
    fun with(new: String): Looked {
        val it = clean(new)
        if (it.isEmpty()) return this
        return Looked((listOf(it) + words.filter { w -> !it.startsWith(w, ignoreCase = true) }).take(MOST))
    }

    fun without(old: String) = Looked(words - old)

    companion object {
        private const val MOST = 10
        fun clean(words: String) = words.trim().replace(Regex("\\s+"), " ")
    }
}

/** The letters of the search page: what is on them, and where the arrows lead. */
object Letters {
    const val WIDE = 6

    /** Six by six, in the order of the alphabet: nobody has to know a typewriter to find a letter with four arrows. */
    val KEYS: List<Char> = ('a'..'z').toList() + ('1'..'9') + '0'
}
