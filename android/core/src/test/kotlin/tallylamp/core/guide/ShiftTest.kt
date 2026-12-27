package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ShiftTest {
    private val h = 3600L
    private val at = 100 * h
    private val day = listOf(Program(at - 2 * h, at - h, "Before"), Program(at - h, at, "Early"), Program(at, at + h, "Now"), Program(at + h, at + 2 * h, "Later"))

    @Test
    fun `it is said as a person says it`() {
        assertEquals("No change", Shift.say(0))
        assertEquals("30 minutes later", Shift.say(30))
        assertEquals("2 hours 30 minutes earlier", Shift.say(-150))
        assertEquals("5 hours later", Shift.say(300))
    }

    @Test
    fun `it goes by half hours and a day at most`() {
        assertEquals(30, Shift.step(0, 1))
        assertEquals(-Shift.MOST, Shift.step(-Shift.MOST, -1))
    }

    @Test
    fun `what would be on is what the guide has for so much earlier, counted from where it is moved to already`() {
        assertEquals("Now", Shift.onNow(day, at + 60, 0, 0)!!.title)
        val moved = Shift.onNow(day, at + 60, 0, 60)!!
        assertEquals("an hour later, what was on before is on now", "Early", moved.title)
        assertEquals("at its new time", at, moved.start)
        assertEquals("Later", Shift.onNow(day, at + 60, 0, -60)!!.title)
        assertEquals("nothing changes while it stays as it is", "Now", Shift.onNow(day, at + 60, 60, 60)!!.title)
        assertEquals("back to how it came", "Later", Shift.onNow(day, at + 60, 60, 0)!!.title)
        assertNull(Shift.onNow(day, at + 60, 0, 600))
    }
}
