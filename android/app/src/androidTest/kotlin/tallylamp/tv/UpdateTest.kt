package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.view.KeyEvent.KEYCODE_DPAD_CENTER
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.tv.box.Updates
import tallylamp.tv.box.tv

/** The house has a newer app (app/evening.sh -u): it is offered, fetched, checked and handed to the system, whose question ends what a test can press. */
class UpdateTest {
    private val runner = InstrumentationRegistry.getInstrumentation()
    private val app: Context = runner.targetContext

    @Test
    fun anUpdateGoesAsFarAsTheSystemsQuestion() {
        val tv = Hands.onMain { app.tv }
        HouseHands.it.begin() // it comes to somebody who lives here, and nothing of theirs may be lost by it
        Hands.onMain {
            tv.settings.choose(All.Banner.seconds, 8)
            tv.open(tallylamp.core.pages.Page.Home)
        }
        Hands.sees("There is a new version of Tallylamp", 40_000)
        Hands.shot("20-update")
        Hands.focusOn("Update")
        Hands.press(KEYCODE_DPAD_CENTER)
        if (!app.packageManager.canRequestPackageInstalls()) { // the first of the two runs
            Hands.sees("This TV has to allow it first")
            Hands.focusOn("Open that list")
            Hands.shot("21-not-allowed")
            return
        }
        Hands.until("it is here and is what the house said, and the system has it") { tv.updates.state.value is Updates.State.Installing }
        Hands.until("the system asks", 30_000) { runner.uiAutomation.rootInActiveWindow?.packageName?.toString().orEmpty().let { it.isNotEmpty() && it != app.packageName } }
        Hands.shot("22-the-system-asks")
        assertEquals("version 2 of the same app", 2L, (tv.updates.state.value as Updates.State.Installing).app.versionCode)
    }
}
