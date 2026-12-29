package tallylamp.tv

import android.os.Debug
import android.os.Handler
import android.os.HandlerThread
import android.os.SystemClock
import android.util.Log
import android.view.FrameMetrics
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import android.view.Window
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import java.util.concurrent.ConcurrentLinkedQueue
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Narrow
import tallylamp.core.browse.Sort
import tallylamp.core.pages.Page
import tallylamp.core.words.Say

/** The wall with as many titles as a real provider has (app/evening.sh -c full): it is one list to whoever goes through it, and holds next to nothing of it. */
class LongWallTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val house = House()
    private val tv = house.tv

    @Before
    fun come() {
        house.comeIn()
        house.open()
        Hands.onMain { tv.settings.choose(tallylamp.core.settings.All.ThisTv.hints, false) }
    }

    @Test
    fun aHundredThousandTitles() {
        val total = house.ask { browse("films", mapOf("lang" to "any")) }.total
        assumeTrue("the house has only $total movies", total > 50_000)
        val all = Filters().with(Narrow.LANG, "any")
        Hands.onMain { tv.open(Page.Wall("films", all)) }
        Hands.sees(Say.many(total, "movie"))
        val wall = Hands.onMain { tv.hub.value!!.catalogue.wall(Kind.FILMS, all) }
        Thread.sleep(2500)
        Hands.shot("long-1")
        val before = memory()

        // A thumb that stays on Down.
        val frames = watch { Hands.hold(KEYCODE_DPAD_DOWN, ms = 15_000) }
        Hands.shot("long-2-after-15-s")
        val row = Regex("([\\d,]+) of ").find(Hands.words)!!.groupValues[1].replace(",", "").toInt() / 6
        report("held for 15 s: $row rows, $frames")
        assertTrue("every repeat of the key moved a row, or nearly: $row", row > 100)

        // To the far end and back, by the dial.
        repeat(5) { Hands.press(KEYCODE_DPAD_RIGHT) }
        Hands.press(KEYCODE_DPAD_RIGHT)
        val at = SystemClock.elapsedRealtime()
        repeat(12) { Hands.press(KEYCODE_DPAD_DOWN) }
        val turned = SystemClock.elapsedRealtime() - at
        Hands.press(KEYCODE_DPAD_LEFT)
        val end = Regex("([\\d,]+) of ").find(Hands.words)!!.groupValues[1].replace(",", "").toInt()
        assertTrue("near the end: $end of $total", end > total * 0.8)
        val waits = SystemClock.elapsedRealtime()
        Hands.until("the titles there") { wall[end - 1] != null }
        report("twelve turns of the dial in $turned ms, the titles there after ${SystemClock.elapsedRealtime() - waits} ms more")
        Hands.shot("long-3-far-end")
        for (i in 0 until 14) Hands.press(KEYCODE_DPAD_UP)
        assertTrue("${wall.held} cards in memory", wall.held <= 480)

        // By letter, with the server's own marks.
        Hands.onMain { tv.open(Page.Wall("films", all.with(Sort.TITLE))) }
        Hands.until("the letters") { tv.hub.value!!.catalogue.wall(Kind.FILMS, all.with(Sort.TITLE)).head?.jumps.orEmpty().size > 10 }
        Thread.sleep(1500)
        Hands.shot("long-4-by-letter")
        val after = memory()
        report("memory before $before, after $after")
        assertTrue("what is Java's grew by less than 60 MB: $before, then $after", after.first - before.first < 60)
    }

    /** Megabytes: of Java, and all of the process. */
    private fun memory(): Pair<Long, Int> {
        Runtime.getRuntime().gc()
        Thread.sleep(500)
        return Runtime.getRuntime().let { (it.totalMemory() - it.freeMemory()) shr 20 } to Debug.MemoryInfo().also(Debug::getMemoryInfo).totalPss / 1024
    }

    /** How long the thread that draws was busy with each frame. What the graphics take is the emulator's own, and says nothing about a box. */
    private fun watch(does: () -> Unit): String {
        val took = ConcurrentLinkedQueue<Double>()
        val thread = HandlerThread("frames").apply { start() }
        val listener = Window.OnFrameMetricsAvailableListener { _, m, _ ->
            took += (FrameMetrics.INPUT_HANDLING_DURATION..FrameMetrics.DRAW_DURATION).sumOf { m.getMetric(it) } / 1e6
        }
        val window = Hands.onMain { ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).first().window }
        Hands.onMain { window.addOnFrameMetricsAvailableListener(listener, Handler(thread.looper)) }
        does()
        Hands.onMain { window.removeOnFrameMetricsAvailableListener(listener) }
        thread.quitSafely()
        val all = took.sorted()
        fun part(p: Double) = "%.1f".format(all[(all.size * p).toInt().coerceAtMost(all.lastIndex)])
        return "${all.size} frames, half of them under ${part(0.5)} ms, 95 of 100 under ${part(0.95)} ms, 99 under ${part(0.99)} ms, the longest ${part(1.0)} ms"
    }

    private fun report(line: String) = Log.i("LongWall", line).let { println(line) }
}
