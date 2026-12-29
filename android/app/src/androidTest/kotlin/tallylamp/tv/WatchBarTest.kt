package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.PictureShape
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Press

/** The line of time on a live channel, the round buttons, and the sheets they open, with the picture running under them. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WatchBarTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val desk get() = tv.watch
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }

    @Before
    fun begins() {
        Evening.begins()
        Evening.begin(a)
        Evening.alone()
    }

    private fun behind() = Hands.onMain { state.place.behind }

    @Test
    fun a_backInALiveChannelAndLiveAgain() {
        Thread.sleep(14_000) // so that there is something to go back to
        Hands.press(KEYCODE_MEDIA_REWIND)
        assertEquals("the line of time is there with the first press", BarRow.TIME, desk.over.row)
        Hands.until("ten seconds back") { behind() > 9 && state.phase == Phase.PLAYING }
        Hands.shot("b01-ten-back")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Pause")
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.focusOn("Live")
        Hands.shot("b02-live-button")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("live is one press away") { state.place.atEdge && state.phase == Phase.PLAYING }
        Hands.focusOn("Pause") // Live cannot be pressed any more, and what is beside it has the focus
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT)
        Hands.sees("This is live")
        Evening.alone()

        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("it stands") { state.paused }
        Hands.focusOn("Resume")
        Thread.sleep(3000)
        Hands.shot("b03-paused")
        Evening.alone()
        Hands.sees("behind")
        Hands.shot("b04-paused-alone")
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("it goes on") { !state.paused && state.phase == Phase.PLAYING }
        Hands.until("and the bar leaves sooner than after another key", 5000) { desk.over.shows == Shows.NOTHING }
        Hands.press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        assertEquals("OK, Up, Up is the line of time as well", BarRow.TIME, desk.over.row)
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("its steps are the line's own, as far as there is something") { behind() > 12 }
        Hands.press(KEYCODE_BACK)
        assertEquals(Shows.NOTHING to Page.Watching, desk.over.shows to tv.pages.top)
    }

    @Test
    fun b_aHeldRewindRunsAndThePictureFollowsOnce() {
        // One without an archive: there it goes back only as far as the house has it.
        val bare = Evening.channels.first { c -> kotlinx.coroutines.runBlocking { (Evening.hub.client.channel(c.key) as tallylamp.core.house.Good).value.channel.catchup == 0 } }
        Evening.begin(bare)
        Thread.sleep(8000)
        var runs = 0
        Hands.hold(KEYCODE_MEDIA_REWIND, ms = 4500, after = 1200) { if (desk.runs != null) runs++ }
        assertEquals("the place runs ahead of the picture", 1, runs)
        Hands.sees("You can rewind to")
        Hands.until("and the picture is there when the finger is gone") { desk.runs == null && state.phase == Phase.PLAYING }
        Hands.shot("b05-the-beginning")
    }

    @Test
    fun c_theButtonsAndTheirOrder() {
        Hands.hold(KEYCODE_DPAD_CENTER)
        assertEquals(BarRow.BUTTONS, desk.over.row)
        Hands.focusOn("Search")
        Hands.shot("b06-buttons")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Add to favorites")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Remove from favorites")
        Thread.sleep(1000) // the house has it by now, and the button says it: nothing says it again
        assertFalse("to favorites" in Hands.words)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Add to favorites")

        // Moved by two places, and left out.
        val first = Hands.onMain { desk.buttons(state).map { it.id } }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Move button")
        Hands.shot("b07-one-button")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the bar again") { !tv.sheets.any }
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT)
        Hands.shot("b08-carried")
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals("favorite" to first.indexOf("favorite") + 2, Hands.onMain { desk.buttons(state).map { it.id }.let { "favorite" to it.indexOf("favorite") } })
        Hands.focusOn("Add to favorites")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.until("left out") { "favorite" !in desk.buttons(state).map { it.id } }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.sees("Choose the buttons to show during playback")
        Hands.shot("b09-which-buttons")
        Hands.press(KEYCODE_BACK)
        Hands.focusOn("Customize player controls")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Reset to default")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("as they were at first") { desk.buttons(state).map { it.id } == first }
    }

    /** Opens a sheet from the round buttons, as somebody does who knows where it is. */
    private fun opens(button: String, says: String) {
        Evening.alone()
        Hands.hold(KEYCODE_DPAD_CENTER)
        assertEquals("held, OK is the buttons: ${Hands.onMain { tv.keys.heard.map { "${it.key.id}(${it.repeat}): ${it.became}" } }}", BarRow.BUTTONS, desk.over.row)
        val at = Hands.onMain { desk.buttons(state).indexOfFirst { it.id == button } }
        assertTrue("$button is there", at >= 0)
        repeat(at) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.press(KEYCODE_DPAD_CENTER)
        try {
            Hands.sees(says, 8000)
        } catch (e: AssertionError) {
            Hands.shot("failed-$button")
            throw AssertionError("${e.message}, after ${Hands.onMain { tv.keys.heard.map { "${it.key.id}(${it.repeat}): ${it.became}" } }}")
        }
        assertFalse("the bar makes way for the picture", "Long press OK on a button" in Hands.words)
    }

    @Test
    fun d_theSheets() {
        opens("picture", "Changes apply right away")
        Hands.focusOn(tallylamp.core.settings.PictureShape.FIT.label)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        assertEquals("for this channel alone", PictureShape.ZOOM to PictureShape.FIT, tv.settings.now[All.Picture.shape, a.key] to tv.settings.now[All.Picture.shape])
        Hands.sees(tallylamp.core.settings.All.Picture.zoom.label)
        Hands.shot("b10-picture")
        while (!Hands.focused.contains("Set as default")) Hands.press(KEYCODE_DPAD_DOWN)
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals("and for all, by one press more", PictureShape.ZOOM, tv.settings.now[All.Picture.shape])
        Hands.onMain { tv.settings.choose(All.Picture.shape, PictureShape.FIT) }
        Evening.shut()
        Hands.focusOn("Picture: ${PictureShape.ZOOM.label}") // back in the bar, on the button it came from
        Evening.shut()

        opens("sound", tallylamp.core.settings.All.Picture.soundDelay.label)
        Hands.shot("b11-sound")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT)
        assertEquals("a number moves under Left and Right", 50, tv.settings.now[All.Picture.soundDelay, a.key])
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)
        assertEquals("quieter, for this channel alone", -2 to 0, tv.settings.now[All.Picture.gain, a.key] to tv.settings.now[All.Picture.gain])
        Evening.shut()

        opens("subtitles", "Subtitle appearance")
        Hands.focusOn("Off")
        Hands.shot("b12-subtitles")
        Evening.shut()

        opens("sleep", "In 15 minutes")
        Hands.shot("b13-sleep")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
        Hands.focusOn("Sleep timer: 30 minutes left")
        assertFalse("the button says it, and no sentence after it", "Playback stops in" in Hands.words)
        Hands.onMain { desk.sleeps(tallylamp.core.watch.SleepAt.Never) }

        opens("screens", "Devices")
        Hands.sees("Mila's phone")
        Hands.shot("b14-screens")
        Evening.shut()

        opens("record", "Next 2 hours")
        Hands.shot("b15-record")
        Evening.shut()

        opens("facts", "Source video")
        Evening.alone()
        Thread.sleep(1500)
        Hands.shot("b16-facts")
        Hands.onMain { tv.settings.choose(All.About.facts, false) }
    }

    @Test
    fun e_aboutTheProgram() {
        Hands.hold(KEYCODE_DPAD_RIGHT)
        Hands.until("its page") { tv.sheets.any }
        Hands.focusOn("Start over")
        Hands.shot("b17-about")
        assertEquals("the channel is the same", a.key, state.card?.key)
        val program = state.program!!
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("from its beginning", 60_000) { state.phase == Phase.PLAYING && state.place.at < program.s + 60 && state.card?.key == a.key }
        Evening.begin(a)
        Evening.alone()
        Hands.hold(KEYCODE_DPAD_RIGHT)
        Hands.until("its page again") { tv.sheets.any }
        Hands.press(KEYCODE_BACK)
        assertEquals(Shows.NOTHING to false, desk.over.shows to tv.sheets.any)
    }

    @Test
    fun f_otherVersions() {
        val many = Evening.channels.firstOrNull { c -> kotlinx.coroutines.runBlocking { (Evening.hub.client.channel(c.key) as tallylamp.core.house.Good).value.channel.variants.size > 1 } } ?: error("no channel here has two versions")
        Evening.watch(many)
        val was = state.session!!.source
        opens("versions", "Channel feeds")
        Hands.shot("b18-versions")
        Hands.press(KEYCODE_DPAD_DOWN)
        if (state.session!!.variants.first().source != was) Hands.press(KEYCODE_DPAD_UP)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the other one") { state.phase == Phase.PLAYING && state.session!!.source != was }
        assertEquals(many.key, state.card?.key)
        Hands.shot("b19-the-other-version")
    }

    @Test
    fun g_recordingWhatIsOn() {
        // Where an earlier test's recording keeps this program already, the sheet has nothing to say of the buffer.
        runBlocking { (Evening.phone.recordings() as tallylamp.core.house.Good).value.forEach { Evening.phone.removeRecording(it.id) } }
        Hands.until("the TV knows of no recording") { tv.keeping.all?.isEmpty() == true }
        opens("record", "Next 2 hours")
        Hands.sees("plus End late time. Includes what is in the live TV buffer.")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("it is recorded", 40_000) { desk.records(state)?.state == "recording" }
        Hands.until("the sheet has gone") { !tv.sheets.any }
        Evening.alone()
        Hands.press(KEYCODE_INFO)
        Hands.sees("Recording")
        Hands.shot("b20-recording")
        Hands.press(KEYCODE_BACK)
        // What runs is asked about, and the first answer lets it go on.
        opens("record", "Stop recording")
        Hands.focusOn("Keep recording")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.until("and ended", 40_000) { desk.records(state) == null }
        assertEquals("the channel plays on", a.key to Phase.PLAYING, state.card?.key to state.phase)
    }

    @Test
    fun h_goesOnAtAnotherScreen() {
        val link = tallylamp.core.house.EventLink(Evening.phone)
        val told = java.util.concurrent.CopyOnWriteArrayList<tallylamp.core.wire.Command>()
        val phone = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.IO)
        phone.launch { link.events.collect { if (it is tallylamp.core.house.HouseEvent.Told) told += it.command } }
        phone.launch { link.run() }
        try {
            opens("screens", "Send ${a.title} to")
            Hands.focusOn("Mila's phone")
            Hands.shot("b21-send-it")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("the phone is told what to play") { told.any { it.`do` == "play" && it.target?.key == a.key } }
            Hands.until("and here it stops, so that the line is free") { state.card == null }
            Hands.sees("continues on Mila's phone")
        } finally {
            phone.cancel()
        }
    }

    @Test
    fun i_theKeyOfTheDelayBeginsAtTheDelay() {
        // A key that somebody has given to the delay: the sheet of the tracks, with the ring where they meant to go.
        Hands.onMain { desk.takes(KeyOutcome.Run(Action.AUDIO_DELAY, Key("code:999"), Press.SHORT)) }
        Hands.focusOn(All.Picture.soundDelay.label)
        Hands.press(KEYCODE_DPAD_RIGHT)
        assertEquals(50, tv.settings.now[All.Picture.soundDelay, a.key])
        Hands.focusOn(All.Picture.soundDelay.label)
        Evening.shut()
    }

    @Test
    fun j_aSheetGoesWithWhatItWasAbout() {
        Hands.hold(KEYCODE_DPAD_RIGHT)
        Hands.until("the page about it") { tv.sheets.any }
        Hands.onMain { Evening.hub.tuner.stop() } // a phone does the same
        Hands.until("nothing is on") { state.card == null }
        Hands.until("and no sheet is left to hold the keys") { !tv.sheets.any }
        Hands.sees("Nothing playing")
        Hands.focusOn("Watch ${a.title}") // what they had, one press away
    }

    /** Last: it signs the others out. A sheet with no place for the ring looks as if the remote had died. */
    @Test
    fun z_theDevicesSheetWithNoOtherDevice() {
        Evening.onlyTheTv()
        opens("screens", "Devices")
        Hands.sees("No other devices are online.")
        Hands.focusOn("Close")
        Hands.shot("b17-devices-alone")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("OK closes it") { !tv.sheets.any }
    }

    @Test
    fun z_theButtonThatWasHeldIsTheOneThatIsHidden() {
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.until("the buttons") { desk.over.row == BarRow.BUTTONS }
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("the second one") { desk.over.at() == 1 }
        val (before, held) = Hands.onMain { desk.buttons(state) }
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Hide button")
        // The one before it leaves the row while the sheet stands: another takes the place of the held one.
        Hands.onMain { tv.settings.change { it.with(All.Banner.buttonsOff, it[All.Banner.buttonsOff] + before.id) } }
        Thread.sleep(500)
        Hands.walkTo("Hide button")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("the sheet is closed") { !tv.sheets.any }
        assertEquals(setOf(before.id, held.id), (tv.settings.now[All.Banner.buttonsOff] - All.Banner.buttonsOff.default.toSet()).toSet())
        Hands.onMain { tv.settings.change { it.without(All.Banner.buttonsOff) } }
    }
}
