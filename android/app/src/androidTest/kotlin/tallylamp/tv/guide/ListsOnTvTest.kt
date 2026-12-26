package tallylamp.tv.guide

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.guide.GuideFile
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.Press
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.tv.Hands

/** The lists over the picture, and everything that is changed about lists: favorites, order, what is hidden, lists of one's own. */
class ListsOnTvTest {
    private val e = Evening()
    private val tv get() = e.tv
    private val desk get() = checkNotNull(e.desk) { "no list and no guide on the screen" }
    private val cursor get() = desk.grid.cursor
    private fun press(vararg codes: Int) = e.press(*codes)
    private fun row(at: Int) = Hands.onMain { desk.grid.listings.channel(at)!! }
    private fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = e.until(what, ms, ok)

    /** A channel on the whole screen, with a list to walk. */
    private fun watching(settings: Settings = Settings()): String {
        e.begin(settings)
        until("a list to go through") { e.hub.lineup.value != null }
        val c = Hands.onMain { e.hub.lineup.value!!.let { l -> l.beside(l.first()!!.key, 2)!! } }
        e.watch(c)
        e.at(Page.Watching)
        return c.key
    }

    private fun list() = until("the list") { e.desk?.form == Form.LIST && desk.grid.channel != null }
    private fun gone() = until("no list") { e.desk == null }

