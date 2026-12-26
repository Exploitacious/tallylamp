package tallylamp.tv.guide

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import tallylamp.core.guide.ChannelRow
import tallylamp.core.wire.Scope
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub

/** Where a menu about a program, a channel or a group was opened: in the guide, or in the lists over the picture. The menus are the same in both. */
abstract class Where(val tv: Tv, val room: GuideRoom) {
    val deeds = GuideDeeds(tv, room)

    /** The group somebody is in. */
    abstract val group: Scope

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
