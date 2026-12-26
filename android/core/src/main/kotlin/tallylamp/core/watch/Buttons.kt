package tallylamp.core.watch

import tallylamp.core.settings.MenuButton

/**
 * The round buttons in the order somebody chose, without those they left out and those that lead nowhere now ([can]). One that a newer app brought is where that app has it: after its
 * neighbour there, and not at the end, where nobody finds it.
 */
fun buttonsOf(order: List<String>, off: List<String>, can: (MenuButton) -> Boolean = { true }): List<MenuButton> = ordered(order).filter { it.id !in off && can(it) }

/** All of them, for the list with a switch for each. */
fun ordered(order: List<String>): List<MenuButton> {
    val out = order.mapNotNull { id -> MenuButton.entries.firstOrNull { it.id == id } }.distinct().toMutableList()
    for (b in MenuButton.entries) {
        if (b in out) continue
        val before = MenuButton.entries.take(b.ordinal).lastOrNull { it in out }
        out.add(if (before == null) 0 else out.indexOf(before) + 1, b)
    }
    return out
}

/** The new order when [id] goes one place on among those that are [seen]; the others keep their places. The same when it is at the end already. */
fun carried(order: List<String>, seen: List<MenuButton>, id: String, by: Int): List<String> {
    val i = seen.indexOfFirst { it.id == id }
    val with = seen.getOrNull(i + by) ?: return order
    if (i < 0) return order
    val all = ordered(order).map { it.id }.toMutableList()
    all.remove(id)
    all.add(all.indexOf(with.id) + if (by > 0) 1 else 0, id)
    return all
}
