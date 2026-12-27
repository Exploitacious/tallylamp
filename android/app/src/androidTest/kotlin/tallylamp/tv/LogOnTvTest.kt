package tallylamp.tv

import tallylamp.tv.logs.CLOSED_BY_ITSELF
import tallylamp.tv.logs.LOG_SENT
import tallylamp.tv.logs.SEND_LOG
import tallylamp.tv.logs.SENT_BY_HAND
import kotlinx.coroutines.runBlocking
import okhttp3.Request
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.pages.Page
import tallylamp.core.settings.Group
import tallylamp.core.wire.ScreenLog
import tallylamp.core.house.WireJson
import kotlinx.serialization.builtins.ListSerializer

/**
 * The log of the app and how it gets to the house: by hand, and by itself after the app has ended by itself. For the second the box ends it between two of these (app/evening.sh -k).
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class LogOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun raw(path: String) = h.phone.http.newCall(Request.Builder().url(h.phone.address.resolve(path)!!).build()).execute().use { check(it.isSuccessful) { "$path: ${it.code}" }; it.body.string() }
    private fun logs() = WireJson.decodeFromString(ListSerializer(ScreenLog.serializer()), raw("/api/logs"))

    @Test
    fun a_leftByHand() {
        h.begin()
        val c = h.channels[0]
        Hands.onMain { tv.watch(c) }
        h.plays("a channel", c.key)
        Hands.onMain { tv.open(Page.Settings(Group.ABOUT.name)) }
        Hands.focusOn("About")
        for (n in 0 until 8) if (Hands.focused.trim() == "About") Hands.press(android.view.KeyEvent.KEYCODE_DPAD_RIGHT).also { Thread.sleep(400) }
        h.goTo(SEND_LOG)
        h.ok()
        h.goTo("Read it first")
        h.shot("g01-leave-a-log")
        h.ok()
        Hands.sees("What would be sent")
        Hands.sees("playing")
        h.shot("g02-read-it-first")
        h.back()
        Hands.focusOn("Read it first")
        h.goTo("Send", android.view.KeyEvent.KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees(LOG_SENT)
        val it = logs().first { l -> l.about == SENT_BY_HAND }
        val text = raw("/api/logs/${it.id}")
        assertTrue(text, "Tallylamp for Android TV" in text && "playing" in text && "h264" in text)
        for (no in listOf(c.title, c.key, "10.0.2.2", "Sam", "Living room")) assertTrue("nobody and nothing is named: $no in $text", !text.contains(no, ignoreCase = true))
    }

    /** The box has ended the app in the meantime, and it has started again. */
    @Test
    fun b_theHouseWasTold() {
        h.begin()
        Hands.eventually("the house was told without anybody pressing", 40_000) { logs().any { it.about == CLOSED_BY_ITSELF } }
        val text = raw("/api/logs/${logs().first { it.about == CLOSED_BY_ITSELF }.id}")
        assertTrue(text, "How the app closed last time" in text && "A failure in main" in text && "RemoteServiceException" in text && "  at android." in text)
        assertTrue("nothing is waiting any more", runBlocking { (h.app.applicationContext as tallylamp.tv.box.TvApp).ends.last() } == null)
    }
}
