package tallylamp.tv.outside

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Elsewhere
import tallylamp.core.tune.Phase
import tallylamp.tv.Evening
import tallylamp.tv.Hands

/** Another app of the box plays it: the one in this test's own package, which takes any video and fetches it with nothing but the address. */
class OutsideOnTvTest {
    private val tv = Evening.tv
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Hands.shell("logcat -c")
    }

    private fun other() = Hands.shell("logcat -d -s OtherPlayer:I")
    private fun line() = (runBlocking { Evening.phone.line() } as Good).value.card?.key
    private fun comesBack() {
        Hands.shell("input keyevent $KEYCODE_BACK")
        Hands.until("back in the app") { tv.isShown }
    }

    @Test
    fun aChannelGoesOnThereAndComesBackHere() {
        Evening.watch(a)
        Evening.button("elsewhere") // it is there because there is such an app
        Hands.sees("While you watch there, Tallylamp can't save your place, start the next episode or show alerts")
        assertFalse("the box's own placeholder is no player", "Stub" in Hands.words)
        Hands.shot("o01-which-app")
        Hands.walk(KEYCODE_DPAD_DOWN, "Other player")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.eventually("it fetches the list, without a sign-in") { "fetched status=200" in other() }
        assertTrue(other(), "type=application/x-mpegURL title=${a.title}" in other())
        Hands.until("this app is out of sight, and shows nothing") { !tv.isShown && state.phase == Phase.IDLE }
        Hands.shot("o02-the-other-app")
        Thread.sleep(12_000)
        assertEquals("leaving this app did not end it", a.key, line())
        assertFalse(other(), "status=4" in other().substringAfter("opened type=application/x-mpegURL"))
        comesBack()
        Evening.plays("the channel is back here", a.key)
        assertTrue("and what the other app had is over", (runBlocking { Evening.phone.line() } as Good).value.viewers.size == 1)
        assertEquals("the app that was taken is the first one next time", "Other player", Hands.onMain { tv.outside.apps.first { it.pack == tv.settings.now[All.Picture.elsewhereApp] }.name })
    }

    @Test
    fun aMovieGoesThereWithItsPlaceWhenSomebodyWantsThatAlways() {
        val film = (runBlocking { Evening.phone.browse("films", mapOf("sort" to "title")) } as Good).value.cards.first { "4K" !in it.badges && it.progress == null && !it.seen } // one that nobody has begun
        Hands.onMain {
            val mine = tv.outside.apps.first { it.name == "Other player" }
            tv.settings.choose(All.Picture.elsewhereApp, mine.pack)
            tv.settings.choose(All.Picture.elsewhere, Elsewhere.TITLES)
            tv.open(Page.Title(film.key))
        }
        Hands.focusOn("Play")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.eventually("the file itself, by its bytes") { "fetched status=206" in other() }
        assertTrue(other(), "type=video/* title=${film.title}" in other())
        comesBack()
        assertEquals("on the page it was started from", Page.Title(film.key), tv.pages.top)
        Evening.watch(a) // channels play here
        assertEquals(1, Regex("opened").findAll(other()).count())
    }
}
