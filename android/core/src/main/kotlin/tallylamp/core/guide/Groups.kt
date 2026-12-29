package tallylamp.core.guide

import tallylamp.core.settings.GroupsBy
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
    s.id.startsWith(OWN_LIST) || s.kind == "house" -> 6
    s.kind == "genre" -> 4
    s.kind == "country" -> 5
    s.kind == "group" -> 8
    else -> 7 // of a newer house
}

/** For whoever finds channels by the provider's groups: favorites, recent and everything first, as in other apps, then lists somebody made, and then those groups. The kinds and countries of the house stand behind. */
private fun byProvider(s: Scope): Int = when {
    s.id == "fav" -> 0
    s.id == RECENT -> 1
    s.id == "all" -> 2
    s.id.startsWith(OWN_LIST) || s.kind == "house" -> 3
    s.kind == "group" -> 4
    else -> 10 + rank(s)
}

/** How the groups are put in order where nobody has done that by hand. */
private fun usual(all: List<Scope>, by: GroupsBy, names: Map<String, String>): List<Scope> = when (by) {
    GroupsBy.OURS -> all.sortedWith(compareBy(::rank))
    GroupsBy.PROVIDER -> all.sortedWith(compareBy(::byProvider, { it.place }))
    // By the names as they stand there, without the country before them. What is somebody's own is no name among names: it stays where the thumb expects it.
    GroupsBy.NAME -> all.sortedWith(compareBy({ rank(it).let { r -> if (r < 2) r else if (it.id == "hidden") 11 else 2 } }, { if (rank(it) < 2) "" else names.getValue(it.id).lowercase() }))
}

/**
 * The groups beside the guide, as this screen has them. [order]: ids in the order somebody put them in; what is not among them, such as a group that is new since, stands behind the last one of its own
 * kind. [by]: how they stand while there is no such order. [off]: left out here. [recent]: how many channels were on here lately, for a house that has no list of them. [prefixes]: with the country before
 * the name, as the provider writes it. [adult]: with those for adults, which are out of sight until somebody asks for them.
 */
fun groupsOf(
    all: List<Scope>, order: List<String> = emptyList(), off: Collection<String> = emptySet(), recent: Int = 0, prefixes: Boolean = false, by: GroupsBy = GroupsBy.OURS, adult: Boolean = true,
): List<Scope> {
    val known = (if (recent > 0 && all.none { it.id == RECENT }) all + Scope(RECENT, "Recent", "personal", recent) else all).filter { adult || !it.adult }
        .map { if (it.id == RECENT) it.copy(name = "Recent") else it } // one name for it, whoever knows of it: the house calls it otherwise
    val usual = usual(known, by, (if (prefixes) known else named(known)).associate { it.id to it.name })
    val out = ArrayList<Scope>(usual.size)
    val byId = known.associateBy { it.id }
    order.mapNotNullTo(out) { byId[it] }
    if (out.isEmpty()) out += usual else {
        val placed = out.mapTo(HashSet()) { it.id }
        val at = usual.withIndex().associate { (i, s) -> s.id to i }
        val kind = if (by == GroupsBy.PROVIDER) ::byProvider else ::rank
        for (s in usual) if (s.id !in placed) out.add(out.indexOfLast { kind(it) < kind(s) || kind(it) == kind(s) && (by != GroupsBy.PROVIDER || at.getValue(it.id) < at.getValue(s.id)) } + 1, s)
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
