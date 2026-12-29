package tallylamp.tv.guide

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Program
import tallylamp.core.pages.Page
import tallylamp.core.wire.Card
import tallylamp.core.wire.Scope
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub

/** Where a menu about a program or a channel was opened: in the guide, in the lists over the picture, or on any page. The menus are the same everywhere; what a line does may lead elsewhere. */
abstract class Where(val tv: Tv, val room: GuideRoom) {
    val deeds = GuideDeeds(tv, room)

    /** The group somebody is in, whose channels the arrows go through from then on; null where channels stand by themselves, as on Home. */
    abstract val group: Scope?

    /** Somebody stands on it in the guide already. */
    open val inGuide: Boolean get() = true

    /** A key was pressed, or a menu closed: somebody is there. */
    abstract fun touched()

    /** To a channel, and to an hour in it when that is given. */
    abstract fun goTo(key: String, at: Long?)

    /** All programs of a channel, the days it keeps and those to come. */
    abstract fun programs(c: ChannelRow)

    /** Goes through many channels, which only the guide does: it is opened for that. */
    abstract fun inGuide(does: GuideDesk.() -> Unit)

    /** Over the page. What is in it may ask for the house, which only pages are given otherwise. */
    fun sheet(id: String, content: @Composable () -> Unit) = tv.sheets.show(id, closed = ::touched) { CompositionLocalProvider(LocalHub provides room.hub, content = content) }

    /** Closes all menus, and then does what was pressed. */
    fun closing(does: () -> Unit) {
        tv.sheets.clear()
        does()
    }
}

/** Any page but the guide: Home, a search, My list, and the full picture. */
class OnPage(tv: Tv, hub: Hub) : Where(tv, GuideRoom.of(tv, hub)) {
    override val group: Scope? get() = null
    override val inGuide get() = false
    override fun touched() = Unit

    override fun goTo(key: String, at: Long?) {
        room.goal = key to at
        tv.open(Page.Guide)
    }

    override fun programs(c: ChannelRow) = sheet("programs") { ProgramsSheet(this, c) }

    override fun inGuide(does: GuideDesk.() -> Unit) {
        room.next = does
        tv.open(Page.Guide)
    }
}

/** A channel as the guide has it, out of a card of any page. A card of a program is of its channel, whose name stands below. */
internal fun rowOf(c: Card, hub: Hub): ChannelRow = (if (c.kind == "program") c.copy(title = c.sub.ifEmpty { c.title }, on = null) else c).let {
    ChannelRow(it.key.substringBefore('@'), it.title, it.number, it.logo, it.plate, it.hue, favorite = hub.isFavorite(it.copy(key = it.key.substringBefore('@'))), lock = it.lock)
}

/** What a card says is on, or will be. */
internal fun programOf(c: Card, now: Long): Program? = when {
    c.kind == "program" && c.starts > 0 -> Program(c.starts, maxOf(c.ends, c.starts + 60), c.title)
    else -> c.on?.takeIf { it.start in 1..now && it.stop > now }?.let { Program(it.start, it.stop, it.title) }
}

/** As the house writes programs, for what asks for one of those. */
internal fun Program.wire() = tallylamp.core.wire.Program(s = start, e = stop, t = title, sub = sub, n = code, h = hue, f = flags)
