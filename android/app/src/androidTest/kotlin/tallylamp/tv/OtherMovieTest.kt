package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.pages.Page
import tallylamp.core.wire.ProfileRequest

/**
 * A provider lists other movies under a movie's name (cmd/fakepanel: The Tin Meridian and Small Hours in Vell). Where the other one is all there is, it asks first; in the list of versions it says what is odd about it; and a
 * child is told that an adult can play it, with no button that would bring the same answer again (app/evening.sh tallylamp.tv.OtherMovieTest).
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class OtherMovieTest {
    @get:Rule
    val sees = Hands.WhenItFails()

    private val h = House()
    private val tv = h.tv
    private val hub get() = tv.hub.value!!
    private var june = ""

    @Before
    fun begins() {
        h.comeIn()
        h.open()
        Hands.onMain { hub.tuner.stop(); tv.only(Page.Home) }
    }

    @After
    fun after() {
        if (june.isEmpty()) return
        becomes(sam, PIN)
        h.deletesPerson(june)
        h.ask { savePerson(sam, ProfileRequest("Sam", "adult", pin = "")) }
    }

    private val sam get() = hub.boot.value!!.profiles.first { it.name == "Sam" }.id

    /** Where there is a child every grown-up has a PIN. */
    private fun becomesAChild() {
        h.ask { savePerson(sam, ProfileRequest("Sam", "adult", pin = PIN)) }
        june = h.ask { addPerson(ProfileRequest("June", "kid", sees = "family")) }.id
        becomes(june)
    }

    private fun becomes(id: String, pin: String = "") {
        val no = runBlocking(Dispatchers.Main) { hub.choose(id, pin) }
        assertNull("$no", no)
        Hands.onMain { tv.answeredWho(); tv.only(Page.Home) }
    }

    private fun film(name: String) = h.ask { search(name) }.let { listOfNotNull(it.top) + it.groups.flatMap { g -> g.cards } }.first { it.kind == "film" && it.title == name }.key

    private fun opens(name: String) {
        // The house measures each version on its own time: a busy box has not always done so when the page is asked for, and an unmeasured one says nothing of its length.
        val key = film(name)
        Hands.until("every version of $name is measured", 90_000) { h.ask { title(key) }.copies.all { it.line.isNotEmpty() || it.spec.isNotEmpty() } }
        Hands.onMain { tv.open(Page.Title(key)) }
        Hands.focusOn("Play", 20_000)
    }

    /** Read from the app itself: a sentence in passing stands for five seconds, and the services of a busy box may tell of it later. */
    private fun told() = Hands.until("a child is told", 20_000) { Hands.stands(ASKS_ADULT) != null }

    private fun versions() {
        for (i in 0 until 6) if ("versions" !in Hands.focused) Hands.press(KEYCODE_DPAD_RIGHT).also { Thread.sleep(200) } else break
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Versions")
        for (i in 0 until 6) if (OTHER !in Hands.focused) Hands.press(KEYCODE_DPAD_DOWN).also { Thread.sleep(200) } else break
        assertTrue("the ring is on the other movie, and not on ${Hands.focused}", OTHER in Hands.focused)
    }

    @Test
    fun a_asksWhereItIsAllThereIs() {
        opens("Small Hours in Vell")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("This may be another movie")
        Hands.sees("The only version of Small Hours in Vell runs 8 minutes, but the movie is 2 minutes long.")
        Hands.focusOn("Play it anyway")
        Hands.shot("om-1-it-asks")
        assertNull("nothing plays before the answer", h.state.session)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Cancel")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play")
        assertNull(h.state.session)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play it anyway", 20_000)
        assertFalse("nobody and no other program is spoken of: ${Hands.words}", "Available without interrupting" in Hands.words)
        Hands.press(KEYCODE_BACK)
        Hands.focusOn("Play")
        assertNull(h.state.session)

        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play it anyway", 20_000)
        Hands.press(KEYCODE_DPAD_CENTER)
        h.plays("the only version, after the answer")
        h.ask { pickCopy(film("Small Hours in Vell"), null) } // the answer is remembered, and the next test is asked again
    }

    @Test
    fun b_whatIsPickedPlays() {
        opens("The Tin Meridian")
        versions()
        Hands.shot("om-2-versions")
        Hands.press(KEYCODE_DPAD_CENTER)
        h.plays("the version that was picked, without a question")
        assertTrue("it is the long one: ${h.state.session?.duration}", h.state.session!!.duration > 400)
        h.ask { pickCopy(film("The Tin Meridian"), null) }
    }

    @Test
    fun c_aChildIsToldAndNothingIsPicked() {
        becomesAChild()
        opens("The Tin Meridian")
        versions()
        Hands.press(KEYCODE_DPAD_CENTER)
        told()
        Hands.shot("om-3-a-child-picks-it")
        assertNull("a refused pick does not go on to play", h.state.session)
        Hands.until("the page has the ring again") { "versions" in Hands.focused }
        assertFalse("nothing is kept as picked", "Use automatic selection" in Hands.words)

        opens("Small Hours in Vell")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees(ASKS_ADULT)
        Hands.focusOn("Close")
        Hands.shot("om-4-a-child-may-not")
        for (no in listOf("Try again", "Guide", "Play it anyway")) assertFalse("$no is not offered: ${Hands.words}", no in Hands.words)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play")
        assertEquals("Close leads back to the movie", "Small Hours in Vell", Hands.find(Regex("Small Hours in Vell")))
        assertNull(h.state.session)
    }

    @Test
    fun d_nothingComesOfItAndEverythingIsAsItWas() {
        val channel = h.channels()[0]
        fun asBefore(what: String) {
            Hands.until(what) { tv.pages.top is Page.Title && h.state.let { it.card?.key == channel.key && it.question == null && it.tuning == null && !it.paused } }
            Hands.focusOn("Play")
            h.plays("$what: the channel, in the corner", channel.key)
        }
        Hands.onMain { tv.watch(channel) }
        h.plays("a channel", channel.key)
        opens("Small Hours in Vell")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.focusOn("Play it anyway", 20_000)
        Hands.shot("om-5-it-asks-over-a-channel")
        Hands.press(KEYCODE_BACK)
        asBefore("the question is closed")
        Hands.shot("om-6-as-it-was")

        // Over the picture itself a closed question leaves them there.
        val film = film("Small Hours in Vell")
        Hands.onMain { tv.open(Page.Watching); tv.watch(tallylamp.core.wire.Target(film)) }
        Hands.focusOn("Play it anyway", 20_000)
        Hands.press(KEYCODE_BACK)
        Hands.until("the question is gone") { h.state.question == null }
        Thread.sleep(500)
        assertEquals(Page.Watching, tv.pages.top)

        becomesAChild()
        Hands.onMain { tv.watch(channel) }
        h.plays("the channel again", channel.key)
        opens("Small Hours in Vell")
        Hands.press(KEYCODE_DPAD_CENTER)
        told()
        Hands.shot("om-7-a-child-is-told")
        asBefore("a child is told")
    }

    /** Something that is on its way already is only shown larger, and comes there. */
    @Test
    fun e_whatIsStillComingIsOnlyShownLarger() {
        val (a, b) = h.channels()
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        for (c in listOf(b, a)) {
            Hands.onMain {
                tv.open(Page.Guide)
                hub.tuner.play(c)
            }
            Hands.until("the house has answered, and no picture is there yet: it is pressed again") {
                Hands.onMain { h.state.let { it.session?.key == c.key && it.tuning != null }.also { if (it) tv.watch(c) } }
            }
            h.plays("it comes on the whole screen", c.key)
            Thread.sleep(500)
            assertEquals(Page.Watching, tv.pages.top)
        }
    }

    private companion object {
        const val PIN = "2468"
        const val OTHER = "instead of 2 minutes"
        const val ASKS_ADULT = "This may be another movie. An adult can play it."
    }
}
