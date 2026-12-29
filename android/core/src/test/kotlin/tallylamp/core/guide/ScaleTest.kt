package tallylamp.core.guide

import java.lang.management.ManagementFactory
import kotlin.random.Random
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The size of the house's whole list. */
private const val CHANNELS = 9286
private const val MOVES = 5000

class ScaleTest {
    private val now = at("20:10")
    private val clock = FakeClock(now)
    private val wall = WallClock(java.util.TimeZone.getTimeZone("America/New_York"))
    private val threads = ManagementFactory.getThreadMXBean() as com.sun.management.ThreadMXBean

    private class Screen(val store: GuideStore, val cursor: GuideCursor, val viewport: GuideViewport) {
        val frame = GuideFrame()

        fun look(dx: Int, dy: Int) {
            val row = viewport.targetTop
            store.look(row, row + viewport.fullRows, viewport.targetLeft, viewport.targetLeft + viewport.span, dx, dy)
        }
    }

    private fun screen(keep: Int): Screen {
        // Unconfined: a page is here as soon as it is asked for, so the walk runs over real data.
        val store = GuideStore("mine", FakeSource(CHANNELS), CoroutineScope(Dispatchers.Unconfined), clock, wall, keep = keep)
        val cursor = GuideCursor(store, wall, clock)
        val viewport = GuideViewport(wall)
        viewport.size(1760f, 760f, 96f, 24f)
        val screen = Screen(store, cursor, viewport)
        store.look(0, 8, now, now + 3 * HOUR)
        cursor.open(0)
        viewport.follow(cursor, store, true)
        return screen
    }

    @Test
    fun `5000 moves over 9286 channels keep few pages and never make the cursor jump`() {
        val screen = screen(keep = 120)
        val random = Random(7)
        var expected = 0
        var down = true
        var most = 0
        val started = System.nanoTime()
        var slowest = 0L
        repeat(MOVES) { step ->
            val before = System.nanoTime()
            val kind = random.nextInt(10)
            var dx = 0
            var dy = 0
            val cursor = screen.cursor
            if (expected >= CHANNELS - 1) down = false
            if (expected == 0) down = true
            val sign = if (down) 1 else -1
            when {
                kind < 6 -> {
                    dy = sign
                    val rows = if (kind < 3) 1 else 8 // a press, or a page
                    cursor.rows(sign * rows)
                    expected = (expected + sign * rows).coerceIn(0, CHANNELS - 1)
                }
                kind < 8 -> {
                    dx = 1
                    cursor.right()
                }
                kind < 9 -> {
                    dx = -1
                    cursor.left()
                }
                else -> cursor.toNow()
            }
            screen.viewport.follow(cursor, screen.store, dy == 0)
            screen.viewport.advance(16)
            screen.viewport.layout(screen.store, cursor, clock.now(), screen.frame)
            screen.look(dx, dy)
            assertEquals("step $step", 0, cursor.settle())
            assertEquals("step $step", expected, cursor.channel)
            most = maxOf(most, screen.store.pageCount)
            slowest = maxOf(slowest, System.nanoTime() - before)
        }
        val millis = (System.nanoTime() - started) / 1_000_000
        println("paging walk: $MOVES moves in $millis ms, slowest ${slowest / 1_000_000} ms, at most $most pages, ended at row $expected")
        assertTrue("$most pages", most <= 120)
        assertEquals("every page asked for has come", 0, screen.store.asking)
        assertTrue("$millis ms", millis < 30_000)
    }

    @Test
    fun `a move and its frames allocate nothing`() {
        // Enough pages kept for the stretch that is walked: rows 4000 to 4300, now to ten hours ahead.
        val screen = screen(keep = 2000)
        for (row in 3960..4340 step 20) {
            for (t in now - 2 * HOUR until now + 16 * HOUR step 2 * HOUR) screen.store.look(row, row + 20, t, t + 2 * HOUR)
        }
        screen.cursor.toChannel(4000)
        screen.viewport.follow(screen.cursor, screen.store, false)
        screen.viewport.snap()

        val moves = IntArray(MOVES).also { m -> val r = Random(11); for (i in m.indices) m[i] = r.nextInt(8) }
        fun walk(): Long {
            var cells = 0L
            screen.cursor.toNow()
            screen.cursor.toChannel(4000)
            for (i in 0 until MOVES) {
                val cursor = screen.cursor
                var sideways = false
                when (moves[i]) {
                    0, 1 -> cursor.rows(if (cursor.channel < 4280) 1 else -1)
                    2 -> cursor.rows(if (cursor.channel > 4020) -1 else 1)
                    3 -> cursor.rows(if (cursor.channel < 4270) 8 else -8)
                    4, 5 -> {
                        sideways = true
                        if (cursor.moment < now + 8 * HOUR) cursor.right() else cursor.left()
                    }
                    6 -> {
                        sideways = true
                        cursor.left()
                    }
                    else -> cursor.toNow()
                }
                screen.viewport.follow(cursor, screen.store, sideways)
                repeat(3) {
                    screen.viewport.advance(16)
                    screen.viewport.layout(screen.store, cursor, clock.now(), screen.frame)
                    cells += screen.frame.cellCount
                }
            }
            return cells
        }

        val warm = walk() + walk()
        val allocatedBefore = threads.currentThreadAllocatedBytes
        val started = System.nanoTime()
        val cells = walk()
        val nanos = System.nanoTime() - started
        val allocated = threads.currentThreadAllocatedBytes - allocatedBefore
        println(
            "layout walk: $MOVES moves, ${3 * MOVES} frames, ${cells / (3 * MOVES)} cells a frame, " +
                "${nanos / 1_000_000} ms (${nanos / (3 * MOVES) / 1000} us a frame), $allocated bytes allocated",
        )
        assertTrue(warm > 0)
        assertEquals("the walk stayed where the pages are", 0, (0 until screen.frame.cellCount).count { screen.frame.cells[it].kind == CellKind.LOADING })
        // 15,000 frames: one small object a frame would be over 200,000 bytes.
        assertTrue("$allocated bytes", allocated < 32_000)

        // Saying again what is on screen, as every frame does, is free too.
        screen.look(0, 0)
        val again = threads.currentThreadAllocatedBytes
        repeat(10_000) { screen.look(0, 0) }
        val looked = threads.currentThreadAllocatedBytes - again
        println("10000 looks at the same view: $looked bytes allocated")
        assertTrue("$looked bytes", looked < 32_000)
    }
}
