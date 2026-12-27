package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.util.Log
import android.view.KeyEvent.*
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.wire.ProfileRequest
import tallylamp.tv.box.tv

/**
 * The lock on the settings over several processes: the first puts it on and is ended while the pad stands there, the others are what comes up, with a network and without one. Run by app/evening.sh -l.
 */
class DoorTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test fun a_locks() {
        val h = HouseHands.it
        h.begin()
        val sam = h.hub.boot.value!!.profile!!
        runBlocking { assertTrue(h.phone.savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "2468")) is Good) }
        Hands.until("he has a PIN") { h.hub.boot.value!!.profile!!.hasPin }
        Hands.onMain { h.tv.settings.change { Settings() }; h.tv.only(Page.Home) }
        runBlocking { assertTrue(h.phone.saveLocks(h.hub.boot.value!!.screen!!.id, tallylamp.core.wire.LockRules(0, false, true)) is Good) }
        Hands.until("the box remembers it") { h.tv.known.locked }
        Hands.onMain { h.tv.open(Page.Settings()) }
        Hands.sees("Settings are locked")
        Hands.shot("d-1-locked")
        h.home()
        Thread.sleep(3000)
    }

    private fun comes(name: String) {
        val app: Context = InstrumentationRegistry.getInstrumentation().targetContext
        val tv = Hands.onMain { app.tv }
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("in front") { tv.isShown }
        Thread.sleep(6000)
        Hands.shot(name)
        val w = Hands.words
        Log.i("Holds", "$name: top=${tv.pages.top} locked=${tv.known.locked} boot=${tv.hub.value?.boot?.value?.state} words=${w.take(400)}")
        if (tv.pages.top !is Page.Settings) {
            Hands.onMain { tv.open(Page.Settings()) }
            Thread.sleep(2000)
        }
        assertFalse("the settings are locked, and this stands there: ${Hands.words.take(300)}", All.ThisTv.opens.label in Hands.words || tallylamp.core.settings.Group.THIS_TV.label in Hands.words)
    }

    @Test fun b_comesBack() = comes("d-2-after-a-restart")
    @Test fun c_comesBackWithoutANetwork() = comes("d-3-without-a-network")
}
