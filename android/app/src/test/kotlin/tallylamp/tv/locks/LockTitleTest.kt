package tallylamp.tv.locks

import org.junit.Assert.assertEquals
import org.junit.Test

class LockTitleTest {
    @Test
    fun `the settings are locked, and one thing is locked`() {
        assertEquals("Settings are locked", LockDesk.titleOf(LockDesk.SETTINGS, "", "Settings"))
        assertEquals("Harbor News is locked", LockDesk.titleOf(LockDesk.SETTINGS, "c:harbor", "Harbor News"))
        assertEquals("Harbor News is locked", LockDesk.titleOf(LockDesk.CHANNELS, "c:harbor", "Harbor News"))
        assertEquals("This needs a PIN", LockDesk.titleOf(LockDesk.SETTINGS, "", ""))
    }
}
