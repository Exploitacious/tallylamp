package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class DaysTest {
    private val list = Days(
        programs("-1 18:00" to "a", "-1 20:00" to "b", "-1 22:00" to "c", "06:00" to "d", "20:00" to "e", "23:30" to "f", "1 01:00" to "g", "1 19:30" to "h", "1 21:00" to "i", until = "1 23:00"), WallClock(UTC),
    )
    private fun name(i: Int) = list.all[i].title

    @Test
    fun `a day further is the same hour, and after the last day comes the first`() {
        assertEquals(3, list.starts.size)
        val e = list.at(at("20:10"))
        assertEquals("e", name(e))
        assertEquals("h", name(list.beside(e, 1)))
        assertEquals("b", name(list.beside(e, -1)))
        // From tomorrow at half past seven around to yesterday at half past seven.
        assertEquals("around", "a", name(list.beside(list.beside(e, 1), 1)))
        assertEquals("nothing is on at that hour of the day: the last one before the next day", "i", name(list.beside(5, 1)))
        assertTrue(list.begins(3))
        assertEquals(1, list.dayOf(5))
        assertEquals("what runs over midnight is of the day it began", "f", name(5))
    }

    @Test
    fun `an empty list is none`() {
        val none = Days(emptyList(), WallClock(UTC))
        assertEquals(0, none.at(0))
        assertEquals(0, none.beside(0, 1))
    }
}
