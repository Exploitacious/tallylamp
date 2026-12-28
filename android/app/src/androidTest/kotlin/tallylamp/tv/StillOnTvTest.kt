package tallylamp.tv

import android.os.Handler
import android.os.HandlerThread
import android.view.Window
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.core.tune.Place
import tallylamp.tv.guide.Evening

/** A page that stands still draws nothing. An emulator's frame times say little about a box, so the frames of the app's window are counted: app/evening.sh tallylamp.tv.StillOnTvTest */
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
