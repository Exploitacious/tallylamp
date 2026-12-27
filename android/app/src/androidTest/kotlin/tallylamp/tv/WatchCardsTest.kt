package tallylamp.tv

import android.view.KeyEvent.*
import kotlin.concurrent.thread
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows
import tallylamp.core.watch.SleepAt
import tallylamp.core.wire.Caps
import tallylamp.core.wire.Command
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.PromptOption
import tallylamp.core.wire.Target
import tallylamp.tv.box.BoxClock

/** What comes up by itself over the picture: other people, a phone that is a remote, the sleep timer, "Still watching?". None of it may take a key that was meant for something else. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WatchCardsTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val desk get() = tv.watch
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }
    private val far by lazy { Evening.channels[4] }

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneIs("Ada", "1357")
        Evening.phoneStops()
        Evening.begin(a)
        Evening.alone()
    }

    private val caps = Caps(nativeHls = false, mse = true, hevc = false, hevc10 = false, av1 = false, ac3 = false, eac3 = false, hdr = false, maxHeight = 1080)
    private fun asks(choice: String = "", conflict: String = "") = runBlocking { Evening.phone.play(PlayRequest(target = Target(far.key), caps = caps, quality = "auto", choice = choice, conflict = conflict), kotlin.time.Duration.parse("45s")) }

    @Test
    fun a_anotherPersonWantsTheLine() {
        val sheet = (asks() as PlayAnswer.Asked).conflict
        assertTrue("${sheet.options.map { it.id }}", sheet.options.any { it.id == "ask" })
        var answer: PlayAnswer? = null
        val asking = thread { answer = asks("ask", sheet.id) }
        Hands.until("the question") { state.prompt != null }
        // A finger that was on its way: the bar opens, and nothing is given away.
        Hands.press(KEYCODE_DPAD_CENTER)
        assertFalse("nobody has gone to it", tv.corner.entered)
        assertEquals(Shows.BAR, desk.over.shows)
        Hands.press(KEYCODE_BACK)
        Hands.sees("wants to watch")
        Hands.shot("c01-somebody-asks")
        Thread.sleep(900)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Keep watching")
        Hands.shot("c02-gone-to-it")
        Hands.press(KEYCODE_BACK)
        assertEquals("Back leaves it be", false to Page.Watching, tv.corner.entered to tv.pages.top)
        assertNotNull("and it is still asked", state.prompt)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        asking.join()
        assertTrue("two stray keys and OK keep the picture: $answer", answer is PlayAnswer.Asked)
        Hands.until("nothing is asked any more") { state.prompt == null }
        assertEquals(a.key to Phase.PLAYING, state.card?.key to state.phase)
    }

    @Test
    fun b_itIsTakenAndSomebodyElseHasIt() {
        val sheet = (asks() as PlayAnswer.Asked).conflict
        val switch = sheet.options.first { it.stops && it.id != "ask" }
        val session = (asks(switch.id, sheet.id) as PlayAnswer.Playing).session
        Hands.until("this screen is told") { state.trouble != null }
        Hands.shot("c03-taken")
        Hands.focusOn("Resume")
        Hands.press(KEYCODE_BACK)
        Hands.until("the guide, or nothing on") { state.trouble == null }
        Hands.onMain { tv.watch(Evening.channels[1]) }
        Hands.until("the sheet: somebody has the line") { state.question != null }
        Hands.shot("c04-in-use")
        val stops = state.question!!.conflict.options.indexOfFirst { it.stops && it.id != "ask" }
        assertTrue("one of them takes it back", stops >= 0)
        Hands.press(KEYCODE_BACK)
        Hands.until("Back closes it") { state.question == null }
        runBlocking { Evening.phone.end(session.id, null) }
    }

    @Test
    fun c_aPhoneIsTheRemote() {
        val here = Evening.hub.boot.value!!.screen!!.id
        fun does(c: Command) = runBlocking { assertTrue(Evening.phone.command(here, c) is Good) }
        does(Command("pause"))
        Hands.until("it stands") { state.paused }
        Hands.sees("Mila's phone paused playback")
        assertEquals("and is seen to", BarRow.PLAY to Shows.BAR, desk.over.row to desk.over.shows)
        Hands.shot("c05-paused-by-a-phone")
        does(Command("toggle"))
        Hands.until("it goes on") { !state.paused }
        does(Command("volume", value = 0.4))
        Hands.sees("set the volume to 40%")
        Evening.alone()
        does(Command("key", key = "right"))
        does(Command("play", target = Target(far.key)))
        Evening.plays("what the phone put on", far.key)
        assertEquals("its name is in the banner", Shows.BANNER, desk.over.shows)
        does(Command("stop"))
        Hands.until("stopped") { state.card == null }
        Hands.sees("Nothing playing")
        Hands.shot("c06-nothing-on")
    }

    @Test
    fun d_theSleepTimer() {
        Hands.onMain { desk.sleeps(SleepAt.Time(BoxClock.now + 55_000, 15)) }
        Hands.sees("Sleep timer ending soon")
        Hands.shot("c07-sleep")
        Thread.sleep(900)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("OK gives half an hour more") { (desk.sleep as? SleepAt.Time)?.minutes == 30 && desk.dozes == null }
        Hands.onMain { desk.sleeps(SleepAt.Time(BoxClock.now + 7_000, 15)) }
        Hands.until("it stops", 12_000) { state.card == null }
        Hands.sees("Sleep timer stopped ${a.title}")
        Hands.shot("c08-slept")
        assertTrue("the line is free", runBlocking { (Evening.phone.line() as Good).value.state } != "busy")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("OK goes on", a.key)
    }

    @Test
    fun e_stillWatching() {
        // The house asks after hours. Here it is said as the event stream would have said it.
        @Suppress("UNCHECKED_CAST")
        val told = Evening.hub.link.javaClass.getDeclaredField("told").apply { isAccessible = true }.get(Evening.hub.link) as MutableSharedFlow<HouseEvent>
        Hands.onMain { told.tryEmit(HouseEvent.Asks(Prompt("still-1", "Still watching?", options = listOf(PromptOption("keep", "Yes")), deadline = desk.houseNow.toLong() + 60, default = "stop"))) }
        Hands.sees("Still watching?")
        Hands.shot("c09-still-watching")
        Hands.press(KEYCODE_DPAD_UP)
        Hands.until("any key is a yes") { state.prompt == null }
        assertEquals("and does nothing else", a.key, (state.passing ?: state.card)?.key)
        assertEquals(Page.Watching, tv.pages.top)
    }
}
