package tallylamp.core.pages

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import tallylamp.core.browse.Filters

/** Where somebody can be. [id] names it: two with the same one are the same place, whatever else is in them. */
@Serializable
sealed interface Page {
    val id: String

    /** The picture and nothing else. What lies over it (banner, bar, lists) is no page. */
    @Serializable @SerialName("watching") data object Watching : Page { override val id get() = "watching" }
    /** Several pictures beside each other: the app's own and up to three more. */
    @Serializable @SerialName("pictures") data object Pictures : Page { override val id get() = "pictures" }
    @Serializable @SerialName("guide") data object Guide : Page { override val id get() = "guide" }
    @Serializable @SerialName("home") data object Home : Page { override val id get() = "home" }
    @Serializable @SerialName("movies") data object Movies : Page { override val id get() = "movies" }
    @Serializable @SerialName("shows") data object Shows : Page { override val id get() = "shows" }
    @Serializable @SerialName("events") data object Events : Page { override val id get() = "events" }

    /** One film or show. */
    @Serializable @SerialName("title") data class Title(val key: String) : Page { override val id get() = "title:$key" }

    /** All films or all shows ("films", "shows"). What it is narrowed to is part of where somebody is: Back leads to the same wall, and so does tomorrow. */
    @Serializable @SerialName("wall") data class Wall(val kind: String, val filters: Filters = Filters()) : Page { override val id get() = "wall:$kind" }

    /** [words]: what it begins with, such as a name that was pressed. [titles]: they came from Movies or Shows, so those come first in the answers. [speaks]: it was opened with a microphone, and begins by listening; that is not so any more when somebody comes back tomorrow. */
    @Serializable @SerialName("search") data class Search(val words: String = "", val titles: Boolean = false, @Transient val speaks: Boolean = false) : Page { override val id get() = "search" }
    @Serializable @SerialName("my-list") data object MyList : Page { override val id get() = "my-list" }

    /** What was watched, by day. [kind]: "film" or "show" when it is asked for from there. */
    @Serializable @SerialName("history") data class History(val kind: String = "") : Page { override val id get() = "history" }
    @Serializable @SerialName("recordings") data object Recordings : Page { override val id get() = "recordings" }

    /** What was recorded of one show, with its rule: tallylamp.core.keep.Show.id. */
    @Serializable @SerialName("recorded") data class Recorded(val show: String) : Page { override val id get() = "recorded:$show" }

    /** [group]: the name of a tallylamp.core.settings.Group to open at. */
    @Serializable @SerialName("settings") data class Settings(val group: String = "") : Page { override val id get() = "settings" }

    /** Who is watching. */
    @Serializable @SerialName("people") data object People : Page { override val id get() = "people" }

    /** The house does not know this screen yet, or this screen not the house. */
    @Serializable @SerialName("pairing") data object Pairing : Page { override val id get() = "pairing" }

    /** The app waits for a PIN before anything of the house is seen. */
    @Serializable @SerialName("closed") data object Closed : Page { override val id get() = "closed" }

    /** Nothing leads past it: who has to answer here cannot go back to where they were. */
    val gate: Boolean get() = this == People || this == Pairing || this == Closed
}

/** What the one player has, as far as Back cares. */
enum class Running { NOTHING, CHANNEL, TITLE }

/** What a press of Back came to. */
sealed interface Back {
    data class To(val pages: Pages) : Back

    /** Nothing is left to go back to but a movie that somebody has left. They do not want back into that: it is put down, its place is kept, and television is on again, at the last channel. */
    data object Tv : Back

    /** There is nowhere to go back to. The app is left, after a second press. */
    data object Out : Back
}

/**
 * Where somebody has come from, the place they are at last. The rules of Back, which hold everywhere:
 *
 * 1. What lies over a page goes first (menus, sheets, lists). That is not decided here.
 * 2. From a page it goes to where they came from.
 * 3. From the full screen it goes to the guide when a channel is on, which goes on, small. From a film it goes to the page it was started from, and the film waits there: whoever leaves it does not want to miss any of it.
 *    From one of several pictures that has the whole screen it goes back to all of them.
 * 4. Where nothing is left to go back to, it goes to the channel that is on, and from a film that waits to the last channel. It never leads into a film that somebody has left, or they would go round for ever.
 *    So no press leaves the app while something plays.
 * 5. When nothing plays either, it leaves the app, after a second press.
 * 6. What was opened from outside of the app has no page it was started from. Whatever it is, a channel too, it goes to the page under it, and from there it is as everywhere.
 *
 * A page is in the list once. Opened again it comes to the top, so nobody goes back through the same page twice.
 */
@Serializable
data class Pages(val all: List<Page>, /** What is on was put on from the box's home screen, and nobody has gone anywhere since. */ val outside: Boolean = false) {
    init {
        require(all.isNotEmpty()) { "somebody is always somewhere" }
    }

    constructor(vararg pages: Page) : this(pages.toList())

    val top: Page get() = all.last()

    fun open(page: Page): Pages = when {
        page == top -> this
        page.gate && !top.gate && page == Page.Pairing -> Pages(page) // nobody is let in any more, so there is nothing to go back to
        else -> Pages((all.filter { it.id != page.id && !it.gate } + page).let { if (it.size > DEEP) it.take(1) + it.takeLast(DEEP - 1) else it })
    }

    /** They answered at the gate, and begin at [page] or go on where they were. */
    fun through(page: Page): Pages = all.filter { !it.gate }.let { if (it.isEmpty()) Pages(page) else Pages(it) }

    /**
     * Somebody else goes on from here. The page it was said on stays, and the place where it all begins. What lies between them, and words that were searched for, belong to whoever was here before.
     */
    fun handedOver(): Pages {
        val (gates, were) = all.partition { it.gate }
        val begins = were.firstOrNull()?.takeIf { it !is Page.Title && it !is Page.Wall && it !is Page.Recorded && it !is Page.Search }
        val stay = listOfNotNull(begins, were.lastOrNull()).distinctBy { it.id }.map { if (it is Page.Search) Page.Search(titles = it.titles) else it }
        return copy(all = stay + gates)
    }

    fun back(on: Running): Back {
        val below = all.dropLast(1)
        return when {
            outside && below.isNotEmpty() -> Back.To(Pages(below))
            // One of several has the whole screen: the others wait where they were.
            top == Page.Watching && below.lastOrNull() == Page.Pictures -> Back.To(Pages(below))
            top == Page.Watching && (on == Running.CHANNEL || below.isEmpty()) -> Back.To(Pages(below.filter { it != Page.Guide } + Page.Guide))
            top == Page.Guide && on == Running.CHANNEL -> Back.To(Pages(below.filter { it != Page.Watching } + Page.Watching))
            below.isNotEmpty() -> Back.To(Pages(below))
            on == Running.CHANNEL && !top.gate -> Back.To(Pages(all + Page.Watching))
            on == Running.TITLE && !top.gate -> Back.Tv
            else -> Back.Out
        }
    }

    companion object {
        /** One title leads to the next for as long as somebody likes. Nobody remembers more steps than this. */
        private const val DEEP = 24
    }
}
