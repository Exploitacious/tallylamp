package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Three hours across 1800 pixels are ten pixels a minute; eight rows of sixty pixels fit. */
class WindowTest {
    private val now = at("20:10")
    private val clock = FakeClock(now)
    private val wall = WallClock(UTC)

    private val evening = programs(
        "17:00" to "Early", "18:00" to "Six", "19:00" to "Seven", "20:00" to "Eight", "20:30" to "Half",
        "21:00" to "Nine", "22:00" to "Ten", until = "23:30",
    )

    private class Screen(val table: Table, val cursor: GuideCursor, val viewport: GuideViewport, val clock: Clock) {
        val frame = GuideFrame()

        fun draw(sideways: Boolean = true) {
            viewport.follow(cursor, table, sideways)
            viewport.snap()
            viewport.layout(table, cursor, clock.now(), frame)
        }

        /** "title x+width" of the cells of a row on screen. */
        fun row(i: Int): List<String> {
            val row = frame.rows[i]
            return (row.firstCell until row.firstCell + row.cellCount).map { k ->
                val c = frame.cells[k]
                "${c.program?.title ?: c.kind.name} ${c.x.toInt()}+${c.width.toInt()}"
            }
        }

        fun cell(title: String): GuideCellBox =
            (0 until frame.cellCount).map { frame.cells[it] }.first { it.program?.title == title }
    }

    private fun screen(vararg lists: List<Program>, catchup: Int = 0): Screen {
        val table = Table(MutableList(lists.size) { channel(it + 1, catchup) }, lists.toList())
        val cursor = GuideCursor(table, wall, clock)
        cursor.open(0)
        val viewport = GuideViewport(wall)
        viewport.size(1800f, 480f, 60f, 24f)
        return Screen(table, cursor, viewport, clock)
    }

    @Test
    fun `cells stand where their times are`() {
        val screen = screen(evening, emptyList())
        screen.draw()
        assertEquals("the half hour that is running", at("20:00"), screen.viewport.targetLeft)
        assertEquals(2, screen.frame.rowCount)
        assertEquals(listOf("Eight 0+300", "Half 300+300", "Nine 600+600", "Ten 1200+600"), screen.row(0))
        assertEquals(listOf("NO_LISTINGS 0+1800"), screen.row(1))
        assertEquals(60f, screen.frame.rows[1].y)
        assertEquals("c:2", screen.frame.rows[1].channel?.key)
        assertTrue(screen.frame.rows[0].focused)
        assertEquals(listOf("Eight"), (0 until screen.frame.cellCount).map { screen.frame.cells[it] }.filter { it.focused }.map { it.program?.title })
    }

    @Test
    fun `the line of the present and how much is over`() {
        val screen = screen(evening)
        screen.draw()
        assertEquals(100f, screen.frame.nowX, 0.01f)
        assertEquals(1f / 3, screen.cell("Eight").progress, 0.001f)
        assertEquals(-1f, screen.cell("Half").progress)
        clock.time = at("23:45")
        screen.viewport.layout(screen.table, screen.cursor, clock.now(), screen.frame)
        assertTrue("out of sight", screen.frame.nowX.isNaN())
        assertEquals(
            (0 until 7).map { at("20:00") + it * HALF_HOUR },
            screen.frame.tickTimes.take(screen.frame.tickCount),
        )
        assertEquals(300f, screen.frame.tickXs[1], 0.01f)
    }

    @Test
    fun `the past is marked, and whether the archive has it`() {
        data class Case(val catchup: Int, val at: String, val title: String, val past: Boolean, val replayable: Boolean)
        listOf(
            Case(0, "21:40", "Eight", true, false),
            Case(0, "21:40", "Nine", false, false),
            Case(2, "20:10", "Six", true, true),
            Case(2, "20:10", "Eight", false, true), // on now: from its start
            Case(2, "20:10", "Half", false, false), // not begun
        ).forEach { case ->
            clock.time = now
            val screen = screen(evening, catchup = case.catchup)
            if (case.catchup > 0) screen.cursor.jump(at("18:00"))
            screen.draw()
            clock.time = at(case.at)
            screen.viewport.layout(screen.table, screen.cursor, clock.now(), screen.frame)
            val cell = screen.cell(case.title)
            assertEquals("$case", case.past, cell.past)
            assertEquals("$case", case.replayable, cell.replayable)
        }
    }

