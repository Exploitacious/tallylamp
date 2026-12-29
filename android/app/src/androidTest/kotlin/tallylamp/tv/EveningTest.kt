package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.view.KeyEvent.*
import androidx.compose.ui.Modifier
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Target
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.focusName

/** A first evening with the app, against the real server (app/evening.sh starts both): from a box that knows nothing to the next morning. */
class EveningTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val runner = InstrumentationRegistry.getInstrumentation()
    private val app: Context = runner.targetContext
    private val house = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }
    private val tv: Tv = Hands.onMain { app.tv }
    private val state get() = tv.hub.value!!.tuner.state.value
    private val phone = HouseClient(house.toHttpUrl(), CookiesInMemory())

    private fun open() {
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
    }

    private fun home() = Hands.shell("input keyevent $KEYCODE_HOME").also { Hands.until("the app is hidden") { !tv.isShown } }

    private fun seen(words: String) = Hands.sees(words)

    private fun plays(what: String, key: String? = null) = Hands.until(what, 60_000) {
        state.phase == Phase.PLAYING && (key == null || state.session?.key == key) && tv.player.state.value.let { !it.old && it.picture.shown > 5 }
    }

    private fun lineIsFree() = runBlocking { for (i in 0 until 100) if ((phone.line() as? Good)?.value?.state == "free") return@runBlocking true else kotlinx.coroutines.delay(100); false }

    @Test
    fun aFirstEvening() {
        runBlocking {
            val boot = (phone.signIn("evening-lamp", "Phone", "phone") as Good).value
            assertTrue(phone.choose(boot.profiles.first { it.name == "Sam" }.id) is Good)
        }

        // ---- a box that knows nothing finds the house, and is let in by a phone ----
        open()
        Hands.shot("01-where")
        // A server on Tallylamp's own port is found by itself. One on another port is not, and its address is typed, as its household would.
        Hands.eventually("the server is found, or asked for") { Hands.words.let { "Pair this TV" in it || "No server was found" in it } }
        if ("No server was found" in Hands.words) {
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.shell("input text ${house.toHttpUrl().let { "${it.host}:${it.port}" }}")
            Hands.press(KEYCODE_ENTER)
        }
        seen("Pair this TV")
        Hands.shot("02-code")
        // OK by mistake leads to another address, and Back to the same code, which somebody may be typing on a phone already.
        fun code() = Hands.find(Regex("\\b[A-Z0-9]{3} [A-Z0-9]{3}\\b"))
        Hands.eventually("a code") { code() != null }
        val first = code()
        Hands.focusOn("Change server")
        Hands.press(KEYCODE_DPAD_CENTER)
        seen("Connect to your Tallylamp server")
        Hands.press(KEYCODE_BACK)
        seen("Pair this TV")
        val shown = checkNotNull(code()) { "no code in ${Hands.words}" }
        assertEquals("the code from before", first, shown)
        runBlocking { assertTrue(phone.approve(shown.replace(" ", ""), first = true) is Good) }

        // ---- who is watching: Ada has a PIN ----
        seen("Who's watching?")
        Hands.shot("03-people")
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        seen("Enter Ada's PIN")
        Hands.focusOn("1")
        Hands.press(KEYCODE_1, KEYCODE_1, KEYCODE_1, KEYCODE_1)
        Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        seen("Incorrect PIN")
        Hands.shot("04-wrong-pin")
        Hands.press(KEYCODE_1, KEYCODE_3, KEYCODE_5, KEYCODE_7, KEYCODE_DPAD_CENTER)
        Hands.until("she is in, at Home") { tv.pages == Pages(Page.Home) }
        assertEquals("Ada", tv.hub.value!!.boot.value!!.profile!!.name)
        assertTrue("a phone said that this TV comes first", tv.hub.value!!.boot.value!!.screen!!.first)

        // ---- a channel, full ----
        Hands.until("the list the arrows go through") { tv.hub.value!!.lineup.value != null }
        val list = tv.hub.value!!.lineup.value!!
        val plain = generateSequence(list.first()) { list.beside(it.key, 1) }.take(list.size).filter { c -> listOf("orbit", "silverline", "racing", "square", "copper").none { it in c.key } }.toList()
        val a = plain.first { list.beside(it.key, 1)!!.key == plain[plain.indexOf(it) + 1].key }
        val b = list.beside(a.key, 1)!!
        Hands.onMain { tv.watch(a) }
        plays("the first channel", a.key)
        Hands.shot("05-full").let { assertTrue("the picture fills the screen: ${Hands.colors(it, 0.02, 0.05, 0.98, 0.6)} colors", Hands.colors(it, 0.02, 0.05, 0.98, 0.6) > 25) }
        val surface = System.identityHashCode(tv.player.glass)

        // ---- up and down ----
        Hands.press(KEYCODE_DPAD_UP)
        assertEquals("named at once", b.key, Hands.onMain { (state.passing ?: state.card)?.key })
        plays("the next channel", b.key)
        Hands.shot("06-next")
        Hands.press(KEYCODE_DPAD_DOWN)
        plays("and the one before", a.key)
        Hands.press(KEYCODE_DPAD_UP)
        plays("up again", b.key)
        Hands.press(KEYCODE_DPAD_RIGHT)
        plays("the channel somebody had picked, by one press", a.key)
        Hands.press(KEYCODE_DPAD_RIGHT)
        plays("and the other one again", b.key)

        // ---- Back: the guide with the picture small, and the picture again ----
        Hands.press(KEYCODE_BACK)
        Hands.until("the guide") { tv.pages.top == Page.Guide }
        val small = Hands.shot("07-guide")
        assertTrue("the picture is in its corner", Hands.colors(small, 0.66, 0.08, 0.95, 0.34) > 25)
        val below = { b: android.graphics.Bitmap -> b.copy(android.graphics.Bitmap.Config.ARGB_8888, false).let { s -> (0 until 400).map { s.getPixel(s.width * (5 + it % 20 * 4) / 100, s.height * (50 + it / 20 * 2) / 100) } } }
        // The grid comes with its logos, and then it stands still, which no part of a video does.
        var last = below(small)
        val still = (0 until 8).any {
            Thread.sleep(700)
            val now = below(Hands.shot("07-guide-a-moment-later"))
            (last.zip(now).count { (x, y) -> x != y } < 20).also { last = now }
        }
        assertTrue("and nowhere else: the grid under it stands still", still)
        assertEquals("it never stopped", Phase.PLAYING, Hands.onMain { state.phase })
        val shownBefore = tv.player.state.value.picture.shown
        Thread.sleep(1000)
        assertTrue("it moves", tv.player.state.value.picture.shown > shownBefore + 10)
        Hands.press(KEYCODE_BACK)
        Hands.until("full again") { tv.pages.top == Page.Watching }
        assertEquals("the same player and surface all along", surface, System.identityHashCode(tv.player.glass))
        Hands.shot("08-full-again")

        // ---- held, a key does something else, and only that ----
        Hands.hold(KEYCODE_BACK)
        Hands.until("Home") { tv.pages.top == Page.Home }
        Thread.sleep(500)
        assertEquals("letting go is no press", Page.Home, tv.pages.top)
        Hands.shot("09-home")
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.focusOn("Home") // the entry of the page they are on
        Hands.shot("10-rail")

        // ---- a menu that opens under a finger is not pressed by it ----
        var pressed = 0
        Hands.hold(KEYCODE_DPAD_CENTER, ms = 1200, after = 500) {
            tv.sheets.show("menu") { SideSheet("Menu") { ListRow("Record", { pressed++ }, Modifier.focusName("record", begins = true)) } }
        }
        Hands.focusOn("Record")
        assertEquals("the rest of a hold", 0, pressed)
        Hands.press(KEYCODE_DPAD_CENTER)
        assertEquals("a press", 1, pressed)
        Hands.press(KEYCODE_BACK)
        Hands.focusOn("Home")
        assertEquals("Back closed the menu, and nothing else", Page.Home, tv.pages.top)

        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("Pause works on every page") { state.paused }
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("and Play") { !state.paused && state.phase == Phase.PLAYING }
        Hands.press(KEYCODE_BACK)

        // ---- the Home key: the line is given back, and a moment later all is as it was ----
        home()
        assertTrue("others can watch", lineIsFree())
        open()
        plays("back on what was on", b.key)

        // ---- the box sleeps and wakes by itself ----
        Hands.shell("input keyevent $KEYCODE_SLEEP")
        assertTrue("a box that sleeps holds nothing", lineIsFree())
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        plays("nobody else watches, so it goes on", b.key)
        Hands.shot("11-awake")

        // ---- the network goes, and comes back ----
        Hands.shell("cmd connectivity airplane-mode enable")
        Hands.until("it says so, and goes on from memory for as long as that lasts", 60_000) { state.away || state.phase == Phase.LOST || state.phase == Phase.WAITING }
        Hands.shot("12-no-network")
        Hands.shell("cmd connectivity airplane-mode disable")
        plays("and it goes on by itself", b.key)
        Hands.until("nothing is said any more", 60_000) { !state.away && state.waiting == null && tv.hub.value!!.link.link.value.up }

        // ---- settings go to the house, and come from there ----
        Hands.onMain { tv.settings.choose(All.Banner.seconds, 8) }
        val screen = tv.hub.value!!.boot.value!!.screen!!.id
        runBlocking {
            fun there(j: kotlinx.serialization.json.JsonElement) = tallylamp.core.settings.Settings.read(j)
            var kept = (phone.config(screen) as Good).value
            for (i in 0 until 50) if (there(kept.config)[All.Banner.seconds] != 8) kotlinx.coroutines.delay(100).also { kept = (phone.config(screen) as Good).value } else break
            assertEquals(8, there(kept.config)[All.Banner.seconds])
            val theirs = there(kept.config).with(All.Look.theme, tallylamp.core.settings.Theme.BLACK)
            assertTrue(phone.saveConfig(screen, tallylamp.core.wire.ScreenConfigWrite(kept.rev, theirs.toJson())) is Good)
        }
        Hands.until("what a phone chose for this TV") { tv.settings.now[All.Look.theme] == tallylamp.core.settings.Theme.BLACK && tv.settings.now[All.Banner.seconds] == 8 }

        // ---- a film, and Back to where it was started from ----
        val film = runBlocking { (phone.browse("films", mapOf("sort" to "title")) as Good).value.cards.first { "4K" !in it.badges } }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.focusOn("Play") // a page of the house takes a moment, and nobody presses what is not there yet
        Hands.shot("13-title")
        Hands.press(KEYCODE_DPAD_CENTER)
        plays("the film", film.key)
        val at = state.place.at
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.until("Right skips in a film") { state.phase == Phase.PLAYING && state.place.at > at + 25 }
        Hands.shot("14-film")
        Hands.press(KEYCODE_BACK)
        assertEquals("the time bar goes first: Back takes one thing at a time", Page.Title(film.key), tv.pages.all.dropLast(1).last())
        assertEquals(Page.Watching, tv.pages.top)
        Hands.press(KEYCODE_BACK)
        Hands.until("its page") { tv.pages.top == Page.Title(film.key) }
        Hands.shot("15-title-with-the-film")
        Hands.press(KEYCODE_MEDIA_STOP)
        Hands.until("stopped") { state.phase == Phase.IDLE }

        // ---- nobody leaves by one press ----
        // For the morning after (MorningTest): this household wants its last channel.
        Hands.onMain { tv.settings.choose(All.ThisTv.asLeft, 0); tv.settings.choose(All.ThisTv.opens, tallylamp.core.settings.Opens.LAST) }
        Hands.onMain { tv.open(Page.Home) }
        for (i in 0 until 12) if (tv.pages.all.size > 1) Hands.press(KEYCODE_BACK)
        Hands.press(KEYCODE_BACK)
        assertTrue("one press more says how to leave", tv.isShown)
        seen("Press Back again to exit")
        Hands.press(KEYCODE_BACK)
        Hands.until("two leave") { !tv.isShown }
    }
}