    @Test
    fun theChannelListOverThePicture() {
        val key = watching()
        val session = e.state.session!!.id
        press(KEYCODE_DPAD_LEFT)
        list()
        assertEquals("it opens on what is on", key, Hands.onMain { desk.grid.channel!!.key })
        Hands.picture("list-01-over")
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        Hands.sees(row(4).name)
        assertEquals("moving tunes nothing", session, e.state.session!!.id)
        // Back closes it, one press.
        press(KEYCODE_BACK)
        gone()
        assertEquals(Page.Watching, tv.pages.top)
        press(KEYCODE_DPAD_LEFT)
        list()
        press(KEYCODE_DPAD_DOWN)
        val next = row(3)
        press(KEYCODE_DPAD_CENTER)
        gone()
        e.plays("OK tunes and closes", next.key)

        // Right: the channel's programs with its days; Left leads back.
        press(KEYCODE_DPAD_LEFT)
        list()
        press(KEYCODE_DPAD_RIGHT)
        until("its programs") { desk.on == On.PROGRAMS && desk.programs.days?.all?.isNotEmpty() == true }
        val days = desk.programs.days!!
        assertTrue("on what is on", days.all[desk.programs.roll.index].let { it.start <= System.currentTimeMillis() / 1000 && it.stop > System.currentTimeMillis() / 1000 })
        Hands.picture("list-02-programs")
        val today = days.dayOf(desk.programs.roll.index)
        press(KEYCODE_DPAD_RIGHT)
        assertEquals("a day on", (today + 1) % days.starts.size, days.dayOf(desk.programs.roll.index))
        Hands.picture("list-03-tomorrow")
        press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remind me")
        press(KEYCODE_BACK, KEYCODE_DPAD_LEFT)
        until("back in the channels") { desk.on == On.GRID }

        // Left: the groups, and left of them the menu of the app.
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        Hands.picture("list-04-groups")
        while (desk.groups[desk.roll.index].id != "news") press(KEYCODE_DPAD_DOWN)
        press(KEYCODE_DPAD_CENTER)
        until("the news") { desk.on == On.GRID && desk.group.id == "news" && desk.grid.channel != null }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Add to favorites")
        Hands.picture("list-05-menu")
        press(KEYCODE_BACK)
        press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)
        Hands.focusOn("TV")
        Hands.picture("list-06-app-menu")
        press(KEYCODE_BACK, KEYCODE_BACK)
        gone()
        assertEquals(next.key, e.state.session!!.key)
    }

    @Test
    fun theListAsSomebodyWantsIt() {
        watching(Settings().with(All.Banner.listStays, true).with(All.Banner.listPrograms, true).with(All.Banner.listPlot, true).with(All.Banner.panel, 15))
        press(KEYCODE_DPAD_LEFT)
        list()
        press(KEYCODE_DPAD_UP)
        val c = row(1)
        press(KEYCODE_DPAD_CENTER)
        e.plays("another channel", c.key)
        assertTrue("it stays", e.desk != null)
        press(KEYCODE_DPAD_DOWN)
        until("programs beside it without being asked") { desk.programs.days?.all?.isNotEmpty() == true }
        Hands.picture("list-07-all-of-it")
        until("it leaves by itself", 25_000) { e.desk == null }

        // Held, Left opens it beside a smaller picture.
        Hands.onMain { tv.settings.choose(All.Banner.listPrograms, false) }
        e.hold(KEYCODE_DPAD_LEFT)
        list()
        Hands.picture("list-08-beside").let { assertTrue("the picture is there, smaller", Hands.colors(it, 0.5, 0.1, 0.94, 0.5) > 25) }
        press(KEYCODE_BACK)
        gone()
    }

    @Test
    fun theGuideOverThePicture() {
        val key = watching(Settings().let { it.with(it.keys.with(Place.WATCHING, Key.GREEN, Press.SHORT, Action.GUIDE_OVER)!!) })
        Hands.onMain { tv.sheets.show("over") { androidx.compose.runtime.CompositionLocalProvider(tallylamp.tv.frame.LocalHub provides e.hub) { GuideOver { tv.sheets.close("over") } } } }
        until("the guide over it") { e.desk?.form == Form.OVER && desk.grid.channel?.key == key }
        Hands.picture("list-09-guide-over")
        assertEquals("the picture goes on under it", Phase.PLAYING, Hands.onMain { e.state.phase })
        Hands.onMain { tv.sheets.clear() }
    }

    @Test
    fun favoritesAreTickedAndPutInOrder() {
        e.begin()
        runBlocking { for (f in e.ok(e.phone.library()).favorites) e.phone.favorite(f.key, false) }
        e.guide()
        val names = (0..3).map { row(it) }
        // One from the menu.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Add to favorites")
        press(KEYCODE_DPAD_CENTER)
        until("a star") { row(0).favorite }
        until("the group") { desk.groups.firstOrNull { it.id == "fav" }?.count == 1 }
        // Several by ticking.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Choose favorites")
        press(KEYCODE_DPAD_CENTER)
        until("ticks") { desk.editing is Ticking }
        assertTrue("the first has one", Hands.onMain { (desk.editing as Ticking).on(row(0)) })
        press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.sees("3 ticked")
        Hands.picture("list-10-ticks")
        press(KEYCODE_BACK)
        until("the guide again, with their stars") { desk.editing == null && desk.grid.listings.channel(2)?.favorite == true }
        fun favorites() = runBlocking { e.ok(e.phone.library()).favorites.map { it.key } }
        until("the house has them") { favorites().toSet() == names.take(3).map { it.key }.toSet() }
        // In another order: the last one to the top.
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        e.hold(KEYCODE_DPAD_LEFT)
        press(KEYCODE_DPAD_CENTER)
        until("favorites") { desk.group.id == "fav" && desk.grid.listings.total == 3 && desk.grid.channel != null }
        val before = favorites()
        Hands.onMain { desk.goToRow(2) }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Put them in order")
        press(KEYCODE_DPAD_CENTER)
        until("one is picked up") { (desk.editing as? Ordering)?.carries == true && cursor.channel == 2 }
        press(KEYCODE_DPAD_UP)
        assertEquals(1, cursor.channel)
        Hands.picture("list-11-carried")
        press(KEYCODE_DPAD_LEFT)
        assertEquals("Left: to the top", 0, cursor.channel)
        press(KEYCODE_DPAD_CENTER)
        val now = listOf(before[2], before[0], before[1])
        until("the house keeps that order") { favorites() == now }
        press(KEYCODE_BACK)
        until("and the guide has it") { desk.editing == null && desk.grid.listings.total == 3 && (0..2).map { desk.grid.listings.channel(it)?.key } == now }
        Hands.picture("list-12-favorites")
    }

    @Test
    fun whatIsHiddenComesBack() {
        e.begin()
        e.guide()
        val c = row(0)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Hide this channel")
        press(KEYCODE_DPAD_CENTER)
        until("gone") { desk.grid.listings.let { it.total > 0 && it.channel(0)?.key?.let { k -> k != c.key } == true } }
        Hands.sees("${c.name} is hidden")
        press(KEYCODE_DPAD_DOWN)
        until("on Undo") { desk.on == On.NOTICE }
        press(KEYCODE_DPAD_CENTER)
        until("back") { desk.grid.listings.indexOfKey(c.key, 0) >= 0 }

        // Many at once, with what is hidden already among them.
        runBlocking { e.ok(e.phone.hidden(c.key, true)) }
        until("hidden again") { desk.grid.listings.indexOfKey(c.key, 0) < 0 }
        Hands.onMain { desk.tickShown() }
        until("ticks") { desk.editing is Ticking }
        val at = Hands.onMain { desk.editing!!.list.indexOfKey(c.key, 0) }
        assertTrue("the hidden one is in the list", at >= 0)
        Hands.onMain { desk.goToRow(at) }
        assertTrue("without a tick", !Hands.onMain { (desk.editing as Ticking).on(desk.grid.channel!!) })
        Hands.picture("list-13-shown")
        press(KEYCODE_DPAD_CENTER, KEYCODE_BACK)
        until("shown again") { desk.editing == null && desk.grid.listings.indexOfKey(c.key, 0) >= 0 }

        // A group, on this TV.
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        while (desk.groups[desk.roll.index].id != "kids") press(KEYCODE_DPAD_DOWN)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.picture("list-14-group-menu")
        Hands.walkTo("Hide this group")
        press(KEYCODE_DPAD_CENTER)
        until("out of the column") { desk.groups.none { it.id == "kids" } }
        // Moved: the arrows take it along.
        val id = desk.groups[desk.roll.index].id
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Move this group")
        press(KEYCODE_DPAD_CENTER)
        until("carried") { desk.carries == id }
        val was = desk.roll.index
        press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.picture("list-15-group-carried")
        assertEquals(was - 2, desk.groups.indexOfFirst { it.id == id })
        press(KEYCODE_DPAD_CENTER)
        // The page where they are switched on again.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Choose which groups are shown")
        press(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Kids")
        Hands.picture("list-16-groups-shown")
        press(KEYCODE_DPAD_CENTER)
        until("there again") { desk.groups.any { it.id == "kids" } }
        press(KEYCODE_BACK, KEYCODE_BACK, KEYCODE_BACK)
    }

    @Test
    fun listsOfOnesOwn() {
        e.begin()
        runBlocking { for (l in e.ok(e.phone.lists())) e.phone.removeList(l.id) }
        e.guide()
        val c = row(1)
        Hands.onMain { desk.goToRow(1) }
        runBlocking { e.ok(e.phone.addList("Mornings", listOf(row(5).key))) }
        until("the list is in the groups") { desk.groups.any { it.name == "Mornings" } }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Put it in a list")
        press(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Mornings")
        press(KEYCODE_DPAD_CENTER)
        until("in it") { runBlocking { e.ok(e.phone.lists()) }.first { it.name == "Mornings" }.keys.contains(c.key) }
        Hands.picture("list-17-lists")
        press(KEYCODE_BACK, KEYCODE_BACK)
        // The other sheets of a channel.
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Other versions")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Hold OK on one")
        Hands.picture("list-18-versions")
        press(KEYCODE_BACK)
        Hands.walkTo("Where its programs come from")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Only the provider's own")
        Hands.picture("list-19-listings")
        press(KEYCODE_BACK, KEYCODE_BACK)
        // A name is typed on the box's keyboard, or as here on a real one.
        Hands.onMain { desk.sheet("name") { NameSheet("Name of the new list", "") { name -> desk.closing { desk.deeds.newList(name, listOf(c.key)) } } } }
        Hands.focusOn("OK opens the keyboard")
        press(KEYCODE_DPAD_CENTER)
        Hands.shell("input text weekend")
        Hands.picture("list-20-name")
        press(KEYCODE_BACK)
        Hands.walkTo("Done")
        press(KEYCODE_DPAD_CENTER)
        until("another list") { desk.groups.any { it.name.equals("Weekend", true) } }
        val list = desk.groups.first { it.name.equals("Weekend", true) }
        Hands.onMain { desk.deeds.removeList(list.id, list.name) }
        until("away at once") { desk.groups.none { it.name.equals("Weekend", true) } }
        until("and gone for good when nobody took it back", 15_000) { runBlocking { e.ok(e.phone.lists()) }.none { it.name.equals("Weekend", true) } }
    }

    @Test
    fun theGuideIsThereWithoutTheNetwork() {
        e.begin()
        val files = java.io.File(tv.app.noBackupFilesDir, "tallylamp/guide")
        until("a whole list on the box", 30_000) { files.listFiles { f -> f.name.startsWith("guide-") }.orEmpty().any { GuideFile.read(it).snapshot?.let { s -> s.scope == "mine" && s.tag.isNotEmpty() } == true } }
        Hands.shell("cmd connectivity airplane-mode enable")
        try {
            Thread.sleep(1000)
            val room = Hands.onMain { GuideRoom(tv, e.hub) } // as after a start of the app
            until("rows and programs before anybody has answered", 5_000) {
                val store = room.store("mine")
                store.ready && store.total > 20 && (0 until 7).all { store.channel(it) != null } && tallylamp.core.guide.Cell().let { c -> store.cellAt(3, System.currentTimeMillis() / 1000, c); c.program != null }
            }
            assertTrue("the groups too", Hands.onMain { room.groups }.size > 5)
            Hands.onMain { room.close() }
        } finally {
            Hands.shell("cmd connectivity airplane-mode disable")
            until("the network again", 60_000) { runBlocking { e.phone.health() } is tallylamp.core.house.Good && e.hub.link.link.value.up }
        }
    }
}
