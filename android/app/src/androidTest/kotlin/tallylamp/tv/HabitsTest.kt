package tallylamp.tv

import tallylamp.tv.frame.GUIDE_NAME
import android.view.KeyEvent.*
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target
import tallylamp.tv.guide.GuideDesk

/**
 * What somebody trips over who has used another app for ten years: the arrows after a channel that does not come, the way back after a look at the next one, live after "Start over", a list that
 * stands still under a key to the side. Each of these was wrong once.
 */
class HabitsTest {
    @get:Rule val fails = Hands.WhenItFails()
    private val tv = Evening.tv
    private val state get() = Evening.state
    private val list get() = Evening.hub.lineup.value!!
    private fun card(key: String): Card = checkNotNull(list[key]) { "$key is not in ${list.scope}" }
    private fun press(vararg k: Int) = Hands.press(*k)
    private val here get() = System.currentTimeMillis() / 1000.0

    @Before fun comes() {
        Evening.begins()
        Evening.panel("fail?source=*&mode=off")
        Hands.onMain { Evening.hub.zapThrough("mine") }
        Hands.until("my channels") { Evening.hub.lineup.value?.scope == "mine" }
    }

    @After fun calm() {
        Evening.panel("fail?source=*&mode=off")
        Evening.panel("config?firstByteMs=50")
    }

    private fun full(key: String) {
        Hands.onMain { tv.watch(card(key)) }
        Evening.plays(key, key)
        Hands.onMain { tv.open(Page.Watching) }
        Evening.alone()
        Thread.sleep(600)
    }

