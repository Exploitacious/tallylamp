package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.wire.ProfileRequest
import tallylamp.tv.guide.GuideDesk

/** A child and a grown-up on one TV: what is the child's stays with the child, and how the TV works for everybody is not theirs to change. It runs alone: the child stays in the house after it. */
class ChildTest {
    private val h = HouseHands.it
    private val tv get() = h.tv

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun becomes(id: String, pin: String = "") {
        val no = runBlocking(Dispatchers.Main) { h.hub.choose(id, pin) }
        assertNull("$no", no)
        Hands.until("a list for the arrows") { h.hub.lineup.value != null }
    }

    @Test fun aChildAndTheirGrownUp() {
        h.begin()
        Hands.onMain { tv.settings.change { Settings() } }
        val sam = h.hub.boot.value!!.profile!!
        runBlocking { assertTrue(h.phone.savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "2468")) is Good) }
        val nia = (runBlocking { h.phone.addPerson(ProfileRequest("Grandmother Wilhelmina", "kid", sees = "family")) } as Good).value
        try {
            // Sam goes through one group, and is on a channel of it.
            val scopes = (runBlocking { h.phone.scopes() } as Good).value
            val group = scopes.first { it.id.startsWith("g:") || it.id.startsWith("country:") || it.id == "bar:news" || it.id == "news" }
            Hands.onMain { h.hub.zapThrough(group.id) }
            Hands.until("the arrows go through ${group.name}") { h.hub.lineup.value?.scope == group.id }
            val last = Hands.onMain { h.hub.lineup.value!!.first()!! }
            Hands.onMain { tv.watch(last) }
            h.plays("a channel of it", last.key)

            becomes(nia.id)
            assertTrue("a child has a list of their own, and not that of Sam", Hands.onMain { h.hub.lineup.value!!.scope } != group.id)
            Hands.onMain { tv.only(Page.Home); tv.open(Page.Settings()) }
            Hands.sees(tallylamp.core.settings.Person.languages.label)
            Thread.sleep(700)
            Hands.shot("k-1-settings-of-a-child")
            for (of in listOf(All.ThisTv.opens.label, All.Remote.upIsNext.label, tallylamp.core.settings.Group.HOUSE.label)) assertFalse("$of is not for a child: ${Hands.words}", of in Hands.words)
            Hands.onMain { assertFalse("nor by any other way", tv.settings.choose(All.Remote.upIsNext, false)) }
            assertTrue(tv.settings.now[All.Remote.upIsNext])
            Hands.onMain { assertTrue("how one channel fills the screen is", tv.settings.choose(All.Picture.shape, PictureShape.ZOOM, last.key)) }
            Hands.sees("Only an adult can change this.")
            // What only a grown-up may do is not offered, and the page does not send a child to it either.
            runBlocking {
                for (r in (h.phone.recordings() as Good).value) h.phone.removeRecording(r.id)
                for (s in (h.phone.series() as Good).value) h.phone.endSeries(s.id)
            }
            Hands.onMain { tv.open(Page.Recordings) }
            Hands.sees("Only adults can record.")
            Thread.sleep(700)
            Hands.shot("k-1b-recordings-of-a-child")
            for (of in listOf("Schedule a recording", "Record a series", "choose Record")) assertFalse("$of is not for a child: ${Hands.words}", of in Hands.words)
            Hands.focusOn("Open the guide")
            val soon = System.currentTimeMillis() / 1000 + 7200
            runBlocking { assertTrue(h.phone.record(tallylamp.core.keep.RecordWrite(last.key, soon, soon + 1800, "Tomorrow's Bread")) is Good) }
            Hands.sees("Tomorrow's Bread")
            Hands.walk(KEYCODE_DPAD_DOWN, "Tomorrow's Bread")
            Thread.sleep(500)
            assertFalse("nor to change one: ${Hands.words}", "OK to change" in Hands.words)
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.sees("Only adults can change recordings.")
            Hands.focusOn("Close")
            Hands.shot("k-1c-a-recording-to-a-child")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.onMain { tv.open(Page.People) }
            Hands.sees("Who's watching?")
            Hands.shot("k-2-faces")

            becomes(sam.id, "2468")
            Hands.onMain { tv.answeredWho() }
            assertEquals("Sam goes through the same group as before", group.id, Hands.onMain { h.hub.lineup.value!!.scope })
            Hands.onMain { tv.open(Page.Guide) }
            Hands.until("the guide stands at Sam's last channel") { GuideDesk.now?.grid?.channel?.key == last.key }
            Hands.shot("k-3-guide-of-sam")
        } finally {
            runBlocking { h.phone.savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "")) }
        }
    }
}
