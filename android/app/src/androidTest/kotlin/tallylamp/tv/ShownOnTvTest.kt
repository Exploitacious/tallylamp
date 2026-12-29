package tallylamp.tv

import android.view.KeyEvent.*
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.ui.Modifier
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Elsewhere
import tallylamp.core.settings.MenuButton
import tallylamp.core.settings.Settings
import tallylamp.core.watch.Shows
import tallylamp.core.watch.recentsOf
import tallylamp.core.wire.Target
import tallylamp.tv.guide.On
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.focusName
import tallylamp.tv.guide.Evening as Guide

/**
 * What is shown and what is selected (app/evening.sh tallylamp.tv.ShownOnTvTest): the ring stays on something whatever goes away, what was typed stays until the server has it, a switch turns the one thing it
 * shows, and nothing lies over what somebody reads.
 */
class ShownOnTvTest {
    @get:Rule
    val fails = Hands.WhenItFails()
    private val g = Guide()
    private val desk get() = checkNotNull(g.desk) { "the guide is not on the screen" }
    private val tv get() = Evening.tv
    private val hub get() = Evening.hub
    private val state get() = Evening.state

    @Before
    fun begins() {
        Evening.begins()
        Hands.onMain { tv.only(Page.Home) }
    }

    @After
    fun over() = Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }

    /** A refusal that comes while the ring is on Undo takes the button away, and the ring goes back to what it came from. */
    @Test
    fun aWarningThatReplacesUndoGivesTheRingBack() {
        Hands.onMain { tv.open(Page.Movies) }
        Hands.until("the movies and the ring") { Hands.ringOn.isNotEmpty() }
        Hands.sees("Everything")
        Hands.press(KEYCODE_DPAD_DOWN)
        Thread.sleep(700)
        val card = Hands.ringOn
        assertTrue("on a movie: $card", card.isNotEmpty() && card != "Everything")
        Hands.onMain { tv.notices.undo("Marked as watched", {}, {}) }
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.until("on Undo") { tv.notices.held && Hands.ringOn == "Undo" }
        Hands.onMain { tv.notices.say("Your server did not take that", Notices.Kind.WARN) }
        Hands.until("back where it was") { Hands.ringOn == card }
        assertFalse("the button is let go", Hands.onMain { tv.notices.held })
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("one poster further") { Hands.ringOn.isNotEmpty() && Hands.ringOn != card }
        // And the warning leaves by itself, which it did not while the page was covered.
        Hands.until("the warning goes", 15_000) { tv.notices.now == null }
        // A write that succeeds says something too.
        val here = Hands.ringOn
        Hands.onMain { tv.notices.undo("Marked as watched", {}, {}) }
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.until("on Undo again") { Hands.ringOn == "Undo" }
        Hands.onMain { tv.notices.say("Added to your watchlist", Notices.Kind.GOOD) }
        Hands.until("back again") { Hands.ringOn == here }
    }

    /** The frame's own rule, on any page and in any sheet: when what has the ring goes away, the nearest thing that stays has it, and not whatever stands first. */
    @Test
    fun theRingGoesToWhatStaysNearestWhenItsThingGoes() {
        val rows = mutableStateListOf("First", "Second", "Third", "Fourth", "Fifth")
        Hands.onMain { tv.sheets.show("rows") { SideSheet("Rows") { for (r in rows) key(r) { ListRow(r, {}, Modifier.focusName(r)) } } } }
        Hands.focusOn("First")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        Hands.focusOn("Third")
        Hands.onMain { rows.remove("Third") }
        Thread.sleep(2000)
        Hands.shot("w-row-gone")
        assertEquals("the one that moved into its place", "Fourth", Hands.ringOn)
        Hands.onMain { rows.remove("Fourth"); rows.remove("Fifth") }
        Hands.until("the last there is") { Hands.ringOn == "Second" }
    }

    /** A row of the bar with nothing left in it is not opened: the ring is on something, and a way back stays for the buttons. */
    @Test
    fun noRowOfTheBarIsOpenedEmpty() {
        Hands.onMain { tv.settings.change { it.with(All.Banner.guideButton, false).with(All.Banner.historyButton, false) } }
        val a = Evening.channels[0]
        Evening.begin(a)
        Hands.onMain { (listOfNotNull(state.previous) + state.recents).forEach { hub.tuner.forgetRecent(it.key) } }
        Hands.until("nothing was on before") { recentsOf(state).isEmpty() }
        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the bar, with the ring on something") { tv.watch.over.shows == Shows.BAR && Hands.ringOn.isNotEmpty() }
        Hands.shot("w-empty-recents")
        Evening.alone()
        Hands.onMain { tv.settings.choose(All.Banner.buttonsOff, MenuButton.entries.map { it.id }) }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("the way back to the buttons") { Hands.ringOn == "Customize player controls" }
        Hands.shot("w-no-buttons")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_DOWN) // the rows are still walked
        Hands.until("there again") { Hands.ringOn == "Customize player controls" }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Search")
        Hands.press(KEYCODE_DPAD_CENTER) // one is on again
        Hands.press(KEYCODE_BACK)
        Hands.until("its row has it") { Hands.ringOn == "Search" }
        // The last one taken off by holding it.
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Hide button")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the way back again") { Hands.ringOn == "Customize player controls" }
    }

    /** A name the server does not take stays typed in its sheet, with what the server said, and can be sent again. */
    @Test
    fun aRefusedNameStaysTyped() {
        g.begin()
        g.guide()
        val c = Hands.onMain { desk.grid.channel!! }
        val long = "A".repeat(200) // a busy machine loses some of what is typed while the keyboard is still coming
        g.hold(KEYCODE_DPAD_CENTER)
        // A channel's name is changed once in years, behind one line.
        Hands.walkTo(tallylamp.core.browse.Menus.EDIT_CHANNEL)
        g.press(KEYCODE_DPAD_CENTER)
        Hands.sees(tallylamp.core.browse.Menus.FOR_HOUSEHOLD)
        Hands.walkTo("Rename")
        g.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Current name: ${c.name}")
        repeat(c.name.length + 2) { Hands.press(KEYCODE_DEL) }
        Thread.sleep(1500)
        Hands.shell("input text $long")
        Hands.until("more than the server takes is typed") { Regex("A{61,}") in Hands.words }
        g.press(KEYCODE_BACK)
        Hands.walkTo("Save")
        g.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Names can be up to 60 characters")
        assertTrue("what was typed is still there", Regex("A{61,}") in Hands.words)
        assertTrue("the sheet is still there", Hands.onMain { tv.sheets.any })
        assertTrue("and the ring is on it: ${Hands.ringOn}", Hands.ringOn.startsWith("Save"))
        Hands.shot("w-name-refused")
        // Shorter, and sent again from the same sheet. The line says what is in it first.
        Hands.walk(KEYCODE_DPAD_UP, "A".repeat(61))
        g.press(KEYCODE_DPAD_CENTER)
        repeat(210) { Hands.press(KEYCODE_DEL) }
        Hands.shell("input text Morning")
        g.press(KEYCODE_ENTER)
        Hands.sees("Renamed ${c.name}")
        Hands.until("the sheet is gone") { !tv.sheets.any }
        runBlocking { g.ok(g.phone.restoreChannel(c.key)) }
    }

    /** Off and on again on this TV leaves a provider's group as it was, and nothing of the profile changes. */
    @Test
    fun aGroupGoesOffAndOnAgainOnThisTv() {
        g.begin()
        g.guide()
        val group = Hands.onMain { g.room.every.first { it.id.startsWith(PROVIDER_GROUP) } }
        g.press(KEYCODE_DPAD_LEFT)
        g.until("in the groups") { desk.on == On.GROUPS }
        g.hold(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Show or hide groups")
        g.press(KEYCODE_DPAD_CENTER)
        Hands.walk(KEYCODE_DPAD_DOWN, group.name, most = 60)
        g.press(KEYCODE_DPAD_CENTER)
        Hands.until("off on this TV") { group.id in tv.settings.now[All.Channels.groupsOff] }
        g.press(KEYCODE_DPAD_CENTER)
        Hands.until("and on again") { group.id !in tv.settings.now[All.Channels.groupsOff] }
        Thread.sleep(500)
        assertEquals("the profile is not touched", emptyList<String>(), runBlocking { g.ok(g.phone.hiddenThings()) }.groups.map { it.key }.filter { it == group.id })
        Hands.shot("w-groups")
    }

    /** A notice keeps off a sheet: off its foot, off its rows. The statistics keep off the bar, a list and a sheet. */
    @Test
    fun nothingLiesOverWhatIsRead() {
        Hands.onMain { tv.keeping.remindAt(Evening.channels[0]) }
        Hands.sees("Set reminder")
        Thread.sleep(500)
        Hands.shot("w-sheet-before")
        assertTrue("the sheet is up: ${Hands.words}", Hands.onMain { tv.sheets.any })
        // It leaves by itself after some seconds, which a busy machine can spend on looking: then it is said again.
        var said: android.graphics.Rect? = null
        for (i in 1..3) {
            Hands.onMain { tv.notices.say("The Covenant of Beatriz Northcott will be recorded today at 8:00 PM, and this sentence goes on") }
            Hands.sees("Covenant of Beatriz")
            Thread.sleep(400)
            said = Hands.where("Covenant of Beatriz") ?: continue
            break
        }
        val notice = checkNotNull(said) { "the sentence is not on the screen" }
        val title = checkNotNull(Hands.where("Set a custom reminder"))
        val foot = checkNotNull(Hands.where("Set reminder"))
        Hands.shot("w-notice-sheet")
        assertTrue("the notice $notice stands left of the sheet, which begins at $title", notice.right <= title.left)
        assertFalse("and off the button $foot", android.graphics.Rect.intersects(notice, foot))
        Hands.onMain { tv.sheets.clear() }

        val a = Evening.channels[0]
        Evening.begin(a)
        Hands.onMain { tv.settings.choose(All.About.facts, true) }
        Evening.alone()
        Hands.sees("Dropped frames")
        Hands.press(KEYCODE_DPAD_UP) // another channel, and its banner
        Hands.until("the banner") { tv.watch.over.shows == Shows.BANNER }
        Thread.sleep(300)
        assertFalse("over the banner: ${Hands.words}", "Dropped frames" in Hands.words)
        Evening.alone()
        Hands.sees("Dropped frames")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("the bar") { tv.watch.over.shows == Shows.BAR }
        Thread.sleep(300)
        assertFalse("over the bar: ${Hands.words}", "Dropped frames" in Hands.words)
        Evening.alone()
        Hands.sees("Dropped frames")
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("a list") { tv.watch.list != null }
        Thread.sleep(500)
        assertFalse("over a list", "Dropped frames" in Hands.words)
        Hands.press(KEYCODE_BACK)
        Hands.until("no list") { tv.watch.list == null }
        Hands.onMain { tv.watch.sheet(tallylamp.tv.watch.WatchSheet.SLEEP) }
        Hands.until("a sheet") { tv.sheets.any }
        Thread.sleep(500)
        assertFalse("over a sheet", "Dropped frames" in Hands.words)
    }

    /** The row says where this channel will really open, and can keep it here when everything else goes to another app. */
    @Test
    fun aChannelSaysWhichPlayerItOpensIn() {
        val a = Evening.channels[0]
        Hands.onMain { tv.settings.choose(All.Picture.elsewhere, Elsewhere.ALWAYS) }
        Hands.onMain { tv.outside.asks(Target(a.key), a) }
        Hands.walkTo("Player for ${a.title}")
        assertTrue("what holds: ${Hands.focused}", "another app" in Hands.focused.lowercase())
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.walkTo("Tallylamp")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("an exception of its own") { tv.settings.now.apart(All.Picture.elsewhere, a.key) == Elsewhere.NEVER }
        Hands.walkTo("Player for ${a.title}")
        assertTrue(Hands.focused, "Tallylamp" in Hands.focused)
        Hands.shot("w-player-for")
    }
}
