package tallylamp.core.guide

import tallylamp.core.wire.Scope

/** The channels that were on here last. Where the house has no such list, the box makes it of what it remembers ([tallylamp.core.house.PickedGuide]). */
const val RECENT = "recent"

/** A provider's group as it is hidden and brought back (docs/API.md, `/api/hidden`). */
const val PROVIDER_GROUP = "group:"

/** Somebody's own list. */
const val OWN_LIST = "list:"

/** Where a group stands until somebody puts it elsewhere: what is a person's own, the everyday lineup, kinds, countries, own lists, the provider's groups, and at the end everything. */
private fun rank(s: Scope): Int = when {
    s.id == "fav" -> 0
    s.id == RECENT -> 1
    s.id == "mine" -> 2
    s.id == "local" -> 3
    s.id == "all" -> 10
    s.id == "hidden" -> 11
    s.id == "other-languages" -> 9
    s.id.startsWith(OWN_LIST) -> 6
    s.kind == "genre" -> 4
    s.kind == "country" -> 5
    s.kind == "group" -> 8
    else -> 7 // of a newer house
}

/**
 * The groups beside the guide, as this screen has them. [order]: ids in the order somebody put them in; what is not among them, such as a group that is new since, stands behind the last one of its own
 * kind. [off]: left out here. [recent]: how many channels were on here lately, for a house that has no list of them. [prefixes]: with the country before the name, as the provider writes it.
 */
fun groupsOf(all: List<Scope>, order: List<String> = emptyList(), off: Collection<String> = emptySet(), recent: Int = 0, prefixes: Boolean = false): List<Scope> {
    val known = if (recent > 0 && all.none { it.id == RECENT }) all + Scope(RECENT, "Recent", "personal", recent) else all
    val usual = known.sortedBy(::rank)
    val out = ArrayList<Scope>(usual.size)
    val byId = known.associateBy { it.id }
    order.mapNotNullTo(out) { byId[it] }
    if (out.isEmpty()) out += usual else {
        val placed = out.mapTo(HashSet()) { it.id }
        for (s in usual) if (s.id !in placed) out.add(out.indexOfLast { rank(it) <= rank(s) } + 1, s)
    }
    val left = out.filter { it.id !in off }
    return if (prefixes) left else named(left)
}

private val COUNTRY = Regex("""^\s*[\[(|]?\s*([A-Z]{2,4})\s*[])]?\s*[|:▎•\-–]+\s*(\S.*)$""")

/** "USA | NEWS" is "NEWS", unless there is another one that would then be called the same. */
private fun named(all: List<Scope>): List<Scope> {
    val short = all.map { s -> if (s.kind == "group") COUNTRY.matchEntire(s.name)?.groupValues?.get(2)?.trim() ?: s.name else s.name }
    val times = short.groupingBy { it }.eachCount()
    return all.mapIndexed { i, s -> if (short[i] == s.name || times.getValue(short[i]) > 1) s else s.copy(name = short[i]) }
}
