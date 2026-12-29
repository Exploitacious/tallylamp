package tallylamp.tv

import android.graphics.Bitmap
import android.graphics.Rect
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.SurfaceHolder
import android.view.SurfaceView
import android.view.ViewGroup
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runners.MethodSorters
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.titleKey
import tallylamp.core.house.Answer
import tallylamp.core.house.Good
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.Press
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.settings.All
import tallylamp.core.settings.SeeThrough
import tallylamp.core.settings.Size
import tallylamp.core.watch.SleepAt
import tallylamp.core.wire.Card
import tallylamp.tv.box.BoxClock
import tallylamp.tv.kit.Answer as Choice
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.PinPad
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.Tones
import tallylamp.tv.pictures.PicturesOnTvTest
import tallylamp.tv.watch.WatchSheet

/**
 * What a person sees of the light that says where OK leads, of words over a white picture, of sentences and captions, and of what lies over what. Pictures are taken at the decisive moment, at the
 * normal and at Large text.
 */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class LookOnTvTest {
    private val tv = Evening.tv
    private val frame get() = tv.player.glass!!.frame

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneStops()
    }

    private fun <T> phone(ask: suspend () -> Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; else -> error("$a") } }
    private fun channel(name: String): Card = phone { Evening.phone.search(name) }.let { r -> (listOfNotNull(r.top) + r.groups.flatMap { it.cards }).first { it.kind == "channel" && name in it.title.uppercase() } }

    private val sizes = listOf(Size.NORMAL to "", Size.LARGE to "-large")
    private fun words(size: Size) = Hands.onMain { tv.settings.choose(All.Look.text, size) }

    // ---- what the screen shows ----

    private fun light(argb: Int): Double {
        fun part(v: Int) = (v / 255.0).let { if (it <= 0.04045) it / 12.92 else Math.pow((it + 0.055) / 1.055, 2.4) }
        return 0.2126 * part(argb shr 16 and 255) + 0.7152 * part(argb shr 8 and 255) + 0.0722 * part(argb and 255)
    }
    private fun contrast(a: Double, b: Double) = (maxOf(a, b) + 0.05) / (minOf(a, b) + 0.05)

    /** The color that most of a part of the screen has: behind words, the background. */
    private fun most(shot: Bitmap, at: Rect): Int {
        val soft = shot.copy(Bitmap.Config.ARGB_8888, false)
        val seen = HashMap<Int, Int>()
        for (y in at.top.coerceAtLeast(0) until at.bottom.coerceAtMost(soft.height)) for (x in at.left.coerceAtLeast(0) until at.right.coerceAtMost(soft.width)) seen.merge(soft.getPixel(x, y) and 0xF8F8F8, 1, Int::plus)
        return seen.maxBy { it.value }.key
    }

    /** The fill of the button that says [name]: a little left of its words, inside it. */
    private fun fill(shot: Bitmap, name: String): Double {
        val at = checkNotNull(Hands.places(name).firstOrNull()) { "no $name in ${Hands.words}" }
        return light(shot.getPixel(at.left - 6, at.centerY()))
    }

    private fun lit(shot: Bitmap, name: String) = assertTrue("$name is light: ${fill(shot, name)}", fill(shot, name) > 0.6)
    private fun unlit(shot: Bitmap, name: String) = assertTrue("$name is not light: ${fill(shot, name)}", fill(shot, name) < 0.15)

    // ---- the light is where the ring is ----

    @Test
    fun a_theLightIsWhatOkPressesNow() {
        Hands.onMain { tv.open(Page.Home) }
        Hands.sees("Home")
        for ((size, big) in sizes) {
            words(size)
            Hands.onMain { tv.sheets.show("q") { QuestionSheet("Stop recording Night Ferry?", "What has been recorded is kept.", listOf(Choice("Keep recording", primary = true) {}, Choice("Stop and keep") {})) } }
            Hands.focusOn("Keep recording")
            Hands.picture("look-question-begins$big").let { lit(it, "Keep recording"); unlit(it, "Stop and keep") }
            Hands.press(KEYCODE_DPAD_RIGHT)
            Hands.focusOn("Stop and keep")
            Hands.picture("look-question-moved$big").let { unlit(it, "Keep recording"); lit(it, "Stop and keep") }
            Hands.onMain { tv.sheets.clear() }
        }

        // A PIN pad: four digits in by the arrows, and the check mark waits dark until the ring is on it.
        Hands.onMain { tv.sheets.show("pin") { SideSheet("PIN") { PinPad("Enter the PIN", {}) } } }
        Hands.focusOn("1")
        repeat(4) { Hands.press(KEYCODE_DPAD_CENTER) }
        Hands.sees("4 digits")
        Hands.picture("look-pin").let { shot ->
            val done = checkNotNull(Hands.where("Done")) { "no check mark" }
            assertTrue("the check mark waits dark: ${light(shot.getPixel(done.left + 6, done.centerY()))}", light(shot.getPixel(done.left + 6, done.centerY())) < 0.15)
        }
        Hands.onMain { tv.sheets.clear() }

        // The pad of a channel's number: with a number that could be saved, the light is still where the ring is.
        val c = Evening.channels.first()
        val at = Hands.onMain { tallylamp.tv.guide.OnPage(tv, Evening.hub) }
        Hands.onMain { at.sheet("number") { tallylamp.tv.change.NumberSheet(at, tallylamp.core.guide.ChannelRow(c.key, c.title, c.number, c.logo, c.plate, c.hue)) } }
        Hands.focusOn("1")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("a number stands there") { "or use the pad" !in Hands.words }
        Hands.picture("look-number-pad").let { shot ->
            // A key is the lowest thing of its name: the number that is typed stands above the pad.
            fun key(name: String) = Hands.places(name).maxByOrNull { it.top }.let { checkNotNull(it) { "no $name" } }.let { light(shot.getPixel(it.left + 6, it.centerY())) }
            assertTrue("the ringed digit is light: ${key("1")}", key("1") > 0.6)
            assertTrue("the check mark waits dark: ${key("Save")}", key("Save") < 0.15)
        }
        Hands.onMain { tv.sheets.clear() }

        // A filter that is on has its check, and not the light.
        Hands.onMain { tv.open(Page.Wall("films", Filters().turned(Narrow.UNSEEN))) }
        Hands.until("the wall") { tv.pages.top is Page.Wall }
        Hands.sees("Unwatched")
        Hands.until("the ring is on a movie") { Hands.ringOn.isNotEmpty() && "Unwatched" !in Hands.ringOn }
        unlit(Hands.picture("look-filter-on"), "Unwatched")
    }

    @Test
    fun b_whatIsOnInTheBarIsMarkedAndNotLit() {
        Evening.watch(Evening.channels.first())
        Evening.button("private")
        Hands.sees("Watching privately")
        Hands.focusOn("Stop watching privately")
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("the ring has gone on") { !Hands.focused.contains("privately") }
        val shot = Hands.picture("look-private-on")
        val at = checkNotNull(Hands.heard("Stop watching privately")) { "no such button in ${Hands.words}" }
        val dot = light(shot.getPixel(at.left + at.width() / 6, at.centerY()))
        assertTrue("the button that is on is not lit: $dot", dot < 0.15)
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_CENTER)
        Hands.sees("Private watching is off")
    }

    // ---- words over a white picture ----

    private var snow: SurfaceView? = null

    /** The picture is white from now on, whatever the player draws: a surface of its own that lies over the video's, under everything else as a video does. */
    private fun white(on: Boolean) {
        val drawn = CountDownLatch(if (on) 1 else 0)
        Hands.onMain {
            snow?.let { (it.parent as ViewGroup).removeView(it) }
            snow = null
            if (!on) return@onMain
            val activity = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first()
            val it = SurfaceView(activity)
            it.setZOrderMediaOverlay(true)
            it.holder.addCallback(object : SurfaceHolder.Callback {
                override fun surfaceCreated(holder: SurfaceHolder) {
                    val canvas = holder.lockCanvas()
                    canvas.drawColor(android.graphics.Color.WHITE)
                    holder.unlockCanvasAndPost(canvas)
                    drawn.countDown()
                }
                override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) = Unit
                override fun surfaceDestroyed(holder: SurfaceHolder) = Unit
            })
            (activity.window.decorView as ViewGroup).addView(it, 0, ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
            snow = it
        }
        assertTrue("the white picture", drawn.await(10, TimeUnit.SECONDS))
    }

    /** Opens the list over the picture on all of the channels, whichever group an earlier class has left it on: its rows are read at the places they are drawn to. */
    private fun myChannels(): tallylamp.tv.guide.GuideDesk {
        Hands.press(KEYCODE_DPAD_LEFT)
        Hands.until("the list") { tallylamp.tv.guide.GuideDesk.now?.grid?.channel != null }
        val desk = tallylamp.tv.guide.GuideDesk.now!!
        Hands.onMain { desk.choose(desk.groups.first { it.id == "mine" }) }
        Hands.until("my channels") { desk.group.id == "mine" && desk.grid.channel != null && desk.grid.listings.total > 8 }
        return desk
    }

    private val tones get() = Tones.of(over = SeeThrough.MOST)

    /** Behind each of these words there is dark enough for them on the white picture. */
    private fun readable(shot: Bitmap, ink: Int, at: Rect, what: String) {
        val behind = most(shot, at)
        assertTrue("$what at $at: ${contrast(light(ink), light(behind))} on #%06x".format(behind), contrast(light(ink), light(behind)) >= 4.5)
    }

    /** The same for words that are drawn by hand, row under row from [top] on, but for the lit row, which is dark on light. */
    private fun rows(shot: Bitmap, left: Int, top: Int, step: Int, what: String) {
        val behind = (0..5).map { Rect(left, top + it * step, left + 90, top + it * step + 34) }.filter { light(most(shot, it)) < 0.5 }
        assertTrue("$what: rows to look at", behind.size >= 4)
        behind.forEach { readable(shot, tones.overInk2.toArgb(), it, what) }
    }

    private fun readable(shot: Bitmap, what: String) {
        val at = checkNotNull(Hands.places(what).firstOrNull()) { "no $what in ${Hands.words}" }
        readable(shot, tones.overInk2.toArgb(), at, what)
    }

    @Test
    fun c_wordsAreReadOnAWhitePicture() {
        val a = Evening.channels.first()
        Evening.watch(a)
        Hands.onMain {
            tv.settings.choose(All.Look.over, SeeThrough.MOST)
            tv.settings.choose(All.Banner.panel, 0) // the bar stays: a picture of it takes a while on a busy machine
            tv.settings.change { it.with(it.keys.with(Place.WATCHING, Key.GREEN, Press.SHORT, Action.GUIDE_OVER)!!) }
        }
        for ((size, big) in sizes) {
            words(size)
            Evening.alone()
            white(true)

            // The banner and the bar.
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("the bar") { tv.watch.over.shows == tallylamp.core.watch.Shows.BAR }
            Hands.picture("look-white-bar$big").let { readable(it, a.title) }

            // A sheet over the picture, with the lit row and the plain ones.
            Hands.onMain { tv.watch.sheet(WatchSheet.SLEEP) }
            Hands.sees("In 15 minutes")
            Hands.picture("look-white-sheet$big").let { readable(it, "In 15 minutes"); readable(it, "In 1 hour") }
            Evening.shut()

            // The list of the channels and the schedule of one, which are drawn by hand: their rows are read at the places they are drawn to.
            Evening.alone()
            myChannels()
            rows(Hands.picture("look-white-list$big"), 290, 136, 112, "the channels")
            Hands.press(KEYCODE_DPAD_RIGHT)
            Hands.until("its schedule") { tallylamp.tv.guide.GuideDesk.now?.on == tallylamp.tv.guide.On.PROGRAMS }
            val schedule = Hands.picture("look-white-schedule$big")
            rows(schedule, 810, 224, 94, "the times")
            rows(schedule, 970, 200, 94, "the programs")
            // The day that is shown has a light line under its name, on the dark that lies under all of them.
            val mark = (150..172).maxOf { y -> (800 until 1600).count { light(schedule.getPixel(it, y)) > 0.6 } }
            assertTrue("the mark of the day that is shown: $mark", mark in 60..250)
            Hands.onMain { tv.watch.closeList() }
            Hands.until("the list has gone") { tallylamp.tv.guide.GuideDesk.now == null }

            // A channel that the guide says nothing of has one sentence where its programs would be.
            Evening.alone()
            Hands.onMain { tv.settings.choose(All.Banner.listPrograms, true) }
            val desk = myChannels()
            fun read() = desk.programs.days.takeIf { desk.programs.of?.key == desk.grid.channel?.key }
            for (n in 0..30) {
                Hands.until("the programs of ${desk.grid.channel?.name}") { read() != null }
                if (read()!!.all.isEmpty()) break
                Hands.press(KEYCODE_DPAD_DOWN)
            }
            assertTrue("a channel without programs", read()!!.all.isEmpty())
            Hands.picture("look-white-nothing-listed$big").let { readable(it, tones.overInk2.toArgb(), Rect(818, 224, 1100, 252), "the sentence") }
            Hands.onMain {
                tv.watch.closeList()
                tv.settings.choose(All.Banner.listPrograms, false)
            }
            Hands.until("the list has gone") { tallylamp.tv.guide.GuideDesk.now == null }

            // The guide over the picture.
            Evening.alone()
            Hands.press(android.view.KeyEvent.KEYCODE_PROG_GREEN)
            Hands.until("the guide") { tallylamp.tv.guide.GuideDesk.now?.grid?.channel != null }
            Hands.picture("look-white-guide$big")
            Hands.press(KEYCODE_BACK)
            Hands.until("the guide has gone") { tallylamp.tv.guide.GuideDesk.now == null }

            // A number that is typed, the statistics and the clock in the corner.
            Evening.alone()
            Hands.onMain { tv.settings.choose(All.About.facts, true); tv.settings.choose(All.Banner.corner, true); tv.settings.choose(All.Banner.cornerGlass, SeeThrough.MOST); tv.settings.choose(All.Banner.cornerDate, true) }
            Hands.sees("Dropped frames")
            Hands.picture("look-white-facts$big").let { readable(it, "Dropped frames"); readable(it, "Buffered") }
            Hands.press(android.view.KeyEvent.KEYCODE_1)
            Hands.shot("look-white-number$big")
            Hands.until("the number is over") { Evening.state.typed == null }
            Hands.onMain { tv.settings.choose(All.About.facts, false); tv.settings.choose(All.Banner.corner, false) }
            white(false)
        }
        words(Size.NORMAL)
        Hands.onMain { tv.settings.choose(All.Look.over, SeeThrough.LITTLE) }
    }

    // ---- sentences and captions ----

    /** Where the captions may be drawn, on the screen. */
    private fun captions(): Rect = Hands.onMain {
        val words = (frame.getChildAt(2) as ViewGroup)
        val at = IntArray(2).also(words::getLocationOnScreen)
        Rect(at[0], at[1], at[0] + words.width, at[1] + words.height)
    }

    private fun apart(what: String) {
        Hands.until("\"$what\" keeps off the captions") { Hands.where(what)?.let { !Rect.intersects(it, captions()) } == true }
    }

    @Test
    fun d_aSentenceAndACardKeepOffTheCaptions() {
        val said = "The server is slow to answer just now, and what you asked for comes a little later than usual."
        Evening.watch(channel("BEACON ONE"))
        Hands.onMain { Evening.hub.prefer { it.copy(subtitleSize = 250) } }
        Hands.until("captions") { tallylamp.tv.watch.wordsOf(tv.player.state.value).any { !it.silent && it.lang == "eng" } }
        Hands.onMain { tv.watch.read(tallylamp.tv.watch.wordsOf(tv.player.state.value).first { !it.silent && it.lang == "eng" }) }
        Hands.until("a line stands", 30_000) { frame.saying.isNotEmpty() }
        for ((size, big) in sizes) {
            words(size)
            Evening.alone()
            Hands.until("the captions have the picture") { captions().height() > 900 }
            Hands.onMain { tv.notices.say(said) }
            apart(said)
            Hands.shot("look-captions-notice$big")
            // The bar is at the foot and the sentence at the head: the captions are between them.
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("the bar") { tv.watch.over.shows == tallylamp.core.watch.Shows.BAR }
            Hands.onMain { tv.notices.say(said) }
            apart(said)
            Hands.shot("look-captions-notice-and-bar$big")
            Evening.alone()

            // The card of the sleep timer's last minute, in its corner.
            Hands.onMain { tv.watch.sleeps(SleepAt.Time(BoxClock.now + 50_000, 1)) }
            Hands.sees("Sleep timer ending soon")
            apart("Sleep timer ending soon")
            Hands.shot("look-captions-sleep$big")
            Hands.onMain { tv.watch.sleeps(SleepAt.Never) }
        }

        // Subtitles that are pictures are made smaller, and keep off as well.
        words(Size.NORMAL)
        Evening.watch(channel("NORTH PIER"))
        Hands.until("subtitles as pictures") { tallylamp.tv.watch.wordsOf(tv.player.state.value).any { it.kind == tallylamp.player.Track.Kind.SUBTITLE_PICTURES } }
        Hands.onMain { tv.watch.read(tallylamp.tv.watch.wordsOf(tv.player.state.value).first { it.kind == tallylamp.player.Track.Kind.SUBTITLE_PICTURES }) }
        Thread.sleep(3000)
        Evening.alone()
        Hands.onMain { tv.notices.say(said) }
        apart(said)
        Hands.shot("look-captions-pictures")
        Hands.onMain { Evening.hub.prefer { it.copy(subtitleSize = 100) }; tv.watch.read(null) }
    }

    @Test
    fun e_whatTheScreenSaysIsNotSaidAgain() {
        val film = phone { Evening.phone.browse("films", mapOf("sort" to "title")) }.cards.first()
        phone { Evening.phone.watchlist(film.key, false) }
        Hands.onMain { tv.open(Page.Title(film.key)) }
        Hands.sees("Watchlist")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Watchlist")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.eventually("it is on the list") { phone { Evening.phone.library() }.watchlist.any { it.titleKey == film.key || it.key == film.key } }
        Thread.sleep(500)
        assertFalse("the button's check says it", "to your watchlist" in Hands.words)
        Hands.picture("look-watchlist-button")
        phone { Evening.phone.watchlist(film.key, false) }

        Hands.onMain { tv.open(Page.Settings("THIS_TV")) }
        Hands.sees("Give this device priority")
        Hands.walk(KEYCODE_DPAD_RIGHT, "Device name")
        Hands.walkTo("Give this device priority")
        val was = Hands.onMain { Evening.hub.boot.value!!.screen!!.first }
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("turned") { Evening.hub.boot.value!!.screen!!.first != was }
        Thread.sleep(500)
        assertEquals("the switch says it", null, tv.notices.now)
        Hands.picture("look-priority-switch")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("turned back") { Evening.hub.boot.value!!.screen!!.first == was }
    }

    // ---- what lies over what ----

    /** The brightness of a spot of the page at the foot of the screen, at the right, where no page has anything. */
    private fun page(shot: Bitmap) = light(shot.getPixel(shot.width - 3, shot.height - 3))

    @Test
    fun f_theMenuDimsEveryPageTheSame() {
        val dimmed = ArrayList<Double>()
        for ((page, name) in listOf(Page.Home to "Home", Page.Guide to "Guide")) {
            Hands.onMain { tv.open(page) }
            Hands.sees(name)
            Thread.sleep(600)
            val closed = page(Hands.shot("look-menu-shut-$name"))
            repeat(8) { if (Hands.focused.trim() != name) Hands.press(KEYCODE_DPAD_LEFT) }
            Hands.focusOn(name)
            val open = page(Hands.picture("look-menu-open-$name"))
            assertTrue("$name is dimmed: $closed to $open", open < closed * 0.75)
            dimmed += open
            Hands.press(KEYCODE_DPAD_RIGHT)
        }
        assertEquals("the same on both", dimmed[0], dimmed[1], 0.001)
    }

    @Test
    fun g_theCornerPictureIsNotReadThroughASheet() {
        Hands.onMain {
            tv.pictures.strict = false // no emulator has a chip for this
            tv.pictures.closes()
        }
        val film = PicturesOnTvTest.films[0] // saved on the server, so that it takes no stream
        Evening.watch(Evening.channels.first())
        Hands.until("the house has said what can stand beside") { tv.pictures.can(film) != null }
        Hands.onMain { tv.pictures.add(film) }
        Hands.until("the small one plays", 60_000) { tv.pictures.small?.let { it.state.phase == Phase.PLAYING && it.player.state.value.picture.shown > 5 } == true }
        Hands.until("on the screen") { Hands.heard("Small picture") != null }
        Hands.onMain { tv.watch.sheet(WatchSheet.SLEEP) }
        Hands.sees("In 15 minutes")
        Hands.until("the corner picture is put away") { Hands.heard("Small picture") == null }
        Hands.picture("look-corner-under-sheet")
        Evening.shut()
        Hands.until("and there again") { Hands.heard("Small picture") != null }
        Hands.onMain { tv.pictures.closes() }
    }

    @Test
    fun h_aLongMenuRestsOnWholeLines() {
        for ((size, big) in sizes) {
            words(size)
            Hands.onMain { tv.open(Page.Home) }
            Hands.onMain {
                tv.sheets.show("long") {
                    SideSheet("A long menu") {
                        for (n in 1..30) ListRow("Line $n", {}, Modifier.focusName("l/$n", begins = n == 1), sub = if (n % 3 == 0) "With a second line under it" else "")
                    }
                }
            }
            Hands.focusOn("Line 1")
            val head = checkNotNull(Hands.places("Line 1").firstOrNull())
            repeat(17) { Hands.press(KEYCODE_DPAD_DOWN) }
            Thread.sleep(1500)
            Hands.shot("look-long-menu$big")
            val first = (2..18).mapNotNull { Hands.places("Line $it").firstOrNull() }.minBy { it.top }
            // A line at rest at the head begins where the first one stood, which has its words a little lower where it has one line alone.
            assertTrue("the first whole line at $first, and the head's at $head", kotlin.math.abs(first.top - head.top) <= 4 && first.height() >= head.height() - 2)
            Hands.onMain { tv.sheets.clear() }
        }
    }
}
