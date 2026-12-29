package tallylamp.tv.change

import tallylamp.core.browse.Menus
import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.Order
import tallylamp.core.settings.Settings
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.GroupChange
import tallylamp.core.wire.ScopeChoice
import tallylamp.tv.Hands
import tallylamp.tv.guide.Evening
import tallylamp.tv.guide.Marking
import tallylamp.tv.guide.On
import tallylamp.tv.guide.Ordering

/** What a grown-up changes about channels and groups with the remote: names, numbers, logos, times, orders, and many at once (app/evening.sh tallylamp.tv.change.ChangesOnTvTest). */
class ChangesOnTvTest {
    @get:Rule val sees = Hands.WhenItFails()
    private val e = Evening()
    private val tv get() = e.tv
    private val desk get() = checkNotNull(e.desk) { "no guide on the screen" }
    private fun press(vararg codes: Int) = e.press(*codes)
    private fun until(what: String, ms: Long = 20_000, ok: () -> Boolean) = e.until(what, ms, ok)
    private fun row(at: Int) = Hands.onMain { desk.grid.listings.channel(at)!! }
    private fun rows(n: Int) = (0 until n).map { row(it).key }
    private fun <T> phone(what: suspend tallylamp.core.house.HouseClient.() -> tallylamp.core.house.Answer<T>): T = runBlocking { e.ok(e.phone.what()) }
    private fun menu(what: String) {
        e.hold(KEYCODE_DPAD_CENTER)
        if (what in setOf("Rename", "Channel number", "Logo", Menus.SHIFT_TIMES, Menus.GUIDE_SOURCE)) { // what is done once in years stands behind one line
            Hands.walkTo(Menus.EDIT_CHANNEL)
            press(KEYCODE_DPAD_CENTER)
            Hands.sees(Menus.FOR_HOUSEHOLD)
        }
        Hands.walkTo(what)
        press(KEYCODE_DPAD_CENTER)
    }

    /** The first press down goes to Undo, and OK takes it back. */
    private fun undo() {
        press(KEYCODE_DPAD_DOWN)
        until("on Undo") { desk.on == On.NOTICE }
        press(KEYCODE_DPAD_CENTER)
    }

    private fun digits(n: Int) = "$n".forEach { press(KEYCODE_0 + (it - '0')) }

    @Before
    fun clean() {
        e.begin()
        // The phone is a shared one, and has to be let past what the TV locks.
        e.phone.door = tallylamp.core.house.Doorkeeper { no -> e.phone.unlock("1357", if (no.key.isEmpty()) "settings" else "channels", no.key) is tallylamp.core.house.Good }
        runBlocking {
            for (c in e.ok(e.phone.changedChannels())) e.phone.restoreChannel(c.card.key)
            for (g in e.ok(e.phone.groups()).groups) if (g.kind == "house" || g.named || g.locked) e.phone.removeGroup(g.id)
            for (l in e.ok(e.phone.lists())) e.phone.removeList(l.id)
            for (f in e.ok(e.phone.library()).favorites) e.phone.favorite(f.key, false)
            for (s in e.ok(e.phone.scopes())) if (s.sort.isNotEmpty()) e.phone.sortScope(s.id, ScopeChoice(sort = ""))
        }
        e.guide()
    }

