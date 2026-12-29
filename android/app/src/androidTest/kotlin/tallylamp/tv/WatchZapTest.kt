package tallylamp.tv

import android.view.KeyEvent.*
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.BannerLook
import tallylamp.core.settings.Edge
import tallylamp.core.tune.Phase
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.Shows

/** Going through the channels as somebody does it every evening: the banner, the way back, the row of recent ones, a number. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class WatchZapTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val desk get() = tv.watch
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }
    private val b by lazy { Evening.channels[1] }
    private val c by lazy { Evening.channels[2] }

    @Before
    fun begins() = Evening.begins()

    @Test
    fun a_everyPressIsAnsweredAtOnce() {
        Hands.onMain { tv.settings.choose(All.Banner.seconds, 15) }
        Evening.watch(a)
        Hands.sees(a.title)
        Hands.shot("z01-banner")
        Hands.onMain { tv.settings.choose(All.Banner.seconds, 5) }
        Evening.alone()
        Evening.panel("config?firstByteMs=1500")
        val asked = System.nanoTime()
        Hands.press(KEYCODE_DPAD_UP)
        val answered = (System.nanoTime() - asked) / 1_000_000
        assertEquals("the banner names it with the press", b.key, Hands.onMain { (state.passing ?: state.card)?.key })
        assertEquals(Shows.BANNER, desk.over.shows)
        println("$answered ms from the press to a screen that is drawn")
        assertTrue("the old picture plays on", tv.player.state.value.old || state.phase == Phase.TUNING)
        Hands.shot("z02-on-its-way")
        Hands.sees(b.title)
        Evening.plays("the next one", b.key)
        Hands.until("the banner leaves by itself", 9000) { desk.over.shows == Shows.NOTHING }
        Hands.shot("z03-alone")
        Hands.press(KEYCODE_DPAD_RIGHT)
        Evening.plays("one key leads back", a.key)
    }

    @Test
    fun b_aHeldKeyRunsWithoutTuning() {
        Evening.watch(a)
        val sessions = HashSet<String>()
        val over = java.util.concurrent.atomic.AtomicBoolean() // waiting for the main thread swallows an interrupt, and then this went on for ever
        val watcher = Thread {
            while (!over.get()) {
                Hands.onMain {
                    state.session?.let { sessions += it.id }
                }
                try { Thread.sleep(20) } catch (_: InterruptedException) { return@Thread }
            }
        }.apply { start() }
        Hands.hold(KEYCODE_DPAD_DOWN, ms = 2200)
        Hands.shot("z04-held")
        Evening.plays("where the finger stopped")
        over.set(true)
        watcher.interrupt()
        watcher.join()
        val list = Evening.hub.lineup.value!!
        val far = generateSequence(a) { list.beside(it.key, -1) }.take(list.size).indexOfFirst { it.key == state.card!!.key }
        assertTrue("Down runs too, and is no search: $far channels", far > 6)
        assertEquals(Page.Watching, tv.pages.top)
        assertTrue("nothing in between was asked for, only the first press and the last one: ${sessions.size}", sessions.size <= 3)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Evening.plays("still one key back to what was watched", a.key)
    }

    @Test
    fun c_theCardIsForWhatTakesLonger() {
        Evening.watch(a)
        Evening.alone()
        Evening.panel("config?firstByteMs=6500")
        Hands.press(KEYCODE_DPAD_UP)
        Thread.sleep(1800)
        val early = Hands.shot("z05-two-seconds")
        assertTrue("the last picture is still there", Hands.colors(early, 0.05, 0.05, 0.95, 0.5) > 25)
        Thread.sleep(2200)
        val late = Hands.shot("z06-tuning-card")
        assertTrue("the card has taken its place", late.getPixel(late.width / 60, late.height / 2).let { it and 0xFFFFFF } == 0)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Evening.plays("Right goes back also from there", a.key)
    }

    @Test
    fun d_okIsTheRowOfRecentChannels() {
        Hands.onMain { tv.settings.choose(All.Banner.recentAfter, 5) }
        Evening.watch(c)
        Thread.sleep(5500)
        Evening.watch(b)
        Thread.sleep(5500)
        Evening.watch(a)
        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals(BarRow.RECENTS, desk.over.row)
        Hands.focusOn(b.title)
        Hands.shot("z07-recents")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("OK and OK is the channel before", b.key)

        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals("the one before is the first, and the present one is not among them", listOf(a.title, c.title), Hands.onMain { desk.recents(state).filterIsInstance<tallylamp.tv.watch.RecentTile.Of>().map { it.card.title }.take(2) })
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn(c.title)
        Hands.hold(KEYCODE_DPAD_CENTER)
        assertFalse("held, it leaves the row", desk.recents(state).any { it.toString().contains(c.key) })
        assertEquals("and is not tuned to", b.key, state.card?.key)
        Hands.shot("z08-one-less")
        Hands.press(KEYCODE_BACK)
        assertEquals("Back takes the bar away and nothing else", Shows.NOTHING to Page.Watching, desk.over.shows to tv.pages.top)

        Hands.onMain { tv.settings.choose(All.Banner.panel, 5) }
        Hands.press(KEYCODE_DPAD_CENTER)
        Thread.sleep(3500)
        Hands.press(KEYCODE_DPAD_LEFT)
        Thread.sleep(3500)
        assertEquals("every key gives it its time anew", Shows.BAR, desk.over.shows)
        Hands.focusOn("Guide")
        Hands.until("then it leaves", 4000) { desk.over.shows == Shows.NOTHING }
        Hands.press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_CENTER)
        Hands.until("the guide is in it") { tv.pages.top == Page.Guide }
        Hands.press(KEYCODE_BACK)
        assertEquals("and coming back the picture is alone", Shows.NOTHING, desk.over.shows)
    }

    @Test
    fun e_lookingAtOtherChannels() {
        Evening.watch(a)
        Evening.alone()
        Hands.press(KEYCODE_INFO)
        assertTrue(desk.over.asked)
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.sees(c.title)
        Hands.shot("z09-looking")
        Thread.sleep(600)
        assertEquals("nothing is tuned to", a.key, state.card?.key)
        assertNull(state.tuning)
        Hands.press(KEYCODE_BACK)
        assertEquals("Back stays where one is", a.key to null, state.card?.key to desk.looks)
        assertEquals(Page.Watching, tv.pages.top)
        Hands.press(KEYCODE_INFO, KEYCODE_DPAD_UP, KEYCODE_DPAD_CENTER)
        Evening.plays("OK watches it", b.key)
    }

    @Test
    fun f_aNumber() {
        Evening.watch(a)
        Evening.alone()
        val digits = "${c.number}"
        digits.forEach { Hands.press(KEYCODE_0 + (it - '0')) }
        Hands.until("what it can become") { state.typed?.matches?.isNotEmpty() == true } // before anything is read off the screen, which on a busy machine takes longer than the digits wait
        Hands.shot("z10-digits")
        Hands.press(KEYCODE_DPAD_CENTER)
        Evening.plays("the first match", c.key)
        Hands.press(KEYCODE_9, KEYCODE_9, KEYCODE_9, KEYCODE_9)
        Hands.sees("No channel with this number")
        Hands.until("it goes away by itself") { state.typed == null }
        Hands.press(KEYCODE_9, KEYCODE_BACK)
        assertNull("Back forgets it", state.typed)
        assertEquals("and does nothing else", c.key to Page.Watching, state.card?.key to tv.pages.top)
    }

    @Test
    fun g_howTheBannerLies() {
        Evening.watch(b)
        fun looks(name: String) {
            Evening.alone()
            Hands.press(KEYCODE_INFO)
            Thread.sleep(700)
            Hands.shot(name)
            Hands.press(KEYCODE_INFO)
        }
        Hands.onMain { tv.settings.choose(All.Banner.look, BannerLook.CARD) }
        looks("z12-on-a-card")
        Hands.onMain {
            tv.settings.choose(All.Banner.look, BannerLook.OPEN)
            tv.settings.choose(All.Banner.edge, Edge.TOP)
            tv.settings.choose(All.Banner.groupName, true)
            tv.settings.choose(All.Banner.size, true)
            tv.settings.choose(All.Banner.rate, true)
        }
        looks("z13-at-the-top")
        Hands.onMain {
            tv.settings.choose(All.Banner.corner, true)
            tv.settings.choose(All.Banner.cornerDate, true)
        }
        Hands.shot("z14-clock")
        assertNotNull(Hands.find(Regex("""\d{1,2}:\d\d [AP]M""")))
        Hands.onMain { tv.settings.choose(All.Banner.onChange, false) }
        Hands.press(KEYCODE_DPAD_UP)
        assertEquals("who wants no banner has none", Shows.NOTHING, desk.over.shows)
    }

    @Test
    fun h_theListIsOneKeyAway() {
        Evening.watch(a)
        Evening.alone()
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("the channel list") { desk.list != null }
        Hands.until("on the channel that is on") { tallylamp.tv.guide.GuideDesk.now?.grid?.channel?.key == a.key }
        Hands.shot("z15-list")
        Hands.press(KEYCODE_BACK)
        assertNull(desk.list)
        assertEquals(Page.Watching, tv.pages.top)
    }

    @Test
    fun i_largeWordsAndWideMargins() {
        Hands.onMain { tv.settings.choose(All.Banner.recentNames, false) }
        val bare = checkNotNull(generateSequence(a) { Evening.hub.lineup.value!!.beside(it.key, 1) }.take(200).firstOrNull { it.on == null && it.kind == "channel" }) { "no channel of this house is without listings, so what it says of one cannot be seen" }
        Hands.onMain {
            tv.settings.choose(All.Look.text, tallylamp.core.settings.Size.LARGE)
            tv.settings.choose(All.ThisTv.sides, 4)
            tv.settings.choose(All.ThisTv.ends, 4)
        }
        Evening.watch(b)
        Evening.watch(a)
        Evening.alone()
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.shot("z20-large-recents")
        Hands.press(KEYCODE_DPAD_UP)
        Hands.shot("z21-large-time")
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
        Hands.shot("z22-large-buttons")
        Evening.alone()

        // All the buttons there are, more than fit beside each other.
        Hands.onMain { tv.settings.choose(All.Banner.buttonsOff, emptyList()) }
        Hands.hold(KEYCODE_DPAD_CENTER)
        val many = Hands.onMain { desk.buttons(state) }
        repeat(many.size - 1) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.focusOn(tallylamp.core.settings.MenuButton.LEAVE.label)
        Hands.shot("z24-all-buttons")
        Hands.press(KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)
        Hands.focusOn(tallylamp.core.settings.MenuButton.SHOWS.label)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("from the picture to the shows, with the picture small") { tv.pages.top == Page.Shows && state.phase == Phase.PLAYING }
        Hands.press(KEYCODE_BACK)

        Hands.onMain {
            tv.settings.choose(All.Banner.corner, true)
            tv.settings.choose(All.Banner.cornerAt, tallylamp.core.settings.Corner.BOTTOM_LEFT)
            tv.settings.choose(All.Banner.cornerSize, tallylamp.core.settings.Size.LARGE)
            tv.settings.choose(All.Banner.cornerGlass, tallylamp.core.settings.SeeThrough.MOST)
        }
        Evening.alone()
        Hands.shot("z25-clock-elsewhere")
        Hands.press(KEYCODE_CHANNEL_UP)
        assertEquals("the channel keys do what the arrows do", b.key, Hands.onMain { (state.passing ?: state.card)?.key })
        Hands.onMain { tv.settings.choose(All.Banner.plot, tallylamp.core.settings.When.CHANGE) }
        Evening.plays("the next one", b.key)
        Evening.alone()
        Hands.press(KEYCODE_INFO)
        Thread.sleep(600)
        val plot = desk.plot(b.key, state.program!!.s).orEmpty()
        assertTrue("what it is about is for a channel change alone", plot.isNotEmpty() && plot.take(20) !in Hands.words)
        Evening.alone()
        Hands.onMain { tv.watch(bare) }
        Hands.sees("No program information")
        Hands.shot("z23-no-listings")
    }
}
