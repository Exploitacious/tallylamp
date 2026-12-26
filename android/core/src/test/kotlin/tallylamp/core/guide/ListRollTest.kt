package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ListRollTest {
    private fun roll(count: Int, full: Int = 8, at: Int = 0) = ListRoll().apply { size(count, full); open(at) }

    @Test
    fun `it goes around at the ends, but not while a key is held`() {
        val list = roll(20)
        assertFalse(list.move(-1))
        assertTrue(list.move(-1, around = true))
        assertEquals(19, list.index)
        assertEquals("the last row is in sight", 12, list.target)
        assertTrue(list.move(1, around = true))
        assertEquals(0, list.index)
        list.move(500)
        assertEquals("a page past the end ends at the end", 19, list.index)
    }

    @Test
    fun `it scrolls a row before the edge and comes to rest on whole rows`() {
        val list = roll(100)
        repeat(6) { list.move(1) }
        assertEquals("nothing moves while there is room", 0, list.target)
        list.move(1)
        assertEquals(1, list.target)
        assertTrue(list.advance(16))
        var frames = 0
        while (list.advance(16)) frames++
        assertTrue("$frames frames", frames in 10..60)
        assertEquals(1f, list.top, 0f)
        list.to(90)
        list.advance(0)
        assertTrue("a long way is not run through: ${list.top}", list.top > 75)
    }

    @Test
    fun `it opens with its row in the middle, and a short list stands still`() {
        assertEquals(46, roll(100, at = 50).target)
        assertEquals(0, roll(5, at = 4).target)
        val empty = roll(0)
        assertFalse(empty.move(1, around = true))
        val list = roll(100, at = 50)
        list.size(30, 8)
        assertEquals("a list that has become shorter", 29, list.index)
        list.shift(-5)
        assertEquals(24, list.index)
    }

    @Test
    fun `opened before anybody knows its height, it still opens with all that fits above`() {
        val list = ListRoll()
        list.size(20, 1)
        list.open(2)
        list.size(20, 8)
        assertEquals("the first rows are not left out of sight", 0, list.target)
        list.advance(16)
        list.size(20, 4)
        assertEquals("later it only keeps its row in sight", 0, list.target)
    }

    @Test
    fun `the guide's cursor goes around in the same way`() {
        val day = programs("20:00" to "Eight", until = "23:00")
        val table = Table(MutableList(5) { channel(it + 1) }, List(5) { day })
        val cursor = GuideCursor(table, WallClock(UTC), FakeClock(at("20:10"))).also { it.open(0) }
        assertEquals(Move.FIRST_ROW, cursor.up())
        assertEquals(Move.MOVED, cursor.up(around = true))
        assertEquals(4, cursor.channel)
        assertEquals("held, it stops there", Move.LAST_ROW, cursor.down(repeat = 3, around = true))
        assertEquals(Move.MOVED, cursor.down(around = true))
        assertEquals(0, cursor.channel)
        assertEquals("a page goes to the end first", Move.MOVED, cursor.rows(7, around = true))
        assertEquals(4, cursor.channel)
        assertEquals(Move.MOVED, cursor.rows(7, around = true))
        assertEquals(0, cursor.channel)
    }
}