    @After
    fun over() = Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }

    private fun group(id: String) {
        Hands.onMain { desk.choose(desk.groups.first { it.id == id }) }
        until("the group $id") { desk.group.id == id && desk.grid.channel != null && desk.grid.listings.total > 0 }
    }

    @Test
    fun a_aChannelGetsAnotherName() {
        val was = row(0)
        menu("Rename")
        Hands.sees("Current name: ${was.name}")
        Hands.picture("change-01-rename") // the keyboard is there at once
        repeat(was.name.length + 2) { Hands.press(KEYCODE_DEL) }
        Hands.shell("input text Morning")
        press(KEYCODE_BACK)
        Hands.walkTo("Save")
        Hands.picture("change-02-typed")
        press(KEYCODE_DPAD_CENTER)
        until("in the guide") { row(0).name == "Morning" }
        Hands.sees("Renamed ${was.name} to Morning")
        Hands.picture("change-03-renamed")
        undo()
        until("and back") { row(0).name == was.name }
        // As it came is one press away for as long as it has another name.
        phone { changeChannel(was.key, ChannelChange(name = "Evening")) }
        until("another name from a phone") { row(0).name == "Evening" }
        menu("Rename")
        Hands.walkTo("Use original")
        Hands.sees(was.name)
        press(KEYCODE_DPAD_CENTER)
        until("its own name") { row(0).name == was.name }
    }

    @Test
    fun b_aNumberWithTheDigitsOfTheRemote() {
        Hands.onMain { tv.settings.choose(All.Guide.numbers, true) }
        val c = row(0)
        val other = row(3)
        menu("Channel number")
        Hands.sees("${c.name} is channel ${c.number}")
        digits(other.number)
        Hands.sees("${other.name} has this number now. It will get another one.")
        Hands.picture("change-04-number-taken")
        repeat(5) { press(KEYCODE_DEL) }
        digits(4321)
        press(KEYCODE_DPAD_CENTER) // whoever types with the remote has only OK left to press
        until("the new number") { phone { channel(c.key) }.card.number == 4321 }
        Hands.sees("is now channel 4321")
        until("in its row") { desk.grid.listings.let { l -> l.indexOfKey(c.key, 0).let { i -> i >= 0 && l.channel(i)!!.number == 4321 } } }
        Hands.picture("change-05-number")
        undo()
        until("its old one again") { phone { channel(c.key) }.card.number == c.number }
    }

    @Test
    fun c_anotherLogo() {
        val c = row(0)
        menu("Logo")
        Hands.sees("Use original")
        Hands.walk(KEYCODE_DPAD_DOWN, "Search other channels")
        press(KEYCODE_DPAD_CENTER)
        Hands.shell("input text harbor")
        press(KEYCODE_ENTER)
        Thread.sleep(1500)
        Hands.walk(KEYCODE_DPAD_DOWN, "Harbor")
        Hands.picture("change-06-logos")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Changed the logo of ${c.name}")
        until("the guide shows it") { row(0).logo != c.logo }
        Hands.picture("change-07-another-logo")
        undo()
        until("its own") { row(0).logo == c.logo }
        menu("Logo")
        Hands.walk(KEYCODE_DPAD_RIGHT, "No logo")
        press(KEYCODE_DPAD_CENTER)
        until("none") { row(0).logo.isEmpty() }
    }

    @Test
    fun d_programsThatComeTooEarly() {
        val c = row(1)
        Hands.onMain { desk.goToRow(1) }
        menu(Menus.SHIFT_TIMES)
        Hands.sees("Left and Right change by 30 minutes")
        val before = Hands.words
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Hands.sees("1 hour 30 minutes later")
        assertTrue("what would be on is another program, or at another time", Hands.words != before)
        Hands.picture("change-08-offset")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Listings for ${c.name} now show 1 hour 30 minutes later")
        Hands.eventually("the house has it") { phone { channel(c.key) }.edit?.shift == 90 }
        undo()
        Hands.eventually("and not any more") { (phone { channel(c.key) }.edit?.shift ?: 0) == 0 }
    }

    @Test
    fun e_aGroupByHand() {
        group("news")
        val was = rows(6)
        val names = (0 until 6).map { row(it).name }
        Hands.onMain { desk.goToRow(3) }
        menu("Sort channels")
        Hands.walkTo("Custom order")
        Hands.picture("change-09-sort")
        press(KEYCODE_DPAD_CENTER)
        until("the row is up") { (desk.editing as? Ordering)?.carries == true && desk.grid.cursor.channel == 3 }
        press(KEYCODE_DPAD_UP)
        Hands.picture("change-10-carried")
        assertEquals(2, desk.grid.cursor.channel)
        press(KEYCODE_BACK)
        until("Back puts it back") { (desk.editing as Ordering).let { !it.carries } && desk.grid.cursor.channel == 3 }
        assertEquals("nothing is kept of that", was, (desk.editing as Ordering).list.keys.take(6))
        press(KEYCODE_DPAD_CENTER)
        press(KEYCODE_1)
        until("a digit sends it to the top") { desk.grid.cursor.channel == 0 }
        Hands.sees("Move to position 1")
        Hands.picture("change-11-to-a-place")
        press(KEYCODE_DPAD_CENTER, KEYCODE_BACK)
        val now = listOf(was[3], was[0], was[1], was[2], was[4], was[5])
        until("the guide has it") { desk.editing == null && desk.group.id == "news" && desk.grid.listings.channel(0)?.key == was[3] && rows(6) == now }
        Hands.eventually("the house too, for every screen") { phone { scopes() }.first { it.id == "news" }.sort == "hand" }
        assertEquals(Order.HAND, tv.settings.now[All.Channels.order, "news"])
        Hands.picture("change-12-by-hand")
        // From the channel's own menu, in a list that is sorted like that.
        Hands.onMain { desk.goToRow(0) }
        menu("Move")
        until("up again") { (desk.editing as? Ordering)?.carries == true }
        val total = desk.editing!!.list.total
        Hands.hold(KEYCODE_DPAD_DOWN, 3500)
        until("held it goes by pages to the end") { desk.grid.cursor.channel == total - 1 }
        press(KEYCODE_BACK, KEYCODE_BACK)
        until("the guide") { desk.editing == null }
        assertEquals(names[3], row(0).name)
        menu("Sort channels")
        Hands.walk(KEYCODE_DPAD_UP, Order.NUMBER.label)
        press(KEYCODE_DPAD_CENTER, KEYCODE_BACK)
        until("as before") { desk.grid.listings.channel(0)?.key == was[0] }
    }

    @Test
    fun f_favoritesInFrontAndAlone() {
        group("news")
        val c = row(4)
        phone { favorite(c.key, true) }
        until("a star") { desk.grid.listings.channel(4)?.favorite == true }
        menu("Sort channels")
        Hands.walkTo(tallylamp.core.settings.All.Channels.favoritesFirst.label)
        press(KEYCODE_DPAD_CENTER)
        Hands.picture("change-13-favorites-first")
        press(KEYCODE_BACK, KEYCODE_BACK)
        until("in front") { desk.grid.listings.channel(0)?.key == c.key && desk.grid.listings.total > 1 }
        // The arrows go through it as it stands there.
        Hands.onMain { e.hub.zapThrough("news") }
        until("the list of the arrows") { e.hub.lineup.value?.let { it.scope == "news" && it.first()?.key == c.key } == true }
        menu("Sort channels")
        Hands.walkTo(tallylamp.core.settings.All.Channels.favoritesOnly.label)
        press(KEYCODE_DPAD_CENTER, KEYCODE_BACK, KEYCODE_BACK)
        until("alone") { desk.grid.listings.total == 1 }
        Hands.picture("change-14-favorites-only")
        phone { favorite(c.key, false) }
        until("and what to do where there is none") { desk.empty?.contains("favorite") == true }
        Hands.picture("change-15-none")
    }

    @Test
    fun g_aGroupIsRenamedMovedInTimeAndMadeForEverybody() {
        press(KEYCODE_DPAD_LEFT)
        until("the groups") { desk.on == On.GROUPS }
        while (desk.groups[desk.roll.index].id != "kids") press(KEYCODE_DPAD_DOWN)
        menu("Rename this group")
        Thread.sleep(1200)
        repeat(6) { Hands.press(KEYCODE_DEL) }
        Hands.shell("input text Milas")
        press(KEYCODE_BACK)
        Hands.walkTo("Save")
        press(KEYCODE_DPAD_CENTER)
        until("in the column") { desk.groups.first { it.id == "kids" }.name == "Milas" }
        Hands.picture("change-16-group-renamed")
        menu("Rename this group")
        Hands.walkTo("Use original")
        Hands.sees("Kids")
        press(KEYCODE_DPAD_CENTER)
        until("its own name") { desk.groups.first { it.id == "kids" }.name == "Kids" }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo(Menus.SHIFT_TIMES) // of the group, which has it in its own menu
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("with this change")
        press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)
        Hands.sees("1 hour earlier")
        Hands.picture("change-17-group-offset")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("now show 1 hour earlier")
        val some = phone { guide("kids", limit = 3) }.channels.map { it.key }
        Hands.eventually("every one of them") { some.all { phone { channel(it) }.edit?.shift == -60 } }
        undo()
        Hands.eventually("and back") { some.all { (phone { channel(it) }.edit?.shift ?: 0) == 0 } }
        // A group for everybody, and away with it again.
        press(KEYCODE_DPAD_LEFT)
        until("the groups again") { desk.on == On.GROUPS }
        menu("New group")
        Hands.sees("For the household")
        Thread.sleep(1200)
        Hands.shell("input text Breakfast")
        press(KEYCODE_BACK)
        Hands.walkTo("For the household")
        Hands.picture("change-18-new-group")
        press(KEYCODE_DPAD_CENTER)
        until("there it is") { desk.groups.any { it.name == "Breakfast" && it.kind == "house" } }
        press(KEYCODE_BACK)
        until("the grid") { desk.on == On.GRID }
        val c = row(0)
        menu("Add to list")
        Hands.walkTo("Breakfast")
        press(KEYCODE_DPAD_CENTER)
        until("in it") { desk.groups.first { it.name == "Breakfast" }.count == 1 }
        press(KEYCODE_BACK, KEYCODE_BACK)
        phone { addList("Mine alone", emptyList()) }
        group(desk.groups.first { it.name == "Breakfast" }.id)
        menu("Add to list")
        Hands.walkTo("To Mine alone")
        Hands.picture("change-19-move")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("from Breakfast to Mine alone")
        Hands.eventually("moved") { phone { lists() }.first { it.name == "Mine alone" }.keys == listOf(c.key) && phone { groups() }.groups.first { it.name == "Breakfast" }.keys.isEmpty() }
    }

    @Test
    fun h_manyAtOnce() {
        group("kids")
        val total = desk.grid.listings.total
        val all = rows(minOf(5, total))
        menu("Edit multiple channels")
        until("ticks") { desk.editing is Marking }
        press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.sees("2 selected")
        Hands.picture("change-20-many")
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("2 channels selected")
        Hands.focusOn("Lock")
        Hands.picture("change-21-many-menu")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees(tallylamp.tv.settings.PIN_OPTION)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Continue with Ada's PIN")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Lock 2 channels?")
        Hands.picture("change-22-sure")
        assertTrue("nothing has happened before the answer", phone { changedChannels() }.isEmpty())
        press(KEYCODE_DPAD_CENTER)
        until("locked, and the ticks are over") { desk.editing == null && row(0).shut && row(1).shut }
        Hands.sees("2 channels locked")
        Hands.eventually("the house") { phone { changedChannels() }.filter { it.edit.locked }.map { it.card.key }.toSet() == all.take(2).toSet() }
        runBlocking { for (k in all.take(2)) e.phone.restoreChannel(k) }
        until("open") { !row(0).shut }
        // The others instead, and their programs all by the same.
        menu("Edit multiple channels")
        until("ticks") { desk.editing is Marking }
        press(KEYCODE_DPAD_CENTER)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Invert selection")
        press(KEYCODE_DPAD_CENTER)
        until("all but one") { (desk.editing as Marking).count == total - 1 }
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo(Menus.SHIFT_TIMES)
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Left and Right change by 30 minutes")
        press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees("now show 30 minutes later")
        Hands.eventually("the house has them") { phone { changedChannels() }.count { it.edit.shift == 30 } == total - 1 }
        undo()
        Hands.eventually("and lets go of them") { phone { changedChannels() }.none { it.edit.shift != 0 } }
        // Hidden and shown again with Undo.
        menu("Edit multiple channels")
        until("ticks") { desk.editing is Marking }
        press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        e.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Hide")
        press(KEYCODE_DPAD_CENTER)
        Hands.sees("Hide 2 channels?")
        press(KEYCODE_DPAD_CENTER)
        until("two fewer") { desk.editing == null && desk.grid.listings.total == total - 2 }
        undo()
        until("all of them") { desk.grid.listings.total == total }
    }
}
