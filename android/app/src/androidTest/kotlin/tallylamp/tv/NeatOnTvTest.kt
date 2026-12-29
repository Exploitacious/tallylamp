package tallylamp.tv

import android.graphics.Bitmap
import android.view.KeyEvent.*
import android.view.View
import android.view.ViewGroup
import android.view.ViewTreeObserver
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.node.RootForTest
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getAllSemanticsNodes
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.text.TextLayoutResult
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.RecordWrite
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.ProfileRequest
import tallylamp.core.wire.SeriesRule
import tallylamp.tv.look.Look

/**
 * That nothing is cut, lost or said twice (app/evening.sh tallylamp.tv.NeatOnTvTest): the ring whole wherever it stands, times said to their end, words over the picture clear of the banner, a way on in
 * every sheet that has nothing to show, one pad wherever the house wants a PIN, and words that say what is so.
 */
class NeatOnTvTest {
    @get:Rule
    val sees = Hands.WhenItFails()
    private val tv get() = Evening.tv
    private val hub get() = Evening.hub
    private val phone get() = Evening.phone
    private val runner = InstrumentationRegistry.getInstrumentation()

    @Before
    fun begins() {
        net(on = true)
        Evening.begins()
        Evening.phoneStops()
        Hands.onMain { tv.settings.change { Settings() }; tv.only(Page.Home) }
    }

    @After
    fun over() {
        net(on = true)
        animations(1f)
        Hands.onMain { tv.settings.change { Settings() }; tv.sheets.clear() }
    }

    private fun <T> ask(what: suspend () -> Answer<T>): T = runBlocking { when (val a = what()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }

    private fun net(on: Boolean) {
        Hands.shell("cmd connectivity airplane-mode ${if (on) "disable" else "enable"}")
        // The network takes a while to come back, and whatever runs next must not find it still gone.
        if (on) Hands.eventually("the network is back", 60_000) { runBlocking { phone.health() } is Good }
    }

    private fun animations(times: Float) {
        Hands.shell("settings put global animator_duration_scale $times")
    }

    // ---- what is on the screen, as the app itself says it ----

    private fun nodes(merged: Boolean): List<SemanticsNode> {
        fun roots(v: View): List<RootForTest> = listOfNotNull(v as? RootForTest) + ((v as? ViewGroup)?.let { g -> (0 until g.childCount).flatMap { roots(g.getChildAt(it)) } }.orEmpty())
        return ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).flatMap { roots(it.window.decorView) }.flatMap { it.semanticsOwner.getAllSemanticsNodes(mergingEnabled = merged) }
    }

    private class Text(val says: String, val cutShort: Boolean, val cutDown: Boolean)

    /** Every text that is laid out now, with whether it ends early or loses the foot of its letters. */
    private fun texts(): List<Text> = Hands.onMain {
        nodes(merged = false).mapNotNull { n ->
            val get = n.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action ?: return@mapNotNull null
            val out = mutableListOf<TextLayoutResult>()
            get(out)
            val r = out.firstOrNull() ?: return@mapNotNull null
            Text(r.layoutInput.text.text, (0 until r.lineCount).any(r::isLineEllipsized), r.multiParagraph.height - r.size.height > 1.5f)
        }
    }

