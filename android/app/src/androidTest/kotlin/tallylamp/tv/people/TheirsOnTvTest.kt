package tallylamp.tv.people

import android.view.KeyEvent.KEYCODE_Q
import android.view.KeyEvent.KEYCODE_Z
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertFalse
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.tv.Evening
import tallylamp.tv.Hands

/** What is one person's on a TV that several use stays theirs (app/evening.sh tallylamp.tv.people.TheirsOnTvTest). */
class TheirsOnTvTest {
    private val tv = Evening.tv

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() = Evening.begins()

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
            Evening.becomes(people.first { it.name == "Ada" }.id, "1357")
            Hands.onMain { tv.answeredWho() }
            Hands.until("back on the search") { tv.pages.top == Page.Search() }
            Hands.sees("Search")
            Hands.picture("t01-the-field-of-the-next-one")
            assertFalse("what somebody else typed: ${Hands.words}", "zzq" in Hands.words)
        } finally {
            Evening.becomes(people.first { it.name == "Sam" }.id)
        }
    }

    @Test
    fun aNameThatWasPressedIsNotThereForTheNextOne() {
        val people = (runBlocking { Evening.phone.boot() } as Good).value.profiles
        val name = "Percy Ashby"
        Hands.onMain {
            tv.only(Page.Home)
            tv.open(Page.Search(name)) // as a press on a name under a movie opens it
        }
        Hands.sees(name)
        try {
            Hands.onMain { tv.open(Page.People) }
            Hands.sees("Who's watching?")
            Evening.becomes(people.first { it.name == "Ada" }.id, "1357")
            Hands.onMain { tv.answeredWho() }
            Hands.until("back on the search") { tv.pages.top is Page.Search }
            Hands.sees("Search")
            Hands.picture("t02-nor-a-name-that-was-pressed")
            assertFalse("what somebody else searched for: ${Hands.words}", name in Hands.words)
        } finally {
            Evening.becomes(people.first { it.name == "Sam" }.id)
        }
    }

    @Test
    fun backDoesNotLeadThroughWhatTheLastOneOpened() {
        val people = (runBlocking { Evening.phone.boot() } as Good).value.profiles
        val films = (runBlocking { Evening.phone.browse("films", mapOf("sort" to "rating")) } as Good).value.cards
        Hands.onMain {
            tv.only(Page.Home)
            tv.open(Page.Movies)
            tv.open(Page.Title(films[0].key))
            tv.open(Page.Settings())
            tv.open(Page.People)
        }
        Hands.sees("Who's watching?")
        try {
            Evening.becomes(people.first { it.name == "Ada" }.id, "1357")
            Hands.onMain { tv.answeredWho() }
            Hands.until("on in Settings, with nothing but Home behind it") { tv.pages == Pages(Page.Home, Page.Settings()) }
        } finally {
            Evening.becomes(people.first { it.name == "Sam" }.id)
        }
    }
}
