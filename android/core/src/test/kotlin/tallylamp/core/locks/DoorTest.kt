package tallylamp.core.locks

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Profile

class DoorTest {
    private val sam = Profile("sam", "Sam", "adult", "news", hasPin = true)
    private val ada = Profile("ada", "Ada", "adult", "docs", hasPin = false)
    private val mila = Profile("mila", "Mila", "kid", "kids", hasPin = false)
    private val all = listOf(sam, ada, mila)
    private val on = Settings().with(All.Locks.settings, true)
    private fun door(s: Settings, who: Profile?, opened: Long? = null, now: Long = 0, people: List<Profile>? = all, by: Profile? = who, knew: Door.Knew = Door.Knew(pins = true, kid = false)) =
        Door.of(s, who, people, opened?.let { Door.Opened(by!!.id, it) }, now, knew)

    @Test
    fun `it asks only where somebody has chosen that, and only for a PIN there is`() {
        assertEquals(Door.Open, door(Settings(), ada))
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
    fun `a child chooses what is their own, and not how this TV is for everybody`() {
        assertEquals(Door.Own, door(Settings(), mila))
        assertEquals("nor when the house has not said who is here, and it was a child", Door.Own, door(Settings(), null, people = null, knew = Door.Knew(pins = false, kid = true)))
        val was = Settings()
        assertFalse(Door.childMay(was, was.with(All.Remote.upIsNext, false)))
        assertFalse(Door.childMay(was.with(All.ThisTv.corner, true), was))
        assertTrue("how this one movie fills the screen", Door.childMay(was, was.with(All.Picture.shape, PictureShape.ZOOM, "m:the-lantern-1978")))
        assertFalse("how every movie does", Door.childMay(was, was.with(All.Picture.shape, PictureShape.ZOOM)))
    }

    @Test
    fun `it is open for whoever gave the PIN, and not for the next one`() {
        val half = on.with(All.Locks.open, 30)
        assertEquals("a child after a grown-up", Door.GrownUp, door(half, mila, opened = 0, now = 60_000, by = sam))
        val eve = Profile("eve", "Eve", "adult", "film", hasPin = true)
        assertEquals("another grown-up with a PIN gives their own", Door.Pin(eve), door(half, eve, opened = 0, now = 60_000, by = sam, people = all + eve))
        assertEquals(Door.Open, door(half, sam, opened = 0, now = 60_000))
    }

    @Test
    fun `before the house has said who lives here it is not open`() {
        assertEquals(Door.Wait, door(on, null, people = null))
        assertEquals("nobody had a PIN the last time, so nothing was locked", Door.Open, door(on, null, people = null, knew = Door.Knew(pins = false, kid = false)))
        assertEquals("without the lock it does not matter", Door.Open, door(Settings(), null, people = null))
    }

    @Test
    fun `nobody locks themselves out`() {
        assertTrue(Door.mayLock(sam))
        assertFalse(Door.mayLock(ada))
        assertFalse(Door.mayLock(mila))
        assertFalse(Door.mayLock(null))
    }
}