    @Test
    fun `the title of a long program stays in sight and leaves with its end`() {
        val screen = screen(
            programs("19:00" to "Film", until = "22:00"),
            programs("19:00" to "Ending", until = "20:05") + programs("20:05" to "Next", until = "23:30"),
        )
        screen.draw()
        val film = screen.cell("Film")
        assertTrue(film.cutLeft)
        assertFalse(film.cutRight)
        assertEquals(0f, film.x)
        assertEquals("held at the left edge", 8f, film.titleX(textWidth = 100f, pad = 8f))
        val ending = screen.cell("Ending")
        assertEquals(50f, ending.width)
        assertEquals("goes out with the end", 50f - 8f - 100f, ending.titleX(textWidth = 100f, pad = 8f))
        val next = screen.cell("Next")
        assertEquals("in sight: where its cell begins", 58f, next.titleX(textWidth = 100f, pad = 8f))
        assertTrue(next.cutRight)
    }

    @Test
    fun `short programs keep a width that can be seen and the next one makes room`() {
        val bits = programs("20:00" to "A", "20:01" to "B", "20:02" to "C", "20:03" to "D", until = "21:00")
        val screen = screen(bits)
        screen.draw()
        assertEquals(listOf("A 0+24", "B 24+24", "C 48+24", "D 72+528", "NO_LISTINGS 600+1200").take(4), screen.row(0).take(4))
    }

    @Test
    fun `the cell of the cursor is never pushed off the screen`() {
        val starts = (0 until 10).map { "22:5$it" to "bit $it" }.toTypedArray()
        val bits = programs("20:00" to "Long", *starts, until = "23:00")
        val screen = screen(bits)
        screen.viewport.size(1800f, 480f, 60f, 60f)
        screen.draw()
        screen.cursor.jump(at("22:59"))
        screen.draw()
        assertEquals(at("20:00"), screen.viewport.targetLeft)
        val last = screen.cell("bit 9")
        assertTrue(last.focused)
        assertEquals(1740f, last.x)
        assertEquals(60f, last.width)
    }

    @Test
    fun `up and down never move the hours`() {
        val screen = screen(evening, programs("18:00" to "Very long", until = "23:30"))
        screen.draw()
        screen.cursor.right()
        screen.cursor.right()
        screen.draw()
        val left = screen.viewport.targetLeft
        screen.cursor.down()
        screen.draw(sideways = false)
        assertEquals(left, screen.viewport.targetLeft)
    }

    @Test
    fun `moving through time brings the program into sight`() {
        val screen = screen(evening, programs("18:00" to "Long", until = "1 02:00"), catchup = 2)
        screen.draw()
        data class Case(val key: String, val left: String)
        fun move(key: String) = when (key) {
            "right" -> screen.cursor.right()
            "left" -> screen.cursor.left()
            "down" -> screen.cursor.down()
            "now" -> Move.MOVED.also { screen.cursor.toNow() }
            else -> error(key)
        }
        listOf(
            Case("right", "20:00"), // Half is in sight
            Case("right", "20:00"), // Nine too
            Case("right", "20:30"), // Ten ends at 23:30
            Case("left", "20:30"),
            Case("left", "20:30"),
            Case("left", "20:00"), // back on what is on: the view of now
            Case("left", "19:00"),
            Case("left", "18:00"),
            Case("now", "20:00"),
            Case("down", "20:00"),
            Case("right", "22:30"), // a screenful into a program longer than the view
        ).forEachIndexed { i, case ->
            move(case.key)
            screen.draw(sideways = case.key != "down")
            assertEquals("step $i ${case.key}", at(case.left), screen.viewport.targetLeft)
            assertTrue("step $i the cursor is in sight", screen.cursor.moment >= screen.viewport.targetLeft)
            assertTrue("step $i the cursor is in sight", screen.cursor.moment < screen.viewport.targetLeft + screen.viewport.span)
        }
    }

    @Test
    fun `the list scrolls a row before the cursor reaches the edge`() {
        val screen = screen(*Array(30) { evening })
        screen.draw()
        data class Case(val delta: Int, val top: Int)
        listOf(
            Case(6, 0), Case(1, 1), Case(1, 2), Case(-6, 1), Case(-1, 0), Case(8, 3),
            Case(30, 22), Case(-1, 22), Case(-8, 19),
        ).forEachIndexed { i, case ->
            screen.cursor.rows(case.delta)
            screen.draw(sideways = false)
            assertEquals("step $i", case.top, screen.viewport.targetTop)
        }
        assertEquals("only what is in sight is laid out", 8, screen.frame.rowCount)
    }

