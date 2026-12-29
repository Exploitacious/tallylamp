package tallylamp.tv.people

import android.view.KeyEvent.KEYCODE_Q
import android.view.KeyEvent.KEYCODE_Z
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.tv.Evening
import tallylamp.tv.Hands

/** What is one person's on a TV that several use stays theirs (app/evening.sh tallylamp.tv.people.TheirsOnTvTest). */
class TheirsOnTvTest {
    private val tv = Evening.tv

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() = Evening.begins()

    private fun becomes(id: String, pin: String = "") {
        assertNull(runBlocking(Dispatchers.Main) { Evening.hub.choose(id, pin) })
        Hands.until("a list for the arrows") { Evening.hub.lineup.value != null }
    }

    @Test
    fun whatWasTypedIsNotThereForTheNextOne() {
        val people = (runBlocking { Evening.phone.boot() } as Good).value.profiles
        Hands.onMain {
            tv.only(Page.Home)
            tv.open(Page.Search())
        }
        Hands.until("the letters have the ring") { Hands.anything }
        Hands.press(KEYCODE_Z, KEYCODE_Z, KEYCODE_Q)
        Hands.sees("zzq")
        try {
            // Somebody else says who they are, over the page where it was typed, and goes on there.
            Hands.onMain { tv.open(Page.People) }
            Hands.sees("Who's watching?")
            becomes(people.first { it.name == "Ada" }.id, "1357")
            Hands.onMain { tv.answeredWho() }
            Hands.until("back on the search") { tv.pages.top == Page.Search() }
            Hands.sees("Search")
            Hands.picture("t01-the-field-of-the-next-one")
            assertFalse("what somebody else typed: ${Hands.words}", "zzq" in Hands.words)
        } finally {
            becomes(people.first { it.name == "Sam" }.id)
        }
    }
}
