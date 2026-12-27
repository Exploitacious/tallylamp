package tallylamp.tv

import android.view.KeyEvent.*
import java.io.File
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All

/** Watching privately with the remote, and what the house and this box know of it afterwards: nothing. app/evening.sh -w tallylamp.tv.AfterPrivateTest tallylamp.tv.WatchPrivatelyTest */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WatchPrivatelyTest {
    private val tv = Evening.tv
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }
    private val b by lazy { Evening.channels[1] }

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneStops()
    }

    /** What this app keeps on the box about playing. Its copies of the guide and of Home name channels for everybody, as the house sent them, and say nothing about anybody. */
    private fun kept(): String = File(tv.app.noBackupFilesDir, "tallylamp").walk().filter { f -> f.isFile && f.extension == "json" && listOf("been", "left", "looked", "settings", "house").any { f.name.startsWith(it) } }.joinToString("\n") { "${it.name}: ${it.readText()}" }

    private fun button(id: String) = Evening.button(id)

    @Test
    fun a_nothingOfItIsWrittenDown() {
        Evening.watch(a)
        button("private")
        Hands.sees("You watch privately now")
        Hands.shot("q01-privately")
        Hands.until("the button says how to stop it") { "Stop watching privately" in Hands.words }
        Evening.watch(b)
        assertTrue(state.private && state.session!!.private)
        Evening.alone()
        Hands.press(KEYCODE_INFO)
        Hands.until("the banner says it beside the clock") { "Private" in Hands.words }
        Hands.shot("q02-the-mark")
        val line = (runBlocking { Evening.phone.line() } as Good).value
        assertNull("others read that something is on, and not what: ${line.say}", line.card)
        assertFalse(line.say, b.title in line.say)
        val told = Hands.shell("dumpsys media_session").substringAfter("tallylamp")
        assertFalse("the box's own bar does not name it", "description=${b.title}" in told)
        Thread.sleep(35_000) // after which a channel is a recent one
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("q03-the-bar")
        Evening.alone()
        val had = kept()
        assertFalse("on this box: $had", b.key in had)
        assertFalse(runBlocking { (Evening.phone.history() as Good).value.toString() }, b.key in runBlocking { (Evening.phone.history() as Good).value.toString() })
        Hands.onMain { tv.open(Page.Guide) }
        Hands.shot("q04-on-every-page")
        // As the app is left it writes down where somebody was.
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("left") { !tv.isShown }
        Thread.sleep(1000)
        assertFalse("after leaving: ${kept()}", b.key in kept())
        Evening.begins()
        assertTrue("away for a moment, it is still private", Evening.hub.isPrivate)
    }

    @Test
    fun b_turnedOffItIsAsItWasBefore() {
        Evening.watch(b)
        assertTrue(state.private)
        Hands.onMain { tv.open(Page.Settings("PEOPLE")) }
        Hands.focusOn("People and locks")
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.walk(KEYCODE_DPAD_DOWN, "Watch privately", 20)
        Hands.shot("q05-in-the-settings")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("What you watch from here on is remembered again")
        Hands.until("off") { !Evening.hub.isPrivate }
        assertTrue("what is on stays private", state.private)
        Evening.watch(Evening.channels[2])
        assertFalse(state.private)
        assertEquals("one key back leads past it", a.key, state.previous?.key)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("q06-the-bar-knows-nothing")
        assertFalse(state.recents.any { it.key == b.key })
    }

    /** For AfterPrivateTest: it is on, and the app ends. */
    @Test
    fun c_leftOn() {
        Evening.watch(a)
        assertTrue(runBlocking(kotlinx.coroutines.Dispatchers.Main) { Evening.hub.privately(true) })
        Evening.watch(b)
        runBlocking { delay(1500) }
        assertTrue(tv.known.private)
    }
}

/** The app starts anew after it was left while somebody watched privately (evening.sh -w). */
class AfterPrivateTest {
    @Test
    fun itIsOverAndTheAppKnowsNothingOfWhatWasOn() {
        val tv = Evening.tv
        tv.settings.now.let { Hands.onMain { tv.settings.choose(All.ThisTv.opens, tallylamp.core.settings.Opens.LAST) } }
        Evening.app.startActivity(android.content.Intent(Evening.app, MainActivity::class.java).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        Hands.until("the house has heard that it is over") { Evening.hub.boot.value?.screen?.private == false }
        Evening.plays("the last channel that anybody may know of")
        assertFalse(Evening.state.private)
        assertFalse("${Evening.state.card}", Evening.state.card!!.title == "Marigold")
        Hands.shot("q07-after-the-start")
    }
}
