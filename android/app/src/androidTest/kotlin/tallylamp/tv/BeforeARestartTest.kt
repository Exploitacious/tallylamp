package tallylamp.tv

import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.core.settings.All

/** Somebody wants the app to be there when the box has started. app/evening.sh -r starts the box anew after this, and looks. */
class BeforeARestartTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test
    fun itIsChosen() {
        val h = HouseHands.it
        Hands.shell("appops set ${h.app.packageName} SYSTEM_ALERT_WINDOW allow")
        h.begin()
        Hands.onMain {
            h.tv.settings.choose(All.ThisTv.boot, true)
            h.tv.open(Page.Home)
        }
        Thread.sleep(2000) // it is written down
        h.home()
    }
}
