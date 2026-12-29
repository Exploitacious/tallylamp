package tallylamp.tv

import android.view.KeyEvent.*
import org.junit.After
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.pages.Page
import tallylamp.core.wire.RecordRequest

/** What is being recorded goes by its booking wherever it stands, with the moment it ends, and one of a part says that it is one (app/evening.sh tallylamp.tv.RunsNowTest). */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class RunsNowTest {
    @get:Rule
    val sees = Hands.WhenItFails()

    private val h = House()
    private val tv = h.tv
    private val hub get() = tv.hub.value!!
    private val now get() = System.currentTimeMillis() / 1000

    @Before
    fun begins() {
        h.comeIn()
        h.open()
        clears()
        Hands.onMain { hub.tuner.stop(); tv.only(Page.Home) }
    }

    @After
    fun clears() {
        for (r in h.ask { recordings() }) h.ask { removeRecording(r.id) }
    }

    @Test
    fun a_byItsBookingAndUntilWhen() {
        val channel = h.channels()[1]
        h.ask { record(RecordRequest(channel = channel.key, start = 0, stop = now + 900, title = "Movie Night", padStop = 5, fromReel = false)) }
        Hands.until("it is recorded, and the house says until when", 40_000) { h.ask { recordings() }.any { it.since > 0 && it.until > 0 } }
        val r = h.ask { recordings() }.first { it.since > 0 }
        val until = "until ${tv.keeping.says.on(r.until, now)}"
        Hands.until("the connection says it", 40_000) { hub.line.value?.recording != null }

        Hands.onMain { tv.only(Page.Home) }
        Hands.sees("Until ${tv.keeping.says.on(r.until, now)}")
        Hands.sees("Movie Night")
        Hands.focusOn("Join", 20_000)
        Hands.shot("rn-1-home")
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.sees("Movie Night $until")
        Hands.shot("rn-2-menu")
        Hands.press(KEYCODE_DPAD_RIGHT)

        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Movie Night")
        Hands.sees(until.replaceFirstChar { it.uppercase() })
        Hands.shot("rn-3-recordings")
        if (r.part.isNotEmpty()) assertTrue("it says of what it is a part: ${Hands.words}", "Recording part of ${r.part} from ${channel.title}" in Hands.words)

        Hands.onMain { tv.watch(channel) }
        h.plays("the channel", channel.key)
        Hands.onMain { tv.open(Page.Home) }
        Hands.until("Home, with the picture in it") { tv.pages.top == Page.Home && Hands.anything }
        Thread.sleep(700)
        Hands.shot("rn-4-home-while-it-plays")
        assertFalse("nothing is said twice: ${Hands.words}", "Recording Recording" in Hands.words)
    }
}
