package tallylamp.tv

import android.os.Handler
import android.os.HandlerThread
import android.view.Window
import androidx.compose.runtime.Composable
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.time.Instant
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.keep.OwnTime
import tallylamp.core.pages.Page
import tallylamp.core.tune.Place
import tallylamp.core.wire.Card
import tallylamp.tv.guide.Evening
import tallylamp.tv.guide.OnPage
import tallylamp.tv.guide.ProgramSheet
import tallylamp.tv.guide.ProgramsSheet
import tallylamp.tv.guide.programOf
import tallylamp.tv.guide.rowOf
import tallylamp.tv.recordings.OwnTimeSheet

/**
 * A page that stands still draws nothing, and what goes by the clock on it still moves on. An emulator's frame times say little about a box, so the frames of the app's window are counted:
 * app/evening.sh tallylamp.tv.StillOnTvTest
 */
class StillOnTvTest {
    @get:org.junit.Rule
    val ring = Hands.WhenItFails()

    private val e = Evening()
    private val drawn = AtomicInteger()

    /** How often something else of what is on was said than where the picture is: it stalls, or a program ends, and that is drawn. */
    private val said = AtomicInteger()

    /** The frames of [ms] in which nobody presses anything, once what the page said in passing has gone. */
    private fun stands(page: Page, ms: Long, afterTheClock: Boolean = false): Int {
        Hands.onMain { e.tv.open(page) }
        e.at(page)
        Thread.sleep(9000)
        var n = 0
        for (look in 0 until 4) {
            // The clock of the shell moves on every ten seconds, and what says how much is over is drawn then.
            if (afterTheClock) Thread.sleep(10_500 - System.currentTimeMillis() % 10_000)
            val before = drawn.get()
            val news = said.get()
            Thread.sleep(ms)
            n = drawn.get() - before
            if (said.get() == news) break
        }
        return n
    }

    /** A reminder for the next minute: once that has come, the form says so by itself. */
    @Test
    fun aFormSaysByItselfThatItsTimeHasPassed() {
        e.begin()
        Hands.until("a list of channels") { e.hub.lineup.value != null }
        while (System.currentTimeMillis() / 1000 % 60 !in 35L..45L) Thread.sleep(500)
        Hands.onMain {
            val next = (System.currentTimeMillis() / 60_000 + 1) * 60
            val at = Instant.ofEpochSecond(next).atZone(e.tv.keeping.says.zone)
            val form = OwnTime(e.hub.lineup.value!!.first(), day = at.toLocalDate(), from = at.hour * 60 + at.minute)
            e.tv.open(Page.Settings("LOOK"))
            e.tv.sheets.show("own-time") { OwnTimeSheet(form, reminds = true) }
        }
        Hands.sees("Set reminder")
        assertTrue(Hands.words, "That time has already passed" !in Hands.words)
        Hands.sees("That time has already passed", 45_000)
    }

    /** What says how much of a program is left, on a sheet over a page that says nothing of the time. */
    @Test
    fun aSheetAboutAProgramCountsItsMinutesDown() = sheetOf { c -> ProgramSheet(OnPage(e.tv, e.hub), rowOf(c, e.hub), programOf(c, System.currentTimeMillis() / 1000)) }

    @Test
    fun aChannelsScheduleCountsItsMinutesDown() = sheetOf { c -> ProgramsSheet(OnPage(e.tv, e.hub), rowOf(c, e.hub)) }

    private fun sheetOf(content: @Composable (Card) -> Unit) {
        e.begin()
        Hands.until("a list of channels") { e.hub.lineup.value != null }
        Hands.onMain {
            val c = e.hub.lineup.value!!.first()!!
            e.tv.open(Page.Settings("LOOK"))
            e.tv.sheets.show("about") { content(c) }
        }
        movesOn(Regex("[^|,]+ left"), 75_000)
    }

    private fun movesOn(said: Regex, ms: Long) {
        fun all() = said.findAll(Hands.words).map { it.value }.toList()
        Hands.until("$said on the screen, where there is: ${Hands.words}") { all().isNotEmpty() }
        val was = all()
        Hands.until("something else than $was", ms) { all() != was }
    }

    @Test
    fun aPageDrawsNothingWhileNobodyPressesAnything() {
        e.begin()
        val window = Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window }
        val thread = HandlerThread("frames").apply { start() }
        val counts = Window.OnFrameMetricsAvailableListener { _, _, _ -> drawn.incrementAndGet() }
        Hands.onMain { window.addOnFrameMetricsAvailableListener(counts, Handler(thread.looper)) }
        try {
            assertEquals("settings, over more than one move of the clock", 0, stands(Page.Settings("LOOK"), 12_000))
            // With a channel on: the player says several times a second where it is, which none of these pages shows.
            Hands.until("a list of channels") { e.hub.lineup.value != null }
            e.watch(Hands.onMain { e.hub.lineup.value!!.first()!! })
            val news = CoroutineScope(Dispatchers.Default).launch { e.hub.tuner.state.map { it.copy(place = Place()) }.distinctUntilChanged().collect { said.incrementAndGet() } }
            for (page in listOf(Page.Home, Page.Search(), Page.Recordings)) {
                val n = stands(page, 8_000, afterTheClock = true)
                assertTrue("$page with a picture: $n frames in 8 s", n <= 2) // a late picture of a logo is one
            }
            news.cancel()
        } finally {
            Hands.onMain {
                window.removeOnFrameMetricsAvailableListener(counts)
                e.tv.hub.value?.tuner?.stop()
            }
            thread.quitSafely()
        }
    }
}