    @Test fun startOverKnowsHowFarBehindItIsAndLiveIsLive() {
        full("c:us:foundry"); full("c:us:meridian-news")
        Hands.hold(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Start over"); press(KEYCODE_DPAD_CENTER)
        Hands.until("from its beginning") { state.program != null && state.phase == Phase.PLAYING && state.place.at < here - 120 }
        Thread.sleep(3000)
        press(KEYCODE_DPAD_CENTER); press(KEYCODE_DPAD_UP) // the bar, and the row with Play and Live
        Hands.shot("h-1-from-the-start")
        val late = here - Hands.onMain { state.place.at }
        assertTrue("$late s late and called live", late < 60 || !Hands.onMain { state.place.newest })
        assertEquals("it says how late", late, Hands.onMain { state.place.behind }, 8.0)
        Hands.walk(KEYCODE_DPAD_LEFT, "Live")
        press(KEYCODE_DPAD_CENTER)
        Hands.until("live") { state.phase == Phase.PLAYING && state.place.newest && here - state.place.at < 40 }
        Hands.shot("h-2-live-again")
    }

    /** A channel that has just come on, and Rewind four times: nobody has that part yet. The picture goes on from where the reel begins, and never stands still. */
    @Test fun backInTheFirstSecondsNeverStandsStill() {
        full("c:us:foundry")
        Hands.onMain { tv.watch(card("c:us:meridian-news")) }
        Evening.plays("it", "c:us:meridian-news")
        repeat(4) { press(KEYCODE_MEDIA_REWIND) }
        Hands.shot("h-3-back-too-far")
        var stood = 0
        var last = Hands.onMain { state.place.at }
        repeat(75) {
            Thread.sleep(1000)
            val now = Hands.onMain { state.place.at }
            stood = if (now <= last) stood + 1 else 0
            last = now
            assertTrue("the picture stands for $stood s, and says \"${state.waiting}\"", stood < 6)
        }
        assertEquals("c:us:meridian-news", state.session?.key)
    }

    /** From two and a half minutes ago to the end of what the archive has: it goes on live by itself and does not stand there. */
    @Test fun fromTheArchiveItGoesOnToLive() {
        full("c:us:foundry")
        val from = here.toLong() - 100
        Hands.onMain { Evening.hub.tuner.play(Target("c:us:meridian-news", start = from, stop = from + 3600), card("c:us:meridian-news")) }
        Hands.until("from the archive") { state.phase == Phase.PLAYING && state.session?.key == "c:us:meridian-news" }
        assertFalse("a minute and a half ago is not live: ${state.place}, asked for ${state.target}, began at ${state.session?.start}", Hands.onMain { state.place.newest })
        var stood = 0
        var last = Hands.onMain { state.place.at }
        val end = android.os.SystemClock.elapsedRealtime() + 180_000
        while (!Hands.onMain { state.place.newest }) {
            Thread.sleep(1000)
            val now = Hands.onMain { state.place.at }
            stood = if (now <= last) stood + 1 else 0
            last = now
            assertTrue("the picture stands for $stood s, and says \"${state.waiting}\"", stood < 7)
            assertTrue("it never gets to live", android.os.SystemClock.elapsedRealtime() < end)
        }
        Hands.shot("h-4-on-to-live")
        assertTrue(here - Hands.onMain { state.place.at } < 40)
    }

    @Test fun upGoesOnFromAChannelThatDoesNotCome() {
        full("c:us:foundry")
        Evening.panel("fail?source=*&mode=404")
        press(KEYCODE_DPAD_UP)
        Hands.until("it says so") { state.trouble != null }
        Thread.sleep(800)
        Hands.shot("h-5-does-not-come")
        press(KEYCODE_DPAD_LEFT)
        Hands.until("the list opens over it, where they are") { GuideDesk.now?.grid?.channel?.key == "c:us:workshop" }
        Hands.shot("h-6-list-over-trouble")
        press(KEYCODE_BACK)
        Hands.until("the list is closed") { tv.watch.list == null && state.trouble != null }
        Evening.panel("fail?source=*&mode=off")
        press(KEYCODE_DPAD_UP)
        Evening.plays("Up goes on to the next", list.beside("c:us:workshop", 1)!!.key, 15_000)
    }

    @Test fun aChannelThatDidNotComeIsTriedAgainAndTheGuideOpensThere() {
        full("c:us:foundry")
        Evening.panel("fail?source=*&mode=404")
        press(KEYCODE_DPAD_UP)
        Hands.until("it says so") { state.trouble != null }
        Evening.panel("fail?source=*&mode=off")
        Evening.plays("it comes by itself", "c:us:workshop", 40_000)
        Evening.panel("fail?source=*&mode=404")
        press(KEYCODE_DPAD_UP)
        Hands.until("the next one does not come either") { state.trouble != null }
        val at = Hands.onMain { state.trouble!!.resume!!.key }
        press(KEYCODE_BACK)
        Hands.until("the guide stands at it") { tv.pages.top == Page.Guide && GuideDesk.now?.grid?.channel?.key == at }
        Hands.shot("h-7-guide-after-trouble")
    }

    @Test fun rightLeadsSomewhereAfterUpAndDown() {
        full("c:us:ember"); full("c:us:foundry")
        press(KEYCODE_DPAD_UP); Evening.plays("next", "c:us:workshop"); Thread.sleep(800)
        press(KEYCODE_DPAD_DOWN); Evening.plays("back", "c:us:foundry"); Thread.sleep(800)
        press(KEYCODE_DPAD_RIGHT)
        Evening.plays("the one before both", "c:us:ember")
    }

    @Test fun sidewaysNeverMovesTheRows() {
        full("c:us:foundry")
        press(KEYCODE_BACK)
        Hands.until("the guide") { GuideDesk.now?.grid?.channel?.key == "c:us:foundry" }
        Thread.sleep(1200)
        val view = Hands.onMain { GuideDesk.now!!.grid.viewport }
        val top = view.targetTop
        Hands.shot("h-8-guide-opens")
        assertEquals("the channel is in the middle", 3, Hands.onMain { GuideDesk.now!!.grid.cursor.channel } - top)
        press(KEYCODE_DPAD_RIGHT)
        assertEquals("the row at the top", top, Hands.onMain { view.targetTop })
    }

    @Test fun whatIsUnderTheRingStaysWhenThePictureComes() {
        full("c:us:cobalt"); full("c:us:foundry"); full("c:us:ember")
        Evening.panel("config?firstByteMs=4000")
        press(KEYCODE_DPAD_RIGHT)
        Thread.sleep(300)
        press(KEYCODE_DPAD_CENTER)
        Thread.sleep(400)
        val had = Hands.focused.trim()
        assertTrue("the one that is still on is there already: $had", had.startsWith("Ember"))
        press(KEYCODE_DPAD_RIGHT)
        val next = Hands.focused.trim()
        assertNotEquals(had, next)
        Evening.plays("it comes", "c:us:foundry")
        Thread.sleep(500)
        assertEquals(next.substringBefore(','), Hands.focused.trim().substringBefore(','))
    }

    @Test fun theMenuOpensAtThePageAndOkLeadsIntoIt() {
        full("c:us:foundry")
        press(KEYCODE_BACK); Thread.sleep(700)
        press(KEYCODE_DPAD_LEFT); Thread.sleep(300); press(KEYCODE_DPAD_LEFT)
        Hands.focusOn(GUIDE_NAME)
        Hands.shot("h-9-menu")
        press(KEYCODE_DPAD_CENTER); Thread.sleep(600)
        assertTrue("still in the menu: ${Hands.focused}", GUIDE_NAME !in Hands.focused)
        assertEquals("the keys are the grid's", tallylamp.tv.guide.On.GRID, Hands.onMain { GuideDesk.now!!.on })
        // One thing at a time: from the menu to the groups, and from the groups to the grid.
        press(KEYCODE_DPAD_LEFT); Thread.sleep(300); press(KEYCODE_DPAD_LEFT); Hands.focusOn(GUIDE_NAME)
        press(KEYCODE_BACK); Thread.sleep(400)
        assertEquals(tallylamp.tv.guide.On.GROUPS, Hands.onMain { GuideDesk.now!!.on })
        // On another page Back closes the menu, and the page stays.
        Hands.onMain { tv.open(Page.Movies) }
        Thread.sleep(2500)
        press(KEYCODE_DPAD_LEFT)
        for (n in 0 until 8) if ("Movies" in Hands.focused && GUIDE_NAME !in Hands.focused) break else { press(KEYCODE_DPAD_LEFT); Thread.sleep(300) }
        Hands.focusOn("Movies")
        press(KEYCODE_BACK); Thread.sleep(500)
        assertEquals(Page.Movies, tv.pages.top)
        assertTrue("the menu is closed: ${Hands.focused}", Hands.focused.trim() != "Movies")
    }

    @Test fun theGroupsShowTheirChannels() {
        full("c:us:foundry")
        press(KEYCODE_BACK); Thread.sleep(700)
        press(KEYCODE_DPAD_LEFT); Thread.sleep(600)
        press(KEYCODE_DPAD_DOWN); Thread.sleep(900)
        Hands.shot("h-10-groups")
    }

    @Test fun fromAGameTheArrowsGoOn() {
        full("c:us:foundry")
        val game = kotlinx.coroutines.runBlocking { (Evening.phone.games("now") as tallylamp.core.house.Good).value.events.first { it.feeds.isNotEmpty() && it.begins in 1..(here.toLong()) && !it.stale } }
        Hands.onMain { tv.watch(tallylamp.core.browse.Board.card(game, here.toLong())) }
        Evening.plays("a game", game.key)
        Hands.onMain { tv.watch.gone() }
        press(KEYCODE_INFO)
        Hands.shot("h-11-game")
        press(KEYCODE_DPAD_LEFT)
        Hands.until("the list opens at the last channel") { GuideDesk.now?.grid?.channel?.key == "c:us:foundry" }
        press(KEYCODE_BACK); Thread.sleep(400)
        Evening.alone()
        press(KEYCODE_DPAD_UP)
        Evening.plays("Up goes on from there", "c:us:workshop")
    }

    @Test fun nobodyGoesBackIntoAMovie() {
        full("c:us:foundry")
        Hands.onMain { tv.only(Page.Home); tv.open(Page.Movies); tv.open(Page.Title(FILM)); tv.watch(Target(FILM)) }
        Evening.plays("a movie", FILM)
        Evening.alone()
        press(KEYCODE_BACK)
        Hands.until("its page, and it waits") { tv.pages.top == Page.Title(FILM) && state.paused }
        Hands.shot("h-12-left-a-movie")
        press(KEYCODE_BACK); Hands.until("Movies") { tv.pages.top == Page.Movies }
        press(KEYCODE_BACK); Hands.until("Home") { tv.pages.top == Page.Home }
        press(KEYCODE_BACK)
        Evening.plays("television", "c:us:foundry")
        assertEquals(Page.Watching, tv.pages.top)
    }

    /** The provider lets go of a channel under way: that is what is said, for as long as it is so, and nothing is played twice. */
    @Test fun aChannelThatBreaksOffSaysSo() {
        full("c:us:foundry")
        Evening.panel("fail?source=*&mode=drop&after=8s&times=1")
        full("c:us:cobalt")
        Evening.panel("fail?source=*&mode=404")
        val moments = ArrayList<Double>()
        Hands.until("the picture stands, and it is said why", 40_000) { state.waiting?.contains("has stopped sending") == true }
        Hands.shot("h-13-stopped-sending")
        val stood = Hands.onMain { state.place.at }
        repeat(10) {
            moments += Hands.onMain { state.place.at }
            assertTrue("said all the time, and not \"${state.waiting}\"", state.waiting?.contains("has stopped sending") == true)
            Thread.sleep(1000)
        }
        Evening.panel("fail?source=*&mode=off")
        Evening.plays("it goes on by itself", "c:us:cobalt", 40_000)
        assertTrue("nothing is played twice: ${moments.min()} after $stood", moments.min() >= stood - 0.5)
        assertTrue("from $stood on, and not from ${state.place.at}", Hands.onMain { state.place.at } >= stood - 0.5)
    }

    private companion object {
        const val FILM = "m:05-florians-road-2024"
    }
}
