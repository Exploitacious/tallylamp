package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Person
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.settings.Theme
import tallylamp.tv.frame.GUIDE_NAME
import tallylamp.tv.frame.WATCHLIST_NAME
import tallylamp.tv.kit.Clipped
import tallylamp.tv.settings.AGAIN
import tallylamp.tv.settings.ANDROIDS
import tallylamp.tv.settings.END_LATE
import tallylamp.tv.settings.FIRST
import tallylamp.tv.settings.IDENTIFY
import tallylamp.tv.settings.LONG
import tallylamp.tv.settings.MOVES
import tallylamp.tv.settings.PERMISSION
import tallylamp.tv.settings.PIN_FOR_SETTINGS
import tallylamp.tv.settings.PRESS_A_BUTTON
import tallylamp.tv.settings.REFRESH_LISTS
import tallylamp.tv.settings.RESET_ALL
import tallylamp.tv.settings.SAME
import tallylamp.tv.settings.SHORT
import tallylamp.tv.settings.newPinSays
import tallylamp.tv.settings.subtitlesSay

/** Settings with the keys of a remote, against the real house (app/evening.sh tallylamp.tv.SettingsOnTvTest). */
class SettingsOnTvTest {
    private val h = HouseHands.it

    @get:Rule
    val sees = Hands.WhenItFails()
    private val tv get() = h.tv
    private val s get() = tv.settings.now

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { tv.settings.change { Settings() } }
    }

    @After
    fun end() = Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }

    private fun open(g: Group) {
        fresh()
        Hands.onMain { tv.open(Page.Settings(g.name)) }
        Hands.focusOn(g.label)
    }

    /** Home, and no way back to where the last test was. */
    private fun fresh() {
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(400) // the page is really gone, and does not only seem so between two frames
    }

    private companion object {
        const val MARGINS = "Screen margins"
        const val KEYS_LINE = "Customize remote buttons"
    }

    private fun into(what: String) {
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo(what)
    }

    @Test
    fun everyPartIsThereAndLeftAndBackLeadOut() {
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel")
        open(Group.THIS_TV)
        for (i in 0 until 20) { // a part in which nothing can be chosen yet is not there
            val at = Hands.focused
            Thread.sleep(700) // what the house says about it is here
            h.shot("s-%02d-${at.trim().lowercase().replace(' ', '-')}".format(i))
            Hands.press(KEYCODE_DPAD_DOWN)
            if (Hands.focused == at) break
        }
        Hands.focusOn(Group.ABOUT.label)
        for (i in 1..4) Hands.press(KEYCODE_DPAD_UP)
        val here = Hands.focused
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_DOWN)
        val line = Hands.focused
        assertTrue("into the choices: $line", line != here)
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.focusOn(here.trim())
        Hands.press(KEYCODE_DPAD_RIGHT)
        assertEquals("and back to the line they were at", line, Hands.focused)
        h.back()
        Hands.focusOn(here.trim())
        assertEquals(Page.Settings(), tv.pages.top.let { if (it is Page.Settings) Page.Settings() else it })
        assertEquals("nothing was changed by going around", Settings(), s)
        h.back()
        Hands.until("Back leaves the page") { tv.pages.top == Page.Home }
    }

    /** Each part from its first line to its last, at every text size: a picture of each screenful, and no line of words cut through. */
    @Test
    fun everyPartReadsWithSmallText() = everyPartReads(Size.SMALL)

    @Test
    fun everyPartReadsWithNormalText() = everyPartReads(Size.NORMAL)

    @Test
    fun everyPartReadsWithLargeText() = everyPartReads(Size.LARGE)

    /** Down every part of the settings, line by line: a long way, so each size goes by itself. */
    private fun everyPartReads(size: Size) {
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel")
        val cut = java.util.concurrent.ConcurrentSkipListSet<String>()
        try {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, size) } }
            for (g in Group.entries) {
                Clipped.hears = { cut += "$size ${g.name}: ${it.take(60)}" }
                open(g)
                Thread.sleep(700) // what the house says about it is here
                val name = "p-${size.id}-${g.name.lowercase()}"
                Hands.press(KEYCODE_DPAD_RIGHT)
                h.shot("$name-0")
                var was = ""
                var n = 0
                while (Hands.focused != was && n < 60) {
                    was = Hands.focused
                    Hands.press(KEYCODE_DPAD_DOWN)
                    if (++n % 6 == 0) h.shot("$name-${n / 6}")
                }
                if (n % 6 > 1) h.shot("$name-end")
            }
        } finally {
            Clipped.hears = null
        }
        assertEquals("no words are cut through", emptyList<String>(), cut.toList())
    }

    /**
     * The help beside a setting of the start is the longest there is, with the order in which the app decides under it. It does not scroll, so with large words and margins all of it has to stand
     * there, down to what a long press does. The menu at the side does not scroll either: its last entry was squeezed to a sliver under the lamp.
     */
    @Test
    fun theHelpOfTheStartReadsWholeWithLargeWordsAndMargins() {
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel")
        val cut = LinkedHashSet<String>()
        for ((opens, margin) in listOf(Opens.HOME to 4, Opens.LAST to 4, Opens.LAST to 8)) {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.ThisTv.sides, margin).with(All.ThisTv.ends, margin).with(All.ThisTv.opens, opens) } }
            open(Group.THIS_TV)
            val menu = Hands.heights("Search", "Home", GUIDE_NAME, "Events", "Movies", "Shows", "Recordings", WATCHLIST_NAME, "Settings")
            assertEquals("the menu at the side, with margin $margin", 9, menu.size)
            assertEquals("no entry of it is squeezed", emptyMap<String, Int>(), menu.filterValues { it < 26 * tv.app.resources.displayMetrics.density })
            Hands.press(KEYCODE_DPAD_RIGHT)
            for (of in listOfNotNull(All.ThisTv.opens, All.ThisTv.asLeft, All.ThisTv.resume.takeIf { opens != Opens.HOME })) {
                h.goTo(of.label)
                Thread.sleep(500) // the help comes a moment after the ring
                h.shot("s-50-start-${opens.name.lowercase()}-$margin-${of.id}")
                cut += Hands.cut.map { "$opens, margin $margin, ${of.id}: ${it.take(70)}" }
            }
            // The longest help of the household's part has a code for a phone under it.
            open(Group.HOUSE)
            Hands.press(KEYCODE_DPAD_RIGHT)
            h.goTo("Automatic backups")
            Thread.sleep(800)
            h.shot("s-50-start-${opens.name.lowercase()}-$margin-backups")
            cut += Hands.cut.map { "margin $margin, backups: ${it.take(70)}" }
        }
        assertEquals("no words are cut", emptyList<String>(), cut.toList())
    }

    @Test
    fun aChoiceIsSeenAtOnceAndHeldItIsAsItWas() {
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel")
        open(Group.PICTURE)
        into(All.Picture.shape.label)
        h.ok()
        Hands.focusOn(PictureShape.FIT.label)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        assertEquals("moving is not choosing", PictureShape.FIT, s[All.Picture.shape])
        h.ok()
        Hands.until("chosen") { s[All.Picture.shape] == PictureShape.ZOOM }
        h.shot("s-20-shape")
        Hands.focusOn(PictureShape.ZOOM.label) // it stays, for trying the next one
        h.back()
        Hands.focusOn(All.Picture.shape.label)
        Hands.sees(All.Picture.zoom.label) // which means something only now
        h.goTo(All.Picture.zoom.label)
        h.ok()
        for (i in 0 until 60) if (Hands.focused.trim() != "115%") Thread.sleep(50) // the dial, and not the line it was opened from
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        assertEquals(125, s[All.Picture.zoom])
        h.shot("s-21-dial")
        Hands.hold(KEYCODE_DPAD_RIGHT, 1500)
        assertEquals("held to the end, and no further", 150, s[All.Picture.zoom])
        h.ok()
        Hands.focusOn(All.Picture.zoom.label)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Reset this setting")
        h.shot("s-22-hold")
        h.ok()
        Hands.until("as it was") { s[All.Picture.zoom] == 115 }
        Hands.focusOn(All.Picture.zoom.label)
        h.goTo(All.Picture.matchFilms.label)
        h.ok()
        assertFalse("a switch turns with OK", s[All.Picture.matchFilms])
    }

    @Test
    fun whatGoesWithThePersonGoesToTheHouse() {
        open(Group.AUDIO)
        into("${Person.subtitles.label} ${subtitlesSay("auto")}")
        h.ok()
        Hands.focusOn(subtitlesSay("auto"))
        h.goTo("French")
        h.ok()
        Hands.until("at once") { h.hub.prefs?.subtitles == "fr" }
        h.back()
        h.goTo(Person.languages.label, KEYCODE_DPAD_UP)
        h.ok()
        h.goTo("Spanish")
        h.ok()
        Hands.until("a second language") { h.hub.prefs?.languages == listOf("en", "es") }
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.sees(MOVES)
        h.shot("s-23-languages")
        Hands.press(KEYCODE_DPAD_UP)
        Hands.until("carried to the front") { h.hub.prefs?.languages == listOf("es", "en") }
        Hands.focusOn("Spanish")
        h.ok()
        h.ok()
        Hands.until("taken out again") { h.hub.prefs?.languages == listOf("en") }
        kotlinx.coroutines.runBlocking {
            for (i in 0 until 50) if ((h.phone.prefs() as tallylamp.core.house.Good).value.let { it.subtitles == "fr" && it.languages == listOf("en") }) return@runBlocking else kotlinx.coroutines.delay(100)
            throw AssertionError("a phone does not see it")
        }
        Hands.onMain { h.hub.prefer { it.copy(subtitles = "auto") } }
    }

    @Test
    fun theLookChangesUnderTheirEyesAndTheMarginsHaveCorners() {
        open(Group.LOOK)
        into(All.Look.theme.label)
        h.ok()
        Hands.focusOn(Theme.EVENING.label)
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.until("black") { s[All.Look.theme] == Theme.BLACK }
        h.back()
        h.goTo(All.Look.accent.label)
        h.ok()
        h.goTo("Amber")
        h.ok()
        h.shot("s-24-black-and-amber")
        open(Group.THIS_TV)
        into(MARGINS)
        h.ok()
        Hands.focusOn("Margins 0 and 0")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
        assertEquals(3 to 1, s[All.ThisTv.sides] to s[All.ThisTv.ends])
        h.shot("s-25-margins")
        h.ok()
        Hands.focusOn(MARGINS)
        h.shot("s-26-with-margins")
    }

    @Test
    fun aKeyIsPressedAndGivenSomethingElse() {
        open(Group.REMOTE)
        into(KEYS_LINE)
        h.ok()
        Hands.focusOn(IDENTIFY)
        h.shot("s-30-keys")
        h.ok()
        Hands.sees(PRESS_A_BUTTON)
        h.shot("s-31-press")
        Hands.press(KEYCODE_MEDIA_REWIND)
        Hands.sees("Rewind")
        Hands.focusOn(SHORT)
        h.shot("s-32-rewind")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn(LONG)
        h.ok()
        Hands.focusOn(SAME)
        h.goTo("Last channel watched")
        h.shot("s-33-actions")
        h.ok()
        Hands.until("held it is the last channel") { s.keys.action(Place.WATCHING, Key.REWIND, Press.HOLD) == Action.CHANNEL_LAST }
        Hands.focusOn(LONG)
        h.back()
        Hands.focusOn("Rewind")
        h.shot("s-34-changed")

        // ---- nobody locks themselves out ----
        Hands.press(KEYCODE_DPAD_RIGHT) // nothing is there, and nothing happens
        h.goTo(IDENTIFY, KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees(PRESS_A_BUTTON)
        Hands.press(KEYCODE_BACK) // also Back is a key somebody can mean
        Hands.focusOn(SHORT)
        assertTrue("still here", tv.pages.top is Page.Settings)
        Hands.onMain { // the guide is left by Back and by Guide alone
            val held = s.keys.with(Place.GUIDE, Key.BACK, Press.HOLD, null) ?: error("that alone is allowed")
            tv.settings.change { it.with(held) }
        }
        h.back()
        h.goTo("Full screen", KEYCODE_DPAD_UP) // the places
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("the keys of the guide") { "Earlier" in Hands.words }
        h.goTo("Back")
        h.ok()
        Hands.focusOn(SHORT)
        h.ok()
        h.goTo(ANDROIDS, KEYCODE_DPAD_UP, most = 100)
        h.ok()
        Hands.sees("Assign Back")
        h.shot("s-35-not-this-one")
        assertNotNull(s.keys.action(Place.GUIDE, Key.BACK, Press.SHORT))
        h.back()
        h.back()
        h.goTo(RESET_ALL)
        h.ok()
        Hands.focusOn("Cancel")
        h.goTo(RESET_ALL, KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.until("all as it was") { s.keys == KeyMap.DEFAULT }
        h.back()
        Hands.focusOn(KEYS_LINE)
    }

    @Test
    fun aKeyNobodyKnowsCanBeAdded() {
        fresh()
        Hands.onMain { tv.open(Page.Settings(tallylamp.tv.settings.KEYS)) }
        Hands.focusOn(IDENTIFY)
        h.ok()
        Hands.sees(PRESS_A_BUTTON)
        Hands.press(KEYCODE_BUTTON_12)
        Hands.sees("Button 199")
        h.ok()
        h.goTo("Search")
        h.ok()
        Hands.until("it does something now") { s.keys.action(Place.WATCHING, Key("code:199"), Press.SHORT) == Action.SEARCH }
        h.back()
        Hands.focusOn("Button 199")
        h.shot("s-36-added")
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel")
        Thread.sleep(500)
        Hands.press(KEYCODE_BUTTON_12)
        Hands.until("and does it: ${Hands.onMain { tv.keys.heard.takeLast(3).toList() }}", 8000) { tv.pages.top is Page.Search }
    }

    @Test
    fun theHouseIsForGrownUps() {
        open(Group.HOUSE)
        Hands.sees("Provider connection")
        h.shot("s-40-house")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo("Automatic backups")
        h.shot("s-44-backup")
        h.goTo("Sam's phone", KEYCODE_DPAD_UP)
        h.shot("s-41-screens")
        h.ok()
        Hands.focusOn(FIRST)
        assertEquals("what the switch does is read to its end", emptyList<String>(), Hands.cut.filter { it.startsWith("Starting a stream here") })
        h.ok()
        Thread.sleep(600)
        h.shot("s-42-screen")
        assertTrue("the house has it", kotlinx.coroutines.runBlocking { (h.phone.screens() as tallylamp.core.house.Good).value }.first { it.name == "Sam's phone" }.first)
        h.ok()
        h.back()
        open(Group.HOUSE)
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.sees(tallylamp.tv.settings.ACTIVITY_LOG)
        h.shot("s-43-log")
        h.back()
        // The same page for a child: nothing in it that the house would refuse.
        kotlinx.coroutines.runBlocking { (h.phone.addPerson(tallylamp.core.wire.ProfileRequest("Mila", "kid")) as? tallylamp.core.house.Failed)?.let { no -> if (no.code != "adults_need_pins") error(no.say) } }
    }

    @Test
    fun aLockAsksForThePinAndAWrongOneIsWrong() {
        open(Group.PEOPLE)
        h.shot("s-50-people")
        into(PIN_FOR_SETTINGS)
        h.ok()
        Hands.sees(tallylamp.tv.settings.PIN_OPTION) // Ada has one already
        h.shot("s-51-needs-a-pin")
        h.ok()
        Hands.sees(newPinSays("Sam"))
        Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8)
        h.shot("s-52-new-pin")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees(AGAIN)
        Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8, KEYCODE_DPAD_CENTER)
        Hands.until("the lock is on, and the house has it") { h.hub.boot.value!!.let { it.locks!!.settings && it.profile!!.hasPin } }
        Thread.sleep(1000)
        fresh()
        Thread.sleep(1000) // it closes behind whoever leaves
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.sees("Settings are locked") // the pad says it
        h.shot("s-53-door")
        Hands.press(KEYCODE_1, KEYCODE_1, KEYCODE_1, KEYCODE_1, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees("Incorrect PIN")
        Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8, KEYCODE_DPAD_CENTER)
        Hands.focusOn(Group.THIS_TV.label)
        fresh()
        Thread.sleep(1000)
        val screen = h.hub.boot.value!!.screen!!.id
        fun rules(minutes: Int, settings: Boolean) = kotlinx.coroutines.runBlocking { assertTrue(h.phone.saveLocks(screen, tallylamp.core.wire.LockRules(minutes, false, settings)) is tallylamp.core.house.Good) }
        rules(30, true)
        Hands.until("the TV knows") { h.hub.boot.value!!.locks!!.minutes == 30 }
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.sees("Settings are locked") // the time begins with the PIN
        Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8, KEYCODE_DPAD_CENTER)
        Hands.focusOn(Group.THIS_TV.label)
        fresh()
        Thread.sleep(1000)
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.focusOn(Group.THIS_TV.label) // for half an hour it counts
        rules(0, false)
        kotlinx.coroutines.runBlocking { h.phone.savePerson(h.hub.boot.value!!.profile!!.id, tallylamp.core.wire.ProfileRequest("Sam", "adult", pin = "")) }
    }

    @Test
    fun whatIsAskedOfTheHouseIsDone() {
        open(Group.HOUSE)
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo(REFRESH_LISTS)
        h.ok()
        Hands.sees("Refreshing channels")
        open(Group.RECORDINGS)
        into(END_LATE)
        h.ok()
        h.goTo("15 minutes")
        h.ok()
        Hands.until("the whole house runs over") { kotlinx.coroutines.runBlocking { (h.phone.houseSettings() as tallylamp.core.house.Good).value.padStop == 15 } }
        kotlinx.coroutines.runBlocking { (h.phone.houseSettings() as tallylamp.core.house.Good).value.let { h.phone.saveHouse(it.copy(padStop = 5)) } }
        open(Group.TITLES)
        into(All.Titles.shown.label)
        h.ok()
        Hands.until("gone from the menu") { !s[All.Titles.shown] }
        Thread.sleep(400)
        h.shot("s-60-no-movies")
        assertTrue("no entry for movies in the menu: ${Hands.words}", Hands.words.split(" | ").none { it == "Movies" })
    }

    /** A switch that needs Android's leave stays off until that is there (it was turned on at once, and did nothing). */
    @Test
    fun aSwitchThatNeedsPermissionWaitsForIt() {
        fun leave(mode: String) = Hands.shell("appops set ${h.app.packageName} SYSTEM_ALERT_WINDOW $mode")
        leave("ignore")
        try {
            open(Group.THIS_TV)
            into(All.ThisTv.boot.label)
            h.ok()
            Hands.sees(PERMISSION)
            h.shot("s-27-permission")
            h.goTo("Cancel", KEYCODE_DPAD_RIGHT) // two answers stand beside each other
            h.ok()
            assertFalse("not without the leave", s[All.ThisTv.boot])
            h.goTo(All.ThisTv.boot.label)
            h.ok()
            Hands.sees(PERMISSION)
            leave("allow")
            Hands.sees("Permission granted")
            Hands.until("chosen now") { s[All.ThisTv.boot] }
            h.ok()
        } finally {
            leave("default")
        }
    }

    /** Without the preview there is no small picture to play into, so OK plays on the full screen. */
    @Test
    fun okFillsTheScreenWithoutThePreview() {
        Hands.onMain { tv.settings.change { it.with(All.Guide.window, false) } }
        fresh()
        Hands.onMain { tv.open(Page.Guide) }
        Hands.until("the guide stands on what is on") { tallylamp.tv.guide.GuideDesk.now?.grid?.channel != null }
        Thread.sleep(1500)
        h.ok()
        Hands.until("full screen with one press") { tv.pages.top == Page.Watching }
    }

    /** The order in which the app starts stands beside what goes into it. */
    @Test
    fun theStartScreenSaysWhatGoesBeforeIt() {
        open(Group.THIS_TV)
        into(All.ThisTv.opens.label)
        Hands.sees("When Tallylamp comes up:")
        Hands.sees("Back within 5 minutes")
        h.shot("s-28-start-order")
    }

    /** "Switch to Ada" switches to Ada, by her PIN, without asking which again. */
    @Test
    fun switchingToAProfileFromItsLineAsksOnlyForItsPin() {
        open(Group.PEOPLE)
        into("Ada")
        h.ok()
        h.goTo("Switch to Ada")
        h.ok()
        Hands.sees("Enter Ada")
        Hands.press(KEYCODE_1, KEYCODE_3, KEYCODE_5, KEYCODE_7, KEYCODE_DPAD_CENTER)
        Hands.until("Ada watches") { h.hub.boot.value?.profile?.name == "Ada" }
        h.begin() // and Sam again, for the next test
    }

    /** A sheet with nothing in it to choose still has the ring somewhere, or the remote seems to have died. */
    @Test
    fun aSheetWithNothingToChooseCanStillBeClosed() {
        for (x in runBlocking { (h.phone.hiddenThings() as Good).value }.let { it.groups.map { g -> g.key } + it.channels.map { c -> c.key } }) runBlocking { h.phone.hidden(x, false) }
        open(Group.CHANNELS)
        into(tallylamp.tv.settings.HIDDEN)
        h.ok()
        Hands.sees("Nothing is hidden")
        Hands.focusOn("Close")
        h.ok()
        Hands.until("the sheet is gone") { !tv.sheets.any }
    }

    /** A sheet follows what another device changes, and one choice about a profile changes that and nothing else of it. */
    @Test
    fun whatAnotherDeviceChangesStandsAndIsFollowed() {
        val (a, b) = h.channels
        fun <T> ask(what: suspend () -> tallylamp.core.house.Answer<T>): T = kotlinx.coroutines.runBlocking { (what() as Good).value }
        for (key in ask { h.phone.hiddenThings() }.channels.map { it.key }) ask { h.phone.hidden(key, false) }
        ask { h.phone.hidden(a.key, true) }
        try {
            open(Group.CHANNELS)
            into(tallylamp.tv.settings.HIDDEN)
            h.ok()
            Hands.sees(a.title)
            ask { h.phone.hidden(b.key, true) }
            Hands.sees(b.title)
        } finally {
            Hands.onMain { tv.sheets.clear() }
            ask { h.phone.hidden(listOf(a.key, b.key), false) }
        }

        val who = h.hub.boot.value!!.profiles.first { it.name != h.hub.boot.value!!.profile!!.name }
        try {
            open(Group.PEOPLE)
            into(who.name)
            h.ok()
            h.goTo("Color")
            h.ok()
            ask { h.phone.savePerson(who.id, tallylamp.core.wire.ProfileRequest(name = "Robin")) }
            val (color, to) = if (who.color == "news") "Green" to "sport" else "Blue" to "news"
            h.goTo(color, if (color == "Blue") KEYCODE_DPAD_UP else KEYCODE_DPAD_DOWN)
            h.ok()
            fun now() = ask { h.phone.boot() }.profiles.first { it.id == who.id }
            Hands.eventually("the color is saved") { now().color == to }
            assertEquals("Robin" to to, now().let { it.name to it.color })
        } finally {
            Hands.onMain { tv.sheets.clear() }
            ask { h.phone.savePerson(who.id, tallylamp.core.wire.ProfileRequest(name = who.name, color = who.color)) }
        }
    }
}
