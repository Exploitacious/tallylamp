package tallylamp.core.locks

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Profile

class DoorTest {
    private val sam = Profile("sam", "Sam", "adult", "news", hasPin = true)
    private val ada = Profile("ada", "Ada", "adult", "docs", hasPin = false)
    private val mila = Profile("mila", "Mila", "kid", "kids", hasPin = false)
    private val all = listOf(sam, ada, mila)
    private val on = Settings().with(All.Locks.settings, true)
    private fun door(s: Settings, who: Profile?, opened: Long? = null, now: Long = 0, people: List<Profile> = all) = Door.of(s, who, people, opened, now)

    @Test
    fun `it asks only where somebody has chosen that, and only for a PIN there is`() {
        assertEquals(Door.Open, door(Settings(), mila))
        assertEquals(Door.Pin(sam), door(on, sam))
        assertEquals("a child has no PIN that opens it", Door.GrownUp, door(on, mila))
        assertEquals("nor has a grown-up without one", Door.GrownUp, door(on, ada))
        assertEquals("when the last PIN was taken off, nobody is locked out", Door.Open, door(on, ada, people = listOf(ada, mila)))
    }

    @Test
    fun `it stays open for as long as somebody chose`() {
        val half = on.with(All.Locks.open, 30)
        assertEquals(Door.Pin(sam), door(on, sam, opened = 0, now = 1))
        assertEquals(Door.Open, door(half, sam, opened = 0, now = 29 * 60_000))
        assertEquals(Door.Pin(sam), door(half, sam, opened = 0, now = 30 * 60_000))
        assertEquals(Door.Open, door(on.with(All.Locks.open, -1), sam, opened = 0, now = 99 * 60_000_000L))
        assertEquals("that is for channels", Door.Pin(sam), door(half.with(All.Locks.channelsOnly, true), sam, opened = 0, now = 1))
    }

    @Test
    fun `nobody locks themselves out`() {
        assertTrue(Door.mayLock(sam))
        assertFalse(Door.mayLock(ada))
        assertFalse(Door.mayLock(mila))
        assertFalse(Door.mayLock(null))
    }
}
