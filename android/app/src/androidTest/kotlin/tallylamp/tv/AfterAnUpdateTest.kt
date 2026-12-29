package tallylamp.tv

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.settings.All

/** The box has put the newer version in (app/evening.sh -u): it is that version, and it knows its house and what was chosen. */
class AfterAnUpdateTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test
    fun nothingIsLost() {
        val h = HouseHands.it
        assertEquals("the new one", 2L, androidx.core.content.pm.PackageInfoCompat.getLongVersionCode(h.app.packageManager.getPackageInfo(h.app.packageName, 0)))
        h.open()
        Hands.until("let in as before") { h.tv.hub.value?.boot?.value?.profile?.name == "Sam" }
        assertEquals("as somebody had it", 8, h.tv.settings.now[All.Banner.seconds])
        h.shot("24-after")
    }
}
