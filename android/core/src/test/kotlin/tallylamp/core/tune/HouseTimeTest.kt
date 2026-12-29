package tallylamp.core.tune

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** How long ago something was that another run of the app wrote down. */
class HouseTimeTest {
    private class Box(override var now: Long, override var wall: Long) : TuneClock

    @Test
    fun `by the house, whatever the box believes`() {
        val before = HouseTime(Box(now = 500_000, wall = 900_000_000))
        before.told(1_000_000)
        val date = before.date(at = 440_000)
        assertEquals("a minute before", Dated(999_940_000, house = true), date)
        // The next run, two hours later, on a box that came up with last year's time.
        val box = Box(now = 20_000, wall = 5)
        val after = HouseTime(box)
        after.told(1_007_140)
        box.wall = 77_000_000_000 // and then hears the right one from somebody else, which changes nothing
        assertEquals(7_200_000L, box.now - after.then(date)!!)
    }

    @Test
    fun `by the box alone it is known only as long as its clock goes forward`() {
        val date = HouseTime(Box(now = 500_000, wall = 900_000_000)).date(at = 440_000)
        assertEquals(Dated(899_940_000), date)
        assertEquals(20_000L - 60_000 - 5_000, HouseTime(Box(now = 20_000, wall = 900_005_000)).then(date))
        assertNull("it had no power, and nobody can say", HouseTime(Box(now = 20_000, wall = 800_000_000)).then(date))
    }
}
