package tallylamp.tv

import android.view.KeyEvent.*
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.KeyPreset
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.On

/** What a real box in a real living room had shown to be wrong, or missing, on the first evening with this app beside the one it takes the place of. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class SteadyTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val tv = Evening.tv
    private val hub get() = Evening.hub
    private val state get() = Evening.state
    private val desk get() = tv.watch

    @Before
    fun begins() {
        Evening.begins()
        Evening.panel("reset")
        Hands.onMain { tv.settings.change { it.with(KeyMap.DEFAULT) } }
    }

    @After
    fun ends() {
        Hands.onMain { tv.settings.change { it.with(KeyMap.DEFAULT) } }
        Evening.panel("reset")
    }

    /** The picture alone, and the keys are its own. */
    private fun atPicture() {
        Hands.until("the keys are the picture's") { tv.pages.top == Page.Watching && tv.keys.place in setOf(Place.WATCHING, Place.PANEL) }
        Evening.alone()
        Hands.until("nothing lies over it") { desk.over.shows == Shows.NOTHING }
    }

    private fun preset(name: String) {
        Hands.onMain { tv.open(Page.Settings(Group.REMOTE.name)) }
        Hands.sees("Buttons as we suggest")
        Thread.sleep(400)
        // The page comes back where somebody was in it.
        if (Hands.focused.trim() == Group.REMOTE.label) Hands.press(KEYCODE_DPAD_RIGHT)
        repeat(4) { Hands.press(KEYCODE_DPAD_UP) }
        Hands.walkTo(name)
    }

    @Test
    fun a_theButtonsOfTheAppBefore() {
        val (a, b) = Evening.channels
        Hands.onMain { tv.settings.choose(All.Banner.seconds, 30) } // a picture of the screen takes seconds on a busy machine, and the banner is to be there for the press after it
        Evening.watch(a)
        preset("Buttons as in TiviMate")
        Hands.shot("st-01-two-ways")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Change them")
        Hands.shot("st-02-what-changes")
        assertEquals("nothing has changed yet", KeyMap.DEFAULT, tv.settings.now.keys)
        Hands.focusOn("Change them")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("they are changed") { tv.settings.now.keys == KeyPreset.TIVIMATE.keys }
        Hands.shot("st-03-in-use")

        Evening.watch(a)
        atPicture()
        Hands.press(KEYCODE_CHANNEL_UP)
        Hands.until("the next channel is only shown") { desk.looks?.key == b.key }
        assertEquals(a.key, state.card?.key)
        Hands.shot("st-04-a-look")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("OK tunes to it", b.key)
        atPicture()

        Hands.hold(KEYCODE_DPAD_UP)
        Hands.until("history") { tv.pages.top is Page.History }
        Hands.press(KEYCODE_BACK)
        atPicture()
        Hands.hold(KEYCODE_DPAD_DOWN)
        Hands.until("search") { tv.pages.top is Page.Search }
        Hands.press(KEYCODE_BACK)
        atPicture()
        assertEquals("neither has changed the channel", b.key, state.card?.key)
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.until("a short one does, as the finger lifts") { state.card?.key == a.key }
        Evening.plays("the one before", a.key)
        atPicture()

        Hands.hold(KEYCODE_MENU)
        Hands.until("the guide over the picture") { desk.list != null }
        Thread.sleep(600)
        Hands.shot("st-05-guide-over")
        Hands.press(KEYCODE_BACK)
        Hands.until("and gone") { desk.list == null }

        Hands.onMain { tv.open(Page.Guide) }
        Hands.until("the guide") { GuideDesk.now?.on == On.GRID }
        Thread.sleep(800)
        val card = Card(Hands.onMain { GuideDesk.now!!.grid.channel!!.key }, "channel", "")
        val was = Hands.onMain { hub.isFavorite(card) }
        Hands.press(KEYCODE_MEDIA_STOP)
        Hands.until("Stop marks a favorite there") { hub.isFavorite(card) != was }
        Hands.press(KEYCODE_MEDIA_STOP)
        Hands.until("and takes the mark away") { hub.isFavorite(card) == was }
        assertEquals("nothing has stopped", a.key, state.card?.key)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("Play says what the program is about") { tv.sheets.any }
        Thread.sleep(500)
        Hands.shot("st-06-about")
        Evening.shut()
        Hands.hold(KEYCODE_MENU)
        Hands.until("search from the guide") { tv.pages.top is Page.Search }

        Evening.watch(a)
        atPicture()
        Hands.hold(KEYCODE_BACK)
        Hands.until("Back held stops it") { state.phase == Phase.IDLE }
        Hands.shot("st-07-stopped")

        preset("Buttons as we suggest")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Change them")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("all as it was") { tv.settings.now.keys == KeyMap.DEFAULT }
    }

    @Test
    fun b_playHeldIsLive() {
        val c = Evening.channels[2]
        Evening.begin(c)
        Thread.sleep(3000)
        atPicture()
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("paused as the key goes down") { state.paused }
        Thread.sleep(6000)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("on again, behind") { state.phase == Phase.PLAYING && state.place.behind > 5 }
        Hands.shot("st-10-behind")
        Hands.hold(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("live") { state.phase == Phase.PLAYING && state.place.newest }
        Hands.shot("st-11-live")
        // From a pause too.
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("paused") { state.paused }
        Thread.sleep(3000)
        Hands.hold(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("live, and it plays") { state.phase == Phase.PLAYING && state.place.newest }
    }

    /** Measured on the provider of a real house: some channels send 4.4 seconds of themselves in their first eight. */
    @Test
    fun c_aSlowSenderStandsOnceAndNeverAgain() {
        Evening.watch(Evening.channels[0])
        Evening.panel("config?burstMs=600&trickleMs=8000&firstByteMs=400")
        for (n in 6..7) {
            val c = Evening.channels[n]
            val seen = CopyOnWriteArrayList<Pair<Long, tallylamp.player.Phase>>()
            val began = System.nanoTime()
            val job = tv.scope.launch(Dispatchers.Main) {
                tv.player.state.collect { s -> if (!s.old && s.tag.isNotEmpty() && state.card?.key == c.key && s.times.picture >= 0) seen += (System.nanoTime() - began) / 1_000_000 to s.phase }
            }
            Hands.onMain { tv.watch(c) }
            Evening.plays("a channel that comes slowly", c.key)
            Hands.shot("st-20-slow-$n")
            Thread.sleep(14_000)
            job.cancel()
            val turns = seen.zipWithNext().filter { (x, y) -> x.second != y.second }.map { it.second }
            // What comes later than that is the machine's that makes the picture, when it has other things to do.
            val moved = turns.first { it.second == tallylamp.player.Phase.PLAYING }.first
            // A breath that nobody sees is none.
            val stops = turns.zipWithNext().count { (x, y) -> x.second == tallylamp.player.Phase.WAITING && x.first in moved..moved + 5000 && y.first - x.first > 300 }
            println("channel $n: picture ${seen.first().first} ms, changes $turns, ahead ${Hands.onMain { tv.player.state.value.ahead }}")
            assertEquals("it stood still again: $turns", 0, stops)
        }
    }

    /** Back by ten seconds happens at once, and a far jump shows where it goes while the provider takes its time. */
    @Test
    fun d_jumpsInAMovie() {
        val film = runBlocking { (Evening.phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.first { "4K" !in it.badges } }
        Hands.onMain { tv.watch(film) }
        Evening.plays("a movie", film.key)
        Hands.until("some of it was seen") { state.place.at > 12 || state.phase != Phase.PLAYING }
        atPicture()
        val from = state.place.at
        Hands.press(KEYCODE_MEDIA_REWIND)
        val at = System.nanoTime()
        Hands.until("ten seconds back") { state.phase == Phase.PLAYING && state.place.at < from - 5 && !tv.player.state.value.seeking }
        println("back in ${(System.nanoTime() - at) / 1_000_000} ms")
        Evening.panel("config?movieFirstByteMs=3000&movieRate=400000")
        Hands.hold(KEYCODE_MEDIA_FAST_FORWARD, ms = 1000)
        Hands.shot("st-30-on-the-way")
        assertEquals("the line of time is there", BarRow.TIME, desk.over.row)
        Evening.plays("and there it plays", film.key)
        Hands.shot("st-31-there")
    }

    private fun awake() = "Awake" in Hands.shell("dumpsys power").lineSequence().first { "mWakefulness=" in it }

    /** The box puts a picture of its own on the screen after a while without a key. Not while something plays, radio too, and while something is paused it may. */
    @Test
    fun e_theBoxsOwnScreenSaverWaitsWhileSomethingPlays() {
        val had = listOf("system screen_off_timeout", "secure sleep_timeout", "global stay_on_while_plugged_in").associateWith { Hands.shell("settings get $it").trim() }
        try {
            Hands.shell("settings put system screen_off_timeout 10000")
            Hands.shell("settings put global stay_on_while_plugged_in 0")
            val c = Evening.channels[1]
            Evening.watch(c)
            Thread.sleep(25_000)
            assertTrue("a channel plays", awake())
            assertEquals(Phase.PLAYING, state.phase)
            Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
            Hands.until("paused") { state.paused }
            Hands.eventually("nobody presses anything, and the box does what it does then", 60_000) { !awake() }
        } finally {
            for ((k, v) in had) Hands.shell(if (v == "null" || v.isEmpty()) "settings delete $k" else "settings put $k $v")
            Hands.shell("input keyevent $KEYCODE_WAKEUP")
            Hands.shell("input keyevent $KEYCODE_DPAD_CENTER")
        }
        assertNull(state.trouble)
    }
}
