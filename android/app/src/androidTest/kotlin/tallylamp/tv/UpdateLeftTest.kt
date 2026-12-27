package tallylamp.tv

import android.view.KeyEvent.KEYCODE_HOME
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.tv.box.Updates

/** Home at the box's question whether to put the update in: nobody ever answers it then, and the app must not wait for that. Needs what UpdateTest needs. */
class UpdateLeftTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    private val h = HouseHands.it
    private val tv get() = h.tv
    private fun now() = Hands.onMain { tv.updates.state.value }

    @Test fun homeAtTheQuestion() {
        h.begin()
        Hands.onMain { tv.only(Page.Home) }
        Hands.until("offered", 40_000) { tv.updates.state.value is Updates.State.Offered }
        if (!h.app.packageManager.canRequestPackageInstalls()) return // the first of the two runs
        repeat(2) { n ->
            Hands.onMain { tv.updates.start() }
            Hands.until("the system has it, time ${n + 1}") { tv.updates.state.value is Updates.State.Installing }
            Hands.until("the system asks", 30_000) { h.runner.uiAutomation.rootInActiveWindow?.packageName?.toString().orEmpty().let { it.isNotEmpty() && it != h.app.packageName } }
            Hands.shell("input keyevent $KEYCODE_HOME")
            Thread.sleep(2500)
            h.open()
            Thread.sleep(1500)
            assertTrue("it can be begun again, and not ${now()}", now() is Updates.State.Offered)
        }
        Hands.shot("u-1-offered-again")
    }
}
