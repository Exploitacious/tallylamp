package tallylamp.tv

import android.os.Debug
import android.util.Log
import android.view.KeyEvent.KEYCODE_BACK
import android.view.KeyEvent.KEYCODE_CHANNEL_DOWN
import android.view.KeyEvent.KEYCODE_CHANNEL_UP
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import android.view.KeyEvent.KEYCODE_DPAD_DOWN
import android.view.KeyEvent.KEYCODE_DPAD_LEFT
import android.view.KeyEvent.KEYCODE_DPAD_RIGHT
import android.view.KeyEvent.KEYCODE_DPAD_UP
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.browse.Filters
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase

/**
 * Somebody who cannot decide, for as long as one likes: through the channels, the guide, the walls, title pages and menus, again and again, with the memory of the app written down once a round.
 * app/evening.sh -b probe -m 60 tallylamp.tv.HourTest; the log has the tag Hour. What is kept has to have an end: after the first rounds, in which caches fill, it does not grow any more.
 */
class HourTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val tv = Evening.tv
    private val minutes = InstrumentationRegistry.getArguments().getString("minutes")?.toIntOrNull() ?: 3
    private class Used(val all: Int, val java: Int, val native: Int, val graphics: Int)

    private fun used(): Used {
        Runtime.getRuntime().gc()
        Thread.sleep(300)
        val m = Debug.MemoryInfo().also(Debug::getMemoryInfo)
        fun of(what: String) = (m.getMemoryStat("summary.$what") ?: "0").toInt() / 1024
        return Used(m.totalPss / 1024, of("java-heap"), of("native-heap"), of("graphics"))
    }

    private fun some(code: Int, times: Int) = repeat(times) { Hands.press(code) }
    private fun open(p: Page) = Hands.onMain { tv.open(p) }.also { Thread.sleep(700) }

    private fun round(n: Int) {
        val c = Evening.channels
        Hands.onMain { tv.watch(c[n % c.size]) }
        Thread.sleep(1500)
        repeat(4) { Hands.press(KEYCODE_DPAD_UP); Thread.sleep(1200) }
        Hands.hold(KEYCODE_DPAD_DOWN, 1200)
        Hands.press(KEYCODE_DPAD_CENTER, KEYCODE_DPAD_UP, KEYCODE_DPAD_DOWN, KEYCODE_BACK)
        Hands.press(KEYCODE_DPAD_LEFT)
        some(KEYCODE_DPAD_DOWN, 8)
        Hands.press(KEYCODE_BACK)
        open(Page.Guide)
        repeat(6) { Hands.press(KEYCODE_CHANNEL_DOWN); Thread.sleep(150) }
        Hands.hold(KEYCODE_DPAD_DOWN, 1500)
        Hands.hold(KEYCODE_DPAD_RIGHT, 800)
        some(KEYCODE_DPAD_RIGHT, 6)
        repeat(4) { Hands.press(KEYCODE_CHANNEL_UP) }
        Hands.hold(KEYCODE_DPAD_CENTER, 700)
        Thread.sleep(300)
        Hands.press(KEYCODE_BACK, KEYCODE_BACK)
        open(Page.Home)
        some(KEYCODE_DPAD_DOWN, 5)
        some(KEYCODE_DPAD_RIGHT, 5)
        for (kind in listOf("films", "shows")) {
            open(Page.Wall(kind, Filters()))
            repeat(8) { Hands.press(KEYCODE_CHANNEL_DOWN); Thread.sleep(150) }
        }
        val titles = Hands.onMain { Evening.hub.catalogue.wall(tallylamp.core.browse.Kind.FILMS, Filters()).let { w -> (0 until 12).mapNotNull { w[(n * 3 + it) % w.total.coerceAtLeast(1)] } } }
        for (t in titles.take(3)) open(Page.Title(t.key))
        open(Page.Search(listOf("har", "lum", "the", "news")[n % 4]))
        open(Page.Recordings)
        open(Page.Settings())
        some(KEYCODE_DPAD_DOWN, 6)
        assertTrue("it still plays", Evening.state.phase in setOf(Phase.PLAYING, Phase.TUNING))
    }

    @Test
    fun whatIsKeptHasAnEnd() {
        Evening.begins()
        val until = System.currentTimeMillis() + minutes * 60_000L
        val seen = ArrayList<Used>()
        var n = 0
        while (System.currentTimeMillis() < until || n < 4) {
            round(n++)
            used().let { u ->
                seen += u
                Log.i("Hour", "round $n, ${(until - System.currentTimeMillis()) / 60_000} min to go: ${u.all} MB in all, ${u.java} java, ${u.native} native, ${u.graphics} graphics, ${Thread.activeCount()} threads")
            }
        }
        if (seen.size < 12) return // too short to say anything
        val third = seen.size / 3
        fun mean(of: List<Used>) = of.map { it.all }.average()
        val (then, now) = mean(seen.subList(third, 2 * third)) to mean(seen.takeLast(third))
        Log.i("Hour", "$n rounds: $then MB in the middle third, $now MB in the last")
        assertTrue("from $then MB to $now MB", now < then * 1.08 + 8)
    }
}
