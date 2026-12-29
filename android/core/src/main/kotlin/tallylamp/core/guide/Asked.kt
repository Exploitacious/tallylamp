package tallylamp.core.guide

import tallylamp.core.settings.All
import tallylamp.core.settings.Order
import tallylamp.core.settings.Settings

// How a list of the guide is asked for on this screen: the guide, the lists over the picture and the arrows have to go through one and the same.

/** The sort of a list (docs/API.md, `/api/guide`). Empty: as the house has it for this person. */
fun Settings.sortOf(scope: String): String = this[All.Channels.order, scope].let { if (it == Order.NUMBER || ownOrder(scope)) "" else it.id }

/** Favorites in front, or nothing but those; empty where they stand among the others. */
fun Settings.favsOf(scope: String): String = when {
    ownOrder(scope) || scope == "hidden" -> ""
    this[All.Channels.favoritesOnly, scope] -> "only"
    this[All.Channels.favoritesFirst, scope] -> "first"
    else -> ""
}

/** Lists that are one order by themselves: somebody has put them together. */
fun ownOrder(scope: String): Boolean = scope == "fav" || scope == RECENT || scope.startsWith(OWN_LIST)