    /** Where the ring is drawn around what has the focus, and on which of its sides there is none. Null: nothing has the focus, or what has it shows that in another way. */
    private fun cutRing(): String? {
        class At(val says: String, val left: Float, val top: Float, val width: Float, val height: Float)
        val at = Hands.onMain {
            nodes(merged = true).lastOrNull { it.config.getOrNull(SemanticsProperties.Focused) == true }?.let { n ->
                // Both corners as they are drawn: a tile with focus is a little larger than it is laid out.
                val from = n.layoutInfo.coordinates.localToWindow(Offset.Zero)
                val to = n.layoutInfo.coordinates.localToWindow(Offset(n.size.width.toFloat(), n.size.height.toFloat()))
                At(
                    (n.config.getOrNull(SemanticsProperties.ContentDescription).orEmpty() + n.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text }).joinToString(" "),
                    from.x, from.y, to.x - from.x, to.y - from.y,
                )
            }
        } ?: return null
        val ring = Hands.onMain { Look.of(tv.settings.now).tones.focus.toArgb() }
        val shot: Bitmap = Hands.now().copy(Bitmap.Config.ARGB_8888, false)
        fun lit(x: Int, y: Int): Boolean {
            if (x !in 0 until shot.width || y !in 0 until shot.height) return false
            val p = shot.getPixel(x, y)
            return (0..16 step 8).all { s -> kotlin.math.abs((p shr s and 255) - (ring shr s and 255)) < 28 }
        }
        // Looked through outward from each side, at three places along it: the ring is a run of its color a little way out.
        fun side(x: (Int, Float) -> Int, y: (Int, Float) -> Int) = listOf(0.3f, 0.5f, 0.7f).count { along -> (0..12).any { out -> (0..2).all { lit(x(out + it, along), y(out + it, along)) } } } >= 2
        val sides = mapOf(
            "left" to side({ out, _ -> (at.left - out).toInt() }, { _, a -> (at.top + at.height * a).toInt() }),
            "right" to side({ out, _ -> (at.left + at.width + out - 1).toInt() }, { _, a -> (at.top + at.height * a).toInt() }),
            "top" to side({ _, a -> (at.left + at.width * a).toInt() }, { out, _ -> (at.top - out).toInt() }),
            "bottom" to side({ _, a -> (at.left + at.width * a).toInt() }, { out, _ -> (at.top + at.height + out - 1).toInt() }),
        )
        val gone = sides.filterValues { !it }.keys
        return if (gone.isEmpty() || gone.size == 4) null else "\"${at.says.take(40)}\" has no ring at its $gone"
    }

    private val cut = linkedSetOf<String>()

    /** Presses, and after each press looks at the ring. */
    private fun walks(where: String, vararg codes: Int) {
        look(where)
        for (code in codes) {
            Hands.press(code)
            Thread.sleep(450)
            look(where)
        }
    }

    private fun look(where: String) {
        val no = cutRing() ?: return
        if (cut.add("$where: $no")) Hands.keep("ring-cut-${cut.size}", Hands.now())
    }

    private fun times(code: Int, n: Int) = IntArray(n) { code }

    private fun page(p: Page, sees: String) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); tv.open(p) }
        Hands.sees(sees)
        Thread.sleep(900)
    }

    private fun recordingsAhead() {
        val (a, b) = Evening.channels
        val day = LocalDateTime.of(LocalDate.now().plusDays(1), java.time.LocalTime.of(11, 30)).atZone(ZoneId.systemDefault()).toEpochSecond()
        val night = day + 12 * 3600
        for (r in ask { phone.recordings() }) ask { phone.removeRecording(r.id) }
        for (s in ask { phone.series() }) ask { phone.endSeries(s.id) }
        // Each runs over noon or over midnight, so that both halves of the day are said.
        ask { phone.record(RecordWrite(a.key, day, day + 3600, "Over Noon")) }
        ask { phone.record(RecordWrite(b.key, night, night + 3600, "Over Midnight")) }
        ask { phone.addSeries(SeriesRule(a.key, "Nothing Of This Name")) }
    }

    /** A movie that is on a channel on another day, so that the day and the hour are said. */
    private fun airs(): Card = ask { phone.browse("films", mapOf("sort" to "title"), limit = 200) }.cards.first { c -> ask { phone.title(c.key) }.onTv.any { it.starts > System.currentTimeMillis() / 1000 + 86_400 } }

    // ---- the ring ----

    @Test
    fun a_theRingIsWholeWhereverItStands() {
        recordingsAhead()
        for (size in listOf(Size.NORMAL, Size.LARGE)) {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, size) } }

            page(Page.Recordings, "Over Noon")
            walks("Recordings", KEYCODE_DPAD_UP, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT)

            page(Page.Events, "Events")
            walks("Events", KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, *times(KEYCODE_DPAD_LEFT, 4), *times(KEYCODE_DPAD_RIGHT, 6), KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)

            page(Page.Settings(Group.REMOTE.name), Group.REMOTE.label)
            Hands.press(KEYCODE_DPAD_RIGHT)
            Hands.walkTo("Customize remote buttons")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.sees("Full screen")
            walks("Remote buttons", KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, *times(KEYCODE_DPAD_LEFT, 6), *times(KEYCODE_DPAD_RIGHT, 7))

            page(Page.Wall("films"), "Movies")
            walks("All movies", KEYCODE_DPAD_UP, *times(KEYCODE_DPAD_LEFT, 8), *times(KEYCODE_DPAD_RIGHT, 8), KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, *times(KEYCODE_DPAD_LEFT, 6))

            page(Page.Movies, "Everything")
            walks("Movies", KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)

            page(Page.Home, "Home")
            walks("Home", KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)

            page(Page.MyList, "Watchlist")
            walks("Watchlist", KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT)

            page(Page.History(), "History")
            Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
            walks("History", *times(KEYCODE_DPAD_RIGHT, 4), *times(KEYCODE_DPAD_LEFT, 4))

            page(Page.Search(titles = true), "Search")
            walks("Search", *times(KEYCODE_DPAD_RIGHT, 8), KEYCODE_DPAD_UP, KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT)

            val show = ask { phone.browse("shows") }.cards.first()
            page(Page.Title(show.key), show.title)
            Hands.until("its episodes", 30_000) { "Season" in Hands.words || "episode" in Hands.words }
            walks("A show", KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_LEFT, KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)

            // Sheets with a field or a button first and last, which a list that scrolls is where the ring gets lost.
            page(Page.Home, "Home")
            Hands.onMain { tv.sheets.show("name") { tallylamp.tv.guide.NameSheet("List name", "", tallylamp.tv.kit.rememberSending(tv)) {} } }
            Hands.sees("List name")
            Thread.sleep(600)
            walks("A name to type", KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
            Hands.onMain { tv.sheets.clear(); tv.keeping.show() }
            Hands.sees("Record a series")
            Thread.sleep(600)
            walks("A series to find", KEYCODE_DPAD_DOWN, KEYCODE_DPAD_UP)
            Hands.onMain { tv.sheets.clear() }
        }
        assertTrue("the ring is cut:\n${cut.joinToString("\n")}", cut.isEmpty())
    }

    // ---- times and letters ----

    @Test
    fun b_timesAreSaidToTheirEndAndNoLettersAreCut() {
        recordingsAhead()
        val found = linkedSetOf<String>()
        val time = Regex("""\d:\d\d""")
        val onTv = airs()
        for (size in listOf(Size.NORMAL, Size.LARGE)) {
            Hands.onMain { tv.settings.change { Settings().with(All.Look.text, size) } }
            fun look(where: String) {
                Thread.sleep(700)
                for (t in texts()) {
                    if (t.cutShort && time.containsMatchIn(t.says)) found += "$size $where: ends early \"${t.says}\""
                    if (t.cutDown) found += "$size $where: cut at its foot \"${t.says}\""
                }
            }
            page(Page.Recordings, "Over Noon")
            look("Recordings")
            Hands.shot("neat-recordings-${size.id}")

            page(Page.Home, "Home")
            look("Home")
            Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_DOWN)
            look("Home, rows")
            page(Page.Movies, "Everything")
            look("Movies")
            Hands.press(KEYCODE_DPAD_DOWN)
            look("Movies, a movie")
            page(Page.Wall("films"), "Movies")
            look("All movies")
            page(Page.Events, "Events")
            look("Events")
            page(Page.Title(onTv.key), "On TV")
            Hands.walk(KEYCODE_DPAD_DOWN, onTv.title)
            look("A title, on TV")
            Hands.shot("neat-on-tv-${size.id}")
            page(Page.Search(titles = true), "Search")
            look("Search")

            Evening.begin(Evening.channels[0]) // anew: with it on already, INFO could come before the picture page had the keys
            // The banner of the change may still stand, and then the button would take it away.
            Evening.alone()
            Hands.press(KEYCODE_INFO)
            Hands.until("the banner") { tv.watch.over.shows == tallylamp.core.watch.Shows.BANNER }
            look("Banner")
            Evening.alone()
        }
        assertTrue("words are cut:\n${found.joinToString("\n")}", found.isEmpty())
    }

    // ---- words over the picture ----

    /** Looked at with every frame that is drawn: where the words end and where the banner begins. */
    @Test
    fun c_wordsStayClearOfTheBannerWhileItComesStandsAndGoes() {
        val c = Evening.channels[0]
        Evening.begin(c)
        val crossed = mutableListOf<String>()
        var frames = 0
        var stage = ""
        fun sample() {
            val activity = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).firstOrNull() ?: return
            val words = (tv.player.glass?.frame ?: return).getChildAt(2)
            val at = IntArray(2).also(words::getLocationInWindow)
            val banner = nodes(merged = false).firstOrNull { it.config.getOrNull(SemanticsProperties.TestTag) == "banner" }?.takeIf { it.size.height > 0 } ?: return
            val top = banner.layoutInfo.coordinates.localToWindow(Offset.Zero).y
            val density = activity.resources.displayMetrics.density
            // The ramp begins as a shade nobody has to keep clear of; a card has its glass 14 dp inside what holds it.
            val soft = (if (tv.settings.now[All.Banner.look] == tallylamp.core.settings.BannerLook.CARD) 14 else 28) * density
            frames++
            val low = top + banner.size.height / 2 > activity.resources.displayMetrics.heightPixels / 2
            val over = if (low) at[1] + words.height - (top + soft) else (top + banner.size.height - soft) - at[1]
            val frame = tv.player.glass!!.frame
            if (over > 2) crossed += "$stage: ${over.toInt()} px, words ${at[1]}..${at[1] + words.height}, banner ${top.toInt()}..${top.toInt() + banner.size.height}, room ${frame.over}/${frame.under}, ${tv.watch.over.shows}"
        }
        lateinit var root: View
        // Looked at once the frame is drawn: before that the banner of this frame is not laid out yet, while the words may be.
        val listens = ViewTreeObserver.OnPreDrawListener { root.post { sample() }; true }
        root = Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window.decorView }
        Hands.onMain { root.viewTreeObserver.addOnPreDrawListener(listens) }
        try {
            val looks = listOf(
                Settings(),
                Settings().with(All.Look.text, Size.LARGE),
                Settings().with(All.Banner.look, tallylamp.core.settings.BannerLook.CARD),
                Settings().with(All.Banner.edge, tallylamp.core.settings.Edge.TOP),
            )
            for ((i, s) in looks.withIndex()) {
                Hands.onMain { tv.settings.change { s } }
                Evening.alone()
                Thread.sleep(600)
                stage = "$i the banner comes"
                Hands.press(KEYCODE_INFO)
                Thread.sleep(700)
                stage = "$i it goes"
                Hands.press(KEYCODE_INFO)
                Thread.sleep(700)
                stage = "$i it comes again"
                Hands.press(KEYCODE_INFO)
                Thread.sleep(500)
                stage = "$i the bar opens over it"
                Hands.hold(KEYCODE_DPAD_CENTER)
                Thread.sleep(900)
                stage = "$i the bar goes"
                Hands.press(KEYCODE_BACK)
                Thread.sleep(800)
            }
        } finally {
            Hands.onMain { root.viewTreeObserver.removeOnPreDrawListener(listens) }
        }
        assertTrue("$frames frames were seen", frames > 40)
        assertEquals("frames in which words lay over the banner", "", crossed.groupBy { it.substringBefore(':') }.map { (k, v) -> "$k (${v.size} frames, ${v.first().substringAfter(": ")})" }.joinToString("\n"))
    }

    /** With captions on and the fade slowed down, a picture of the banner while it goes. */
    @Test
    fun c_captionsWhileTheBannerFades() {
        val c = ask { phone.search("BEACON ONE") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && "BEACON ONE" in it.title.uppercase() } }
        Hands.onMain { hub.prefer { it.copy(subtitleSize = 150) }; tv.settings.choose(All.Picture.captions, true) }
        Evening.begin(c)
        try {
            Hands.until("a line stands", 30_000) { tv.player.glass!!.frame.saying.isNotEmpty() }
            Evening.alone()
            Hands.press(KEYCODE_INFO)
            Thread.sleep(900)
            Hands.shot("neat-banner-stands")
            animations(20f)
            Hands.press(KEYCODE_INFO)
            Thread.sleep(900)
            Hands.keep("neat-banner-goes", Hands.now())
            animations(1f)
        } finally {
            Hands.onMain { hub.prefer { it.copy(subtitleSize = 100) } }
        }
    }

    // ---- sheets with nothing to show ----

    private fun sheetHasAWayOn(name: String, opens: () -> Unit, want: String = "Try again") {
        Hands.onMain { tv.sheets.clear() }
        Hands.onMain(opens)
        val end = System.currentTimeMillis() + 20_000
        while (want !in Hands.ringOn && System.currentTimeMillis() < end) Thread.sleep(200)
        Hands.shot("neat-sheet-$name")
        if (want !in Hands.ringOn) cut += "$name: the ring is on \"${Hands.ringOn}\""
    }

    @Test
    fun d_aSheetThatCannotSayHasAWayOn() {
        val c = Evening.channels[0]
        val row = tallylamp.core.guide.ChannelRow(c.key, c.title, c.number, c.logo, c.plate, c.hue)
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, hub) }
        val group = tallylamp.core.wire.Scope("fav", "Favorites", "personal", 1)
        Evening.watch(c)
        Evening.alone()
        net(on = false)
        Thread.sleep(3000)
        sheetHasAWayOn("devices", { Hands.onMain { tv.watch.sheet(tallylamp.tv.watch.WatchSheet.SCREENS) } })
        sheetHasAWayOn("episodes", { Hands.onMain { tv.watch.sheet(tallylamp.tv.watch.WatchSheet.EPISODES) } })
        sheetHasAWayOn("feeds", { at.sheet("versions") { tallylamp.tv.guide.VersionsSheet(at, row) } })
        sheetHasAWayOn("rename", { at.sheet("name") { tallylamp.tv.change.RenameSheet(at, row) } })
        sheetHasAWayOn("number", { at.sheet("number") { tallylamp.tv.change.NumberSheet(at, row) } })
        sheetHasAWayOn("logo", { at.sheet("logo") { tallylamp.tv.change.LogoSheet(at, row) } })
        sheetHasAWayOn("shift", { at.sheet("shift") { tallylamp.tv.change.ShiftSheet(at, row) } })
        sheetHasAWayOn("shift-group", { at.sheet("shift") { tallylamp.tv.change.ShiftGroupSheet(at, group) } })
        sheetHasAWayOn("programs", { at.sheet("programs") { tallylamp.tv.guide.ProgramsSheet(at, row) } })
        assertTrue("sheets with no way on:\n${cut.joinToString("\n")}", cut.isEmpty())
        // Back again, the same button brings what was missing.
        sheetHasAWayOn("feeds", { at.sheet("versions") { tallylamp.tv.guide.VersionsSheet(at, row) } })
        net(on = true)
        val end = System.currentTimeMillis() + 60_000
        // While it asks again, the way out has the ring ("Close"): that is not yet the answer.
        while (Hands.ringOn.let { it.isEmpty() || "Try again" in it || "Close" in it } && System.currentTimeMillis() < end) {
            Thread.sleep(3000)
            if ("Try again" in Hands.ringOn) Hands.press(KEYCODE_DPAD_CENTER) // the box takes a while to be back in the network
        }
        assertTrue("the feeds are here: ${Hands.ringOn}", Hands.ringOn.isNotEmpty() && "Try again" !in Hands.ringOn && "Close" !in Hands.ringOn)
    }

    @Test
    fun d2_aPageThatCouldNotReadOffersAnotherTry() {
        val c = Evening.channels[0]
        val row = tallylamp.core.guide.ChannelRow(c.key, c.title, c.number, c.logo, c.plate, c.hue)
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, hub) }
        // A program nobody has asked about yet, so that nothing of it is here when the network is gone.
        val start = System.currentTimeMillis() / 1000 + 40 * 3600
        val program = tallylamp.core.guide.Program(start, start + 1800, "Nobody Knows Yet")
        Hands.onMain { tv.sheets.clear() }
        net(on = false)
        Thread.sleep(3000)
        try {
            sheetHasAWayOn("program", { at.sheet("about") { tallylamp.tv.guide.ProgramSheet(at, row, program) } }, want = "")
            Hands.sees("Try again", 30_000)
            Hands.shot("neat-sheet-program")
            Hands.onMain { tv.sheets.clear(); tv.sheets.show("rule") { tallylamp.tv.recordings.RuleSheet(0, tallylamp.core.wire.SeriesRule(c.key, "Quiz"), c) } }
            Hands.sees("Try again", 30_000)
            Hands.shot("neat-sheet-rule")
            Hands.onMain { tv.sheets.clear(); tv.only(tallylamp.core.pages.Page.Settings(tallylamp.core.settings.Group.ABOUT.name)) }
            Hands.sees("Server version unavailable", 30_000)
            Hands.shot("neat-page-about")
            Hands.onMain { tv.only(tallylamp.core.pages.Page.Settings(tallylamp.core.settings.Group.HOUSE.name)) }
            Hands.sees("Online services unavailable", 40_000)
            Hands.shot("neat-page-household")
        } finally {
            Hands.onMain { tv.sheets.clear(); tv.only(tallylamp.core.pages.Page.Home) }
            net(on = true)
        }
    }

    // ---- the PIN ----

    private fun types(pin: String) {
        for (d in pin) Hands.press(KEYCODE_0 + (d - '0'))
        Hands.press(KEYCODE_DPAD_CENTER)
    }

    /** The PIN's time is over, as the house sees it, and the app has not heard of that. */
    private fun runsOut() = runBlocking { assertTrue(hub.client.lockAgain(settings = true) is Good) }

    private fun asksForThePin(what: String) {
        Hands.sees("This needs a PIN")
        Hands.shot("neat-pin-$what")
        types("2468")
        Hands.until("the pad is gone", 30_000) { tv.locks.asks == null }
        Thread.sleep(1200)
    }

    private fun locks(settings: Boolean) {
        val id = Hands.onMain { hub.boot.value!!.screen!!.id }
        ask { phone.past { phone.saveLocks(id, LockRules(-1, false, settings)) } }
    }

    private fun pin(pin: String) {
        val p = ask { phone.boot() }.profiles.first { it.name == "Sam" }
        ask { phone.savePerson(p.id, ProfileRequest(p.name, p.kind, p.color, pin, p.sees)) }
    }

    @Test
    fun e_whereverTheHouseWantsThePinThePadComes() {
        pin("2468")
        phone.door = tallylamp.core.house.Doorkeeper { runBlocking { phone.unlock("2468", "settings") } is Good }
        val group = ask { phone.addGroup("Neat Group", listOf(Evening.channels[0].key, Evening.channels[1].key)) }
        try {
            locks(settings = true)
            Hands.until("the TV knows") { hub.boot.value?.locks?.settings == true }
            Hands.onMain { tv.open(Page.Settings(Group.HOUSE.name)) }
            Hands.sees("Settings are locked", 20_000)
            types("2468")
            Hands.sees("Provider connection")

            // Household: what could not be had says that it is locked, and OK brings the pad and then the thing.
            fun settings(g: Group, sees: String) {
                Hands.onMain { tv.sheets.clear(); tv.only(Page.Home) }
                Thread.sleep(500)
                runsOut()
                Hands.onMain { tv.open(Page.Settings(g.name)) }
                Hands.sees(sees)
                Thread.sleep(1500)
                Hands.press(KEYCODE_DPAD_RIGHT)
            }
            Hands.until("the house has answered", 20_000) { "Connections" in Hands.words }
            runsOut()
            Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
            asksForThePin("activity")
            Hands.sees("The last 30 days")
            Thread.sleep(1500)
            assertFalse("the log is here: ${Hands.words}", "Enter an adult PIN" in Hands.words)
            Hands.press(KEYCODE_BACK)

            settings(Group.HOUSE, "Provider connection")
            Hands.walkTo("Program guides")
            Hands.shot("neat-pin-guides-locked")
            Hands.press(KEYCODE_DPAD_CENTER)
            asksForThePin("guides")
            Hands.sees("Provider guide")

            settings(Group.RECORDINGS, "Set a custom reminder")
            Hands.walkTo("Recording defaults")
            Hands.shot("neat-pin-recording-defaults-locked")
            Hands.press(KEYCODE_DPAD_CENTER)
            asksForThePin("recording-defaults")
            Hands.sees("Start early")

            // This TV: the settings of another one.
            settings(Group.THIS_TV, "Device name")
            Hands.walkTo("Copy settings")
            runsOut()
            Hands.press(KEYCODE_DPAD_CENTER)
            asksForThePin("copy")
            Thread.sleep(1500)
            assertFalse("the list is here: ${Hands.words}", "Enter an adult PIN" in Hands.words)
            Hands.press(KEYCODE_BACK)

            // A group that is deleted after the PIN's time comes back whole.
            runsOut()
            val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, hub) }
            Hands.onMain { at.sheet("menu") { tallylamp.tv.guide.GroupMenu(at, tallylamp.core.wire.Scope(group.id, group.name, "house", 2)) } }
            Hands.walkTo("Delete this group")
            Hands.press(KEYCODE_DPAD_CENTER)
            asksForThePin("group")
            Hands.sees("Deleted ${group.name}")
            Hands.press(KEYCODE_DPAD_DOWN, KEYCODE_DPAD_CENTER)
            Hands.eventually("it is back with its channels", 20_000) { ask { phone.past { phone.groups() } }.groups.firstOrNull { it.name == group.name }?.count == 2 }
        } finally {
            locks(settings = false)
            for (g in ask { phone.past { phone.groups() } }.groups.filter { it.name == "Neat Group" }) ask { phone.removeGroup(g.id) }
            phone.door = null
            pin("")
        }
    }

    // ---- what is said ----

    @Test
    fun f_aVersionSaysEachThingOnce() {
        val film = ask { phone.search("Honest Reef: Both Sides") }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "film" } }
        page(Page.Title(film.key), film.title)
        Hands.until("its versions", 40_000) { "versions" in Hands.words }
        Hands.walk(KEYCODE_DPAD_RIGHT, "${ask { phone.title(film.key) }.copies.size} versions")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("remembers it for this title")
        Thread.sleep(800)
        Hands.shot("neat-versions")
        val rows = texts().map { it.says }.filter { ". " in it }
        assertTrue("rows to read", rows.isNotEmpty())
        val wrong = rows.filter { row ->
            val low = row.lowercase()
            Regex("""\. [a-z]""").containsMatchIn(row) || low.split("saved on").size > 2 || Regex("""labeled \w+""").findAll(low).map { it.value }.toList().let { it.size != it.distinct().size }
        }
        assertEquals(emptyList<String>(), wrong)
    }

    @Test
    fun g_onlyWhatCanBeTakenOffIsChosenOnTheWatchlist() {
        // One without catch-up: where a few seconds are missing, the house would wait with them until nobody watches.
        val once = ask { phone.guide("mine", limit = 100) }.channels.filter { it.catchup == 0 }.map { it.key }
        val c = Evening.channels.first { it.key in once }
        for (r in ask { phone.recordings() }) ask { phone.removeRecording(r.id) }
        for (x in ask { phone.library() }.watchlist) ask { phone.watchlist(x.key, false) }
        for (x in ask { phone.library() }.favorites) ask { phone.favorite(x.key, false) }
        Evening.watch(c)
        val now = System.currentTimeMillis() / 1000
        // A short one that runs to its end by itself.
        val made = ask { phone.record(RecordWrite(c.key, now, now + 40, "Kept For Good", padStart = 0, padStop = 0, fromReel = true)) }
        var state = ""
        val end = System.currentTimeMillis() + 60_000
        while (state !in setOf("done", "partial") && System.currentTimeMillis() < end + 60_000) {
            Thread.sleep(500)
            state = ask { phone.recordings() }.firstOrNull { it.id == made.id }?.let { "${it.state}" } ?: "gone"
        }
        assertTrue("it is here: $state", state in setOf("done", "partial"))
        ask { phone.keepRecording(made.id, true) }
        val film = ask { phone.browse("films") }.cards.first()
        ask { phone.watchlist(film.key, true) }
        page(Page.MyList, "Protected recordings")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Select multiple")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Select all")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP)
        Hands.walk(KEYCODE_DPAD_RIGHT, "Select all")
        Hands.press(KEYCODE_DPAD_CENTER)
        Thread.sleep(600)
        Hands.shot("neat-watchlist-all-selected")
        assertTrue("one movie can be taken off: ${Hands.words}", "Remove 1" in Hands.words && "Remove 2" !in Hands.words)
        Hands.press(KEYCODE_BACK)
        Thread.sleep(700)
        assertEquals("Back leaves the choosing and not the page", Page.MyList, Hands.onMain { tv.pages.top })
        Hands.sees("Select multiple")
        ask { phone.watchlist(film.key, false) }
        ask { phone.removeRecording(made.id) }
    }

    @Test
    fun h_whatIsFilteredAwayIsNotCalledNothing() {
        val shows = ask { phone.browse("shows", limit = 200) }.cards
        try {
            ask { phone.forgetAllHistory() }
            Hands.onMain { hub.prefer { it.copy(historyPlayable = true) } }
            Evening.watch(Evening.channels[0]) // the small picture stands at the head of the page
            page(Page.History(), "History")
            Thread.sleep(1500)
            Hands.shot("neat-empty-history-filtered")
            val clear = checkNotNull(Hands.where("Clear"))
            assertTrue("the last button is whole: $clear", clear.width() >= clear.height())
            assertFalse("a filter is on: ${Hands.words}", "Nothing watched yet" in Hands.words)
            Hands.sees("Nothing matches")
            Hands.walkTo("Show everything")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.sees("Nothing watched yet")
            assertFalse("the filter is off", Hands.onMain { hub.boot.value?.prefs?.historyPlayable == true })

            for (s in shows) ask { phone.judge(s.key, "less") }
            Hands.onMain { hub.stale() }
            page(Page.Shows, "Everything")
            Thread.sleep(2500)
            Hands.shot("neat-empty-shows-all-passed-over")
            val total = ask { phone.browse("shows", limit = 1) }.total
            if (total > 0) assertFalse("there are $total shows: ${Hands.words}", "Your provider has nothing" in Hands.words)
        } finally {
            for (s in shows) ask { phone.judge(s.key, null) }
            Hands.onMain { hub.prefer { it.copy(historyPlayable = false) } }
        }
    }

    // ---- the program guides ----

    private fun addsGuide() {
        val house = InstrumentationRegistry.getArguments().getString("house")!!
        val port = house.substringAfterLast(':').toInt()
        val body = """{"address":"http://127.0.0.1:${port + 1}/another/guide.xml","name":"Meridian"}"""
        val request = okhttp3.Request.Builder().url("$house/api/guides").header("Origin", house).post(body.toRequestBody("application/json".toMediaType())).build()
        phone.http.newCall(request).execute().use { check(it.isSuccessful) { "${it.code}: ${it.body.string()}" } }
        Hands.eventually("it is read", 90_000) { ask { phone.guides() }.sources.singleOrNull()?.let { !it.busy && it.fetched > 0 } == true }
    }

    @Test
    fun i_theCodeForAGuideIsReachedAndARemovedGuideCanBeKept() {
        for (g in ask { phone.guides() }.sources) ask { phone.removeGuide(g.id) }
        addsGuide()
        val id = ask { phone.guides() }.sources.single().id
        ask { phone.saveGuide(id, tallylamp.core.wire.GuideRequest(on = false)) }
        Hands.eventually("nobody follows it") { ask { phone.guides() }.sources.single().let { it.channels == 0 && !it.busy } }
        Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE) } }
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, hub) }
        Hands.onMain { at.sheet("guides") { tallylamp.tv.guide.GuidesSheet(at) } }
        Hands.sees("Meridian")
        for (i in 0 until 8) Hands.press(KEYCODE_DPAD_DOWN)
        Thread.sleep(700)
        Hands.shot("neat-guides-at-the-foot")
        assertTrue("the last line leads to the code: ${Hands.ringOn}", "Add a program guide" in Hands.ringOn)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Scan with a phone")
        Thread.sleep(500)
        Hands.shot("neat-guides-code")
        val code = Hands.onMain { nodes(merged = false).last { n -> n.config.getOrNull(SemanticsProperties.ContentDescription).orEmpty().any { it.startsWith("Code for a phone") } }.let { n -> n.layoutInfo.coordinates.localToWindow(Offset.Zero).y to n.size.height } }
        assertTrue("the whole code is on the screen: $code", code.first >= 0 && code.first + code.second <= runner.targetContext.resources.displayMetrics.heightPixels)
        Hands.press(KEYCODE_BACK)

        // Removing one asks first, and the ring is on the way out.
        Hands.walk(KEYCODE_DPAD_UP, "Remove unused guides")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("Remove Meridian?")
        Hands.shot("neat-guides-sure")
        Hands.focusOn("Cancel")
        Hands.press(KEYCODE_DPAD_CENTER)
        Thread.sleep(1000)
        assertEquals("it is still there", 1, ask { phone.guides() }.sources.size)
        Hands.walk(KEYCODE_DPAD_UP, "Remove unused guides")
        Hands.press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.eventually("gone") { ask { phone.guides() }.sources.isEmpty() }
    }

    @Test
    fun j_theWordsSayWhatIsSo() {
        val missing = mutableListOf<String>()
        fun says(what: String, ms: Long = 8000) {
            runCatching { Hands.sees(what, ms) }.onFailure { missing += what }
        }
        try {
            Hands.onMain { hub.prefer { it.copy(clock24 = true) } }
            page(Page.Settings(Group.RECORDINGS.name), "Start early")
            Hands.press(KEYCODE_DPAD_RIGHT)
            Hands.walkTo(tallylamp.tv.settings.END_LATE)
            // The late evening is the household's, said as this TV's clock has it, which here is another zone.
            val late = { household: Int -> Hands.onMain { tv.keeping.let { k -> k.says.oclock(tallylamp.core.keep.RuleClock.here(tallylamp.core.keep.Wall(household, emptySet()), k.home, k.says.zone, System.currentTimeMillis() / 1000).at) } } }
            says("${late(22 * 60)} until just before ${late(5 * 60)}")

            page(Page.Settings(Group.PEOPLE.name), "Sam")
            Hands.press(KEYCODE_DPAD_RIGHT)
            Hands.walkTo("Sam")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.walkTo("Color")
            Hands.press(KEYCODE_DPAD_CENTER)
            says("Sam's color")

            val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, hub) }
            page(Page.Home, "Home")
            Hands.onMain { tv.settings.choose(All.Channels.order, tallylamp.core.settings.Order.WATCHED, "mine"); at.sheet("sort") { tallylamp.tv.guide.SortSheet(at, tallylamp.core.wire.Scope("mine", "My channels", "lineup", 1)) } }
            says("Reset channel watch time")
            says("Viewing history stays")
            Hands.onMain { tv.sheets.clear(); tv.keeping.ownTime() }
            Hands.sees("Duration")
            Hands.walkTo("Duration")
            Hands.press(KEYCODE_DPAD_CENTER)
            says("minutes")
            val words = texts().map { it.says }
            if ("h" in words || "min" in words) missing += "the wheel says h and min"
            Hands.shot("neat-words-duration")
            Hands.onMain { tv.sheets.clear() }

            Hands.onMain { tv.settings.choose(All.About.keys, true) }
            page(Page.Home, "Home")
            Hands.press(KEYCODE_F12)
            says("Handled by Android")
            Hands.onMain { tv.settings.choose(All.About.keys, false) }

            // A movie ends when it ends: there the timer says so in words. A channel's program ends at an hour, and it counts down to that.
            val film = ask { phone.browse("films", mapOf("sort" to "title")) }.cards.first { "4K" !in it.badges }
            Hands.onMain { tv.watch(tallylamp.core.wire.Target(film.key, at = 0.0)) }
            Evening.plays("a movie", film.key)
            Hands.onMain { tv.watch.sleepsWithThis() }
            Evening.alone()
            Hands.hold(KEYCODE_DPAD_CENTER)
            Hands.until("the buttons") { tv.watch.over.shows == tallylamp.core.watch.Shows.BAR }
            val to = Hands.onMain { tv.watch.buttons(Evening.state).indexOfFirst { it.id == "sleep" } }
            for (n in 0..30) {
                if (Hands.onMain { tv.watch.over.at() } == to) break
                Hands.press(KEYCODE_DPAD_RIGHT)
                Thread.sleep(300)
            }
            says("Sleep timer: At the end of this movie", 4000)
            Hands.shot("neat-words-sleep")
            Hands.onMain { tv.watch.sleeps(tallylamp.core.watch.SleepAt.Never) }
        } finally {
            Hands.onMain { hub.prefer { it.copy(clock24 = false) }; tv.sheets.clear() }
        }
        assertEquals("not said", emptyList<String>(), missing)
    }
}
