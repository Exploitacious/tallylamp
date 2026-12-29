package tallylamp.tv.settings

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.AppOffer
import tallylamp.tv.box.Updates

/** What the line "TV app version" says while there is a newer app. */
class AppVersionTest {
    private val app = AppOffer(versionName = "0.2.0", versionCode = 2, size = 1, sha256 = "")

    @Test
    fun `it says that an update is on its way only while it is`() {
        assertEquals("Version 0.2.0 available", appVersion(Updates.State.Offered(app, must = false)))
        assertEquals("Updating", appVersion(Updates.State.Fetching(app, 0.5f)))
        assertEquals("Updating", appVersion(Updates.State.Installing(app)))
        // Waiting for Android's leave, or after a failure, nothing is on its way.
        assertEquals("Permission required", appVersion(Updates.State.NotAllowed(app)))
        assertEquals("Update failed", appVersion(Updates.State.Failed(app, "no room")))
    }
}
