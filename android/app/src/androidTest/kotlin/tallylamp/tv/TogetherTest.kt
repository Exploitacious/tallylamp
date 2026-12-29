package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Answer
import tallylamp.core.house.Doorkeeper
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.keys.KeyPreset
import tallylamp.core.pages.Page
import tallylamp.core.settings.Group
import tallylamp.core.tune.Phase
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.RecordRequest
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.pictures.PicturesOnTvTest

/**
 * Where one thing meets another: a second picture and another app before a lock, the settings when the time of a PIN runs out, one menu for one recording wherever it stands, and the keys of the app somebody has used
 * for years (app/evening.sh tallylamp.tv.TogetherTest).
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class TogetherTest {
    private val tv = Evening.tv
    private val desk get() = tv.pictures
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }
    private val b by lazy { Evening.channels[1] }

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun <T> phone(what: suspend HouseClient.() -> Answer<T>): T = runBlocking { Evening.phone.what() }.let { (it as? Good)?.value ?: throw AssertionError("the house said $it") }
    private fun types(pin: String) {
        for (d in pin) Hands.press(KEYCODE_0 + (d - '0'))
        Hands.press(KEYCODE_DPAD_CENTER)
    }

    private fun rules(minutes: Int = 0, settings: Boolean = false) = Hands.onMain { Evening.hub.boot.value!!.screen!!.id }.let { id -> phone { saveLocks(id, LockRules(minutes, start = false, settings = settings)) } }

    @Before
    fun begins() {
        Evening.begins()
        // The phone is a shared one, and is asked too. Ada has the PIN (app/evening.sh).
        Evening.phone.door = Doorkeeper { no -> runBlocking { Evening.phone.unlock("1357", if (no.key.isEmpty()) "settings" else "channels", no.key) } is Good }
        Hands.onMain {
            desk.strict = false // no emulator has a chip for a second picture
            desk.closes()
        }
    }

    @After
    fun over() {
        rules()
        for (c in phone { past { changedChannels() } }) phone { restoreChannel(c.card.key) }
        Hands.onMain { tv.sheets.clear(); desk.closes(); tv.settings.change { it.with(KeyPreset.OURS.keys) } }
    }

    private fun lock(key: String) {
        phone { changeChannel(key, ChannelChange(locked = true)) }
        Hands.until("the arrows know it") { Evening.hub.lineup.value?.get(key)?.lock == "shut" }
    }

    @Test
    fun a_aLockedChannelBesideAMovie() {
        val film = PicturesOnTvTest.films[0]
        lock(b.key)
        Hands.onMain { tv.watch(film) }
        Evening.plays("the movie", film.key)
        Hands.until("a channel may come in, also one that is locked") { desk.offers?.free == true && desk.can(Evening.hub.lineup.value!!.get(b.key)!!) != null }
        Evening.button("corner")
        Hands.sees("You can add one more live channel.")
        Hands.walkTo(b.title)
        assertTrue("it says so before anybody presses: ${Hands.focused}", "Locked" in Hands.focused)
        Hands.shot("t01-a-locked-one-beside")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("${b.title} is locked")
        Hands.shot("t02-its-pad")
        // Whoever leaves it be has what they had.
        Hands.press(KEYCODE_BACK)
        Hands.until("no pad, and no second picture") { tv.locks.asks == null && !desk.several }
        assertEquals("the movie has not noticed", Phase.PLAYING, state.phase)
        Hands.onMain { desk.add(Evening.hub.lineup.value!!.get(b.key)!!) }
        Hands.sees("${b.title} is locked")
        types("1357")
        Hands.until("one PIN and it is there, in the corner", 60_000) { desk.small?.let { it.state.phase == Phase.PLAYING && it.player.state.value.picture.shown > 5 && it.state.session?.key == b.key } == true }
        assertEquals(film.key, state.card?.key)
        Hands.shot("t03-beside")
    }

    @Test
    fun b_aLockedChannelInAnotherApp() {
        lock(b.key)
        Hands.shell("logcat -c")
        val app = Hands.onMain { tv.outside.apps.first { it.name == "Other player" } }
        Hands.onMain { tv.outside.plays(app, tallylamp.core.wire.Target(b.key), b) }
        Hands.sees("${b.title} is locked")
        types("1357")
        Hands.eventually("the other app has it") { "fetched status=200" in Hands.shell("logcat -d -s OtherPlayer:I") }
        Hands.shell("input keyevent $KEYCODE_BACK")
        Hands.until("back in the app") { tv.isShown }
    }

    @Test
    fun c_theKeysOfTheOtherAppInTheGuide() {
        Hands.onMain { tv.settings.change { it.with(KeyPreset.TIVIMATE.keys) } }
        Evening.watch(a)
        Hands.onMain { tv.open(Page.Guide) }
        Hands.until("the guide, on what is on") { GuideDesk.now?.grid?.channel?.key == a.key }
        Hands.hold(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.sees("Play in another app")
        Hands.sees("Other player")
        assertEquals("nothing was paused by it", false, Hands.onMain { state.paused })
        Hands.shot("t10-held-play-in-the-guide")
        Evening.shut()
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("pressed it says what the program is about") { tv.sheets.any }
        Evening.shut()
    }

    @Test
    fun d_oneMenuForOneRecording() {
        val now = System.currentTimeMillis() / 1000
        val r = phone { record(RecordRequest(channel = a.key, start = now - 30, stop = now + 6, title = "The Quiet Harbor", fromReel = true, padStart = 0, padStop = 0)) }
        Thread.sleep(8000)
        runBlocking { Evening.phone.stopRecording(r.id) } // or it is over already
        Hands.until("it is here", 90_000) { tv.keeping.all?.any { it.id == r.id && it.state in setOf("done", "partial") } == true }
        Evening.watch(b)
        Hands.until("it can stand beside what is on") { tv.keeping.all!!.first { it.id == r.id }.card.let(desk::can) != null }
        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("The Quiet Harbor")
        Hands.walkTo("The Quiet Harbor")
        fun menu(): List<String> {
            Hands.hold(KEYCODE_DPAD_CENTER)
            Hands.until("its menu") { tv.sheets.any }
            Hands.sees("Add to multiview")
            Hands.sees("Play in another app")
            val lines = Hands.words.split(" | ")
            Evening.shut()
            return lines
        }
        val here = menu()
        Hands.shot("t20-recordings")
        // The same on any other page that has a card of it.
        Hands.onMain { tallylamp.tv.cards.Acts(tv, Evening.hub).menu(tv.keeping.all!!.first { it.id == r.id }.card) }
        Hands.sees("Add to multiview")
        Hands.shot("t21-anywhere-else")
        for (line in listOf("Play", "Mark as watched", "Play in another app", "Auto-delete", "Delete")) {
            assertTrue("$line: $here", line in here)
            assertTrue("$line on any other page", line in Hands.words.split(" | "))
        }
        Evening.shut()
        phone { removeRecording(r.id) }
    }

    @Test
    fun e_theTimeOfAPinIsOverInTheSettings() {
        rules(minutes = 10, settings = true)
        Hands.until("the TV knows") { Evening.hub.boot.value?.locks?.settings == true }
        Hands.onMain { tv.open(Page.Settings(Group.HOUSE.name)) }
        Hands.sees("Settings are locked")
        types("1357")
        Hands.sees("Provider connection")
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo("OpenSubtitles")
        runBlocking { Evening.hub.client.lockAgain() } // as after ten minutes
        // Whoever comes back to the page from another one is not shown out. The one line that needs the house's word says that it is locked.
        Hands.press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_UP)
        Thread.sleep(700)
        Hands.press(KEYCODE_DPAD_DOWN)
        Thread.sleep(700)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.walkTo("OpenSubtitles")
        assertTrue("it says so: ${Hands.focused}", "Locked" in Hands.focused)
        Hands.shot("t30-a-service-is-locked")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("This needs a PIN")
        Hands.press(KEYCODE_BACK)
        Hands.until("no pad, and nothing behind it") { tv.locks.asks == null && !tv.sheets.any }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("This needs a PIN")
        types("1357")
        Hands.sees(tallylamp.tv.services.OS_NEEDS_KEY)
        Evening.shut()
    }

    /** A row that comes while the sheet is open goes in above the one with the ring, which stays on what it was on: OK adds what was ringed. */
    @Test
    fun f_aRowThatComesLateLeavesTheRingOnItsRow() {
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
        fun recorded(of: tallylamp.core.wire.Card, title: String) {
            val now = System.currentTimeMillis() / 1000
            val r = phone { record(RecordRequest(channel = of.key, start = now - 30, stop = now + 6, title = title, fromReel = true, padStart = 0, padStop = 0)) }
            Thread.sleep(8000)
            runBlocking { Evening.phone.stopRecording(r.id) } // or it is over already
        }
        Evening.watch(a)
        Thread.sleep(8000)
        recorded(a, "The Quiet Harbor")
        Hands.until("it is here", 90_000) { tv.keeping.all?.any { it.state in setOf("done", "partial") } == true }
        Evening.watch(b)
        Hands.until("it can stand beside what is on") { desk.offers?.rows.orEmpty().any { r -> r.cards.any { it.title == "The Quiet Harbor" } } }
        Evening.button("corner")
        Hands.walkTo("The Quiet Harbor")
        // A newer one stands before it in the list, and the TV asks again by itself.
        recorded(b, "A Second One")
        Hands.sees("A Second One", 90_000)
        Thread.sleep(700)
        assertTrue("the ring is where it was: ${Hands.focused}", "The Quiet Harbor" in Hands.focused)
        Hands.shot("t25-a-row-came")
        Evening.shut()
        for (r in phone { recordings() }) phone { removeRecording(r.id) }
    }
}
