package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class RatesTest {
    private val rates = listOf(60f, 59.94006f, 50f, 24f, 23.976025f, 30f, 29.97003f, 25f)
    private val uhd = rates.mapIndexed { i, hz -> ScreenMode(i + 1, 3840, 2160, hz) }
    private val hd = rates.mapIndexed { i, hz -> ScreenMode(i + 21, 1920, 1080, hz) }
    private val all = uhd + hd

    private fun pick(rate: Double, live: Boolean = false, now: ScreenMode = uhd[0], from: List<ScreenMode> = all) =
        PlainModes.choose(now, from, ModeChooser.Wanted(rate, live))?.hz

    @Test
    fun `a film gets its own rate at the size the screen has`() {
        assertEquals(23.976025f, pick(23.976))
        assertEquals(24f, pick(24.0))
        assertEquals(50f, pick(25.0))
        assertEquals(59.94006f, pick(29.97))
        assertEquals(59.94006f, pick(59.94))
        assertEquals(2160, PlainModes.choose(uhd[0], all, ModeChooser.Wanted(24.0, false, 1920, 1080))!!.height)
    }

    @Test
    fun `the next best is taken only when it is one`() {
        val few = uhd.filter { it.hz == 60f || it.hz == 24f }
        assertEquals("24 for 23.976 repeats a picture every 40 s", 24f, pick(23.976, from = few))
        assertNull("nothing here is a multiple of 25", pick(25.0, from = few))
        assertNull(pick(23.976, from = uhd.filter { it.hz == 60f || it.hz == 50f }))
    }

    @Test
    fun `it does not switch for nothing`() {
        assertNull(pick(24.0, now = uhd[3]))
        assertNull("it is in the right one", pick(25.0, now = uhd[2]))
        assertNull("nobody knows the rate", pick(0.0))
        assertNull("one mode, as on an emulator", pick(24.0, from = uhd.take(1)))
    }

    @Test
    fun `a channel of the same family leaves the screen alone`() {
        assertNull(pick(59.94, live = true))
        assertNull(pick(29.97, live = true))
        assertEquals(50f, pick(50.0, live = true))
        assertNull(pick(25.0, live = true, now = uhd[2]))
    }

    /** Where the screen goes from [going], which was asked for something else. 0: to what the box is set to. */
    private fun from(going: ScreenMode, rate: Double?, live: Boolean = false, asked: Boolean = true, all: List<ScreenMode> = uhd) =
        PlainModes.belongs(going, asked, all, rate?.let { ModeChooser.Wanted(it, live) })?.hz ?: 0f

    @Test
    fun `a rate that was asked for something else ends with it`() {
        val film = uhd[4]
        assertEquals("what is not to be followed", 0f, from(film, null))
        val few = uhd.filter { it.hz == 60f || it.hz == 23.976025f }
        assertEquals("25 pictures at 23.976 would lose one every second", 0f, from(film, 25.0, all = few))
        assertEquals("the next film has the same", 23.976025f, from(film, 23.976, all = few))
        assertEquals("and another its own", 24f, from(film, 24.0))
        assertEquals("good enough for a channel, so nothing turns dark", 59.94006f, from(uhd[1], 60.0, live = true))
        assertEquals("nobody asked for anything", 0f, from(uhd[0], 59.94, live = true, asked = false))
        val stays = ModeChooser { now, _, _ -> now }
        fun staying(rate: Double) = stays.belongs(film, true, few, ModeChooser.Wanted(rate, false))
        assertNull("one that says 'where it is' for want of a better one means the same", staying(25.0))
        assertEquals(film, staying(23.976))
    }

    @Test
    fun `the rate of a film is never taken for the box's own`() {
        val own = uhd[0]
        val film = uhd[3]
        val home = Home(own)
        assertEquals(own, home.look(film, asked = true, at = 1_000))
        home.left(20_000)
        assertEquals("the television has not followed yet", own, home.look(film, asked = false, at = 20_300))
        assertEquals(own, home.look(own, asked = false, at = 22_000))
        assertEquals("somebody set the box to another", uhd[2], home.look(uhd[2], asked = false, at = 90_000))
    }

    @Test
    fun `fields count for an interlaced picture`() {
        assertEquals(59.94, Facts(fps = 29.97, interlaced = true).rate, 1e-9)
        assertEquals(50.0, Facts(fps = 50.0).rate, 0.0)
    }

    @Test
    fun `the rate is read from the pictures themselves`() {
        for ((num, den) in listOf(24000 to 1001, 24 to 1, 25 to 1, 30000 to 1001, 50 to 1, 60000 to 1001, 60 to 1)) {
            val c = Cadence()
            for (i in 0 until 200) c.picture(i * 1_000_000L * den / num / 11 * 11)
            assertEquals(num.toDouble() / den, c.fps, 0.0005)
        }
    }

    @Test
    fun `pictures that were dropped are not taken for a slower rate`() {
        val c = Cadence()
        for (i in 0 until 400) if (i % 5 != 0 && i % 37 != 1) c.picture(i * 1_001_000L / 60)
        assertEquals(59.94, c.fps, 0.001)
    }

    @Test
    fun `a jump does not count as a slow picture`() {
        val c = Cadence()
        for (i in 0 until 100) c.picture(i * 20_000L)
        for (i in 0 until 60) c.picture(90_000_000L + i * 40_000L)
        assertEquals("not enough of the new yet", 50.0, c.fps, 0.001)
        for (i in 60 until 120) c.picture(90_000_000L + i * 40_000L)
        assertEquals(25.0, c.fps, 0.001)
    }
}
