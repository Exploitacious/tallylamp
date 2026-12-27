package tallylamp.core.locks

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.wire.Locks
import tallylamp.core.wire.Profile

class DoorTest {
    private val sam = Profile("sam", "Sam", "adult", "news", hasPin = true)
    private val ada = Profile("ada", "Ada", "adult", "docs", hasPin = false)
    private val mila = Profile("mila", "Mila", "kid", "kids", hasPin = false)
    private val knew = Door.Knew(locked = true, kid = false)
    private fun locks(settings: Boolean = true, door: Boolean = false, pin: Boolean = true, minutes: Int = 0) = Locks(minutes = minutes, start = false, settings = settings, asks = true, door = door || !settings, pin = pin)

    @Test
    fun `it asks only where somebody has chosen that, and only for a PIN there is`() {
        assertEquals(Door.Open, Door.of(ada, locks(settings = false), knew))
        assertEquals(Door.Pin, Door.of(sam, locks(), knew))
        assertEquals("any grown-up's PIN opens it, so one without a PIN can ask for one", Door.Pin, Door.of(ada, locks(), knew))
        assertEquals("a child's changes the house takes from nobody", Door.GrownUp, Door.of(mila, locks(), knew))
        assertEquals("also behind an open door", Door.GrownUp, Door.of(mila, locks(door = true), knew))
        assertEquals("when the last PIN was taken off, nobody is locked out", Door.Open, Door.of(ada, locks(pin = false), knew))
        assertEquals("the house has seen a PIN a moment ago", Door.Open, Door.of(sam, locks(door = true), knew))
    }

    @Test
    fun `before the house has said how it stands it is not open`() {
        assertEquals(Door.Wait, Door.of(null, null, knew))
        assertEquals("nothing was locked the last time", Door.Open, Door.of(null, null, Door.Knew(locked = false, kid = false)))
        assertEquals("and it was a child", Door.Own, Door.of(null, null, Door.Knew(locked = false, kid = true)))
    }

    @Test
    fun `it closes behind whoever leaves, where a PIN is good for one thing or for channels alone`() {
        assertTrue(Door.closesBehind(locks(minutes = 0), channelsOnly = false))
        assertFalse(Door.closesBehind(locks(minutes = 30), channelsOnly = false))
        assertTrue(Door.closesBehind(locks(minutes = 30), channelsOnly = true))
        assertFalse("there is no door", Door.closesBehind(locks(settings = false), channelsOnly = true))
    }

    @Test
    fun `a child chooses what is their own, and not how this TV is for everybody`() {
        assertEquals(Door.Own, Door.of(mila, locks(settings = false), knew))
        val was = Settings()
        assertFalse(Door.childMay(was, was.with(All.Remote.upIsNext, false)))
        assertFalse(Door.childMay(was.with(All.ThisTv.corner, true), was))
        assertTrue("how this one movie fills the screen", Door.childMay(was, was.with(All.Picture.shape, PictureShape.ZOOM, "m:the-lantern-1978")))
        assertFalse("how every movie does", Door.childMay(was, was.with(All.Picture.shape, PictureShape.ZOOM)))
    }

    @Test
    fun `nobody locks what nobody could open`() {
        assertTrue(Door.mayLock(sam, locks()))
        assertTrue("another grown-up here has a PIN", Door.mayLock(ada, locks()))
        assertFalse(Door.mayLock(ada, locks(pin = false)))
        assertFalse(Door.mayLock(mila, locks()))
        assertFalse(Door.mayLock(null, null))
    }
}
