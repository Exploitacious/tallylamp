package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test

/** The grid as a page has it: the list is there first, and the height of the rows only with the first drawing. */
class GridTest {
    private val now = at("20:10")
    private val table = Table(MutableList(40) { channel(it + 1) }, List(40) { programs("18:00" to "Six", "20:00" to "Eight", "21:00" to "Nine", until = "23:30") })
    private fun grid() = GuideGrid(WallClock(UTC), FakeClock(now))
    private fun GuideGrid.sevenRows() = size(1800f, 420f, 60f, 10f)

    @Test
    fun `it opens with the channel in the middle, and a key to the side moves no row`() {
        val grid = grid()
        grid.show(table, key = "c:20")
        grid.sevenRows()
        grid.step(16)
        assertEquals("three rows above it", 16, grid.viewport.targetTop)
        assertEquals("at once, and not on its way there", 16f, grid.viewport.top, 0f)
        grid.cursor.right()
        grid.moved(sideways = true, dx = 1)
        assertEquals(16, grid.viewport.targetTop)
        grid.cursor.up()
        grid.moved(sideways = false, dy = -1)
        assertEquals("nor does the first one up", 16, grid.viewport.targetTop)
    }

    @Test
    fun `after a key nothing is put in the middle any more`() {
        val grid = grid()
        grid.show(table, key = "c:20")
        grid.sevenRows()
        repeat(3) {
            grid.cursor.down()
            grid.moved(sideways = false, dy = 1)
        }
        val top = grid.viewport.targetTop
        grid.size(1800f, 540f, 60f, 10f) // somebody has chosen more rows
        assertEquals(top, grid.viewport.targetTop)
    }

    @Test
    fun `near an end the list ends there`() {
        val grid = grid()
        grid.show(table, key = "c:2")
        grid.sevenRows()
        assertEquals(0, grid.viewport.targetTop)
        grid.show(table, key = "c:39")
        assertEquals(33, grid.viewport.targetTop)
    }
}