    @Test
    fun `a scroll is smooth, ends on its target and does not run across the whole list`() {
        val screen = screen(*Array(500) { evening })
        screen.draw()
        val viewport = screen.viewport
        screen.cursor.rows(8)
        viewport.follow(screen.cursor, screen.table, false)
        assertEquals(0f, viewport.top)
        assertTrue(viewport.advance(16))
        assertTrue(viewport.top > 0f && viewport.top < viewport.targetTop)
        viewport.layout(screen.table, screen.cursor, now, screen.frame)
        assertEquals("a row half gone is still drawn", 9, screen.frame.rowCount)
        assertTrue(screen.frame.rows[0].y < 0f)
        var frames = 1
        while (viewport.advance(16)) frames++
        assertEquals(viewport.targetTop.toFloat(), viewport.top)
        assertTrue("$frames frames", frames < 60)
        screen.cursor.toChannel(400)
        viewport.follow(screen.cursor, screen.table, false)
        viewport.advance(16)
        assertTrue("starts near: ${viewport.top}", viewport.top > viewport.targetTop - 8)
        screen.cursor.jump(at("3 12:00"))
        viewport.follow(screen.cursor, screen.table, true)
        viewport.advance(16)
        assertTrue(viewport.left > viewport.targetLeft - viewport.span)
    }

    @Test
    fun `zooming keeps the moment where it is on screen`() {
        val screen = screen(evening)
        screen.draw()
        screen.viewport.zoom(6, screen.cursor)
        assertEquals(6 * HOUR, screen.viewport.span)
        assertEquals(6 * HOUR, screen.cursor.span)
        assertTrue(screen.cursor.moment - screen.viewport.targetLeft in 0 until HOUR)
        assertEquals(1800f / (6 * HOUR), screen.viewport.pixelsPerSecond, 0.0001f)
    }

    @Test
    fun `on now, fewer hours and then as many again show the same hours`() {
        clock.time = at("20:36")
        val screen = screen(evening)
        screen.draw()
        val was = screen.viewport.targetLeft
        screen.viewport.zoom(2, screen.cursor)
        screen.viewport.zoom(3, screen.cursor)
        assertEquals(was, screen.viewport.targetLeft)
    }

    @Test
    fun `a frame grows when there is more in sight than it had room for`() {
        val crumbs = (0 until 180).map { Program(at("20:00") + it * 60L, at("20:00") + (it + 1) * 60L, "m$it") }
        val screen = screen(*Array(8) { crumbs })
        screen.viewport.size(1800f, 480f, 60f, 1f)
        screen.draw()
        assertEquals(8 * 180, screen.frame.cellCount)
        assertEquals("m179", screen.frame.cells[screen.frame.cellCount - 1].program?.title)
    }

    @Test
    fun `left open, the hours move on with the time by the calls of every frame`() {
        val long = programs("18:00" to "Six", "20:00" to "Eight", "23:00" to "Late", until = "1 03:00")
        val screen = screen(long)
        screen.draw()
        clock.time = at("1 00:10")
        screen.cursor.tick()
        var frames = 0
        while (screen.viewport.advance(16) && frames < 100) frames++
        screen.viewport.layout(screen.table, screen.cursor, clock.now(), screen.frame)
        assertFalse("the line of the present is out of sight", screen.frame.nowX.isNaN())
        assertEquals(at("1 00:00"), screen.viewport.targetLeft)
        assertEquals(
            listOf("Late"),
            (0 until screen.frame.cellCount).map { screen.frame.cells[it] }.filter { it.focused }.map { it.program?.title },
        )
    }

    @Test
    fun `the time moves no hours that somebody walked to, and none that a zoom just set`() {
        val screen = screen(evening)
        screen.draw()
        screen.viewport.zoom(6, screen.cursor)
        val zoomed = screen.viewport.targetLeft
        clock.time = now + 60
        screen.viewport.advance(16)
        assertEquals("still the same half hour", zoomed, screen.viewport.targetLeft)

        screen.cursor.jump(at("22:10"))
        screen.draw()
        val walked = screen.viewport.targetLeft
        clock.time = at("23:10")
        screen.viewport.advance(16)
        assertEquals(walked, screen.viewport.targetLeft)
    }
}
