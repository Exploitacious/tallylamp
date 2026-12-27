package tallylamp.tv

import android.content.Context
import android.content.Intent
import android.os.SystemClock
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.settings.All
import tallylamp.core.settings.Theme
import tallylamp.core.tune.Phase
import tallylamp.tv.box.tv

/** The morning after [EveningTest], in a process that has just begun (app/evening.sh starts it anew): the last channel is on before anybody has pressed anything. */
class MorningTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test
    fun itComesUpOnTheLastChannel() {
        val app: Context = InstrumentationRegistry.getInstrumentation().targetContext
        val began = SystemClock.elapsedRealtime()
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        val tv = Hands.onMain { app.tv }
        Hands.until("the last channel", 60_000) { tv.hub.value?.tuner?.state?.value?.phase == Phase.PLAYING && tv.player.state.value.picture.shown > 5 }
        println("the picture was there after ${SystemClock.elapsedRealtime() - began} ms, of which ${tv.player.state.value.times.picture} ms were the player's")
        Hands.shot("40-morning")
        assertEquals("full, and nothing lies over it", Pages(Page.Watching), tv.pages)
        assertEquals("channel", tv.hub.value!!.tuner.state.value.session!!.kind)
        assertEquals("as they had it", Theme.BLACK, tv.settings.now[All.Look.theme])
        Hands.until("the house says who it is") { tv.hub.value!!.boot.value?.profile?.name == "Ada" }
    }
}
