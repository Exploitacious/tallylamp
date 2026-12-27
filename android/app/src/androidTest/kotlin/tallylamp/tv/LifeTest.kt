package tallylamp.tv

import android.app.ActivityManager
import android.content.Intent
import android.view.KeyEvent.*
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.tv.box.Starts
import tallylamp.tv.box.WakeWatch

/** How the app comes and goes by itself, with the box's leave and without it (app/evening.sh tallylamp.tv.LifeTest). That it comes with a real start of the box is tried by app/evening.sh -r. */
class LifeTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val pack get() = h.app.packageName

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begin() {
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW default")
        h.begin()
        Hands.onMain { tv.settings.change { Settings() }; tv.only(Page.Home) }
        Thread.sleep(300)
    }

    @After
    fun end() {
        Hands.onMain { tv.settings.change { Settings() } }
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW default")
    }

    @Suppress("DEPRECATION") // of others it tells nothing any more, and of our own all there is
    private fun watches() = h.app.getSystemService(ActivityManager::class.java).getRunningServices(50).any { it.service.className == WakeWatch::class.java.name }

    private fun sleeps() {
        Hands.shell("input keyevent $KEYCODE_SLEEP")
        Hands.until("dark") { !h.app.getSystemService(android.os.PowerManager::class.java).isInteractive }
        Thread.sleep(1500)
    }

    @Test
    fun theBoxHasToAllowItAndThePageSaysHow() {
        Hands.onMain { tv.open(Page.Settings("THIS_TV")) }
        Hands.focusOn("This TV")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.goTo("Open when the box wakes up")
        h.ok()
        Hands.sees("This TV has to allow it first")
        h.shot("l-00-allow")
        Hands.focusOn("Open that list")
        h.ok()
        Hands.until("the box's own list", 20_000) { !tv.isShown || h.runner.uiAutomation.rootInActiveWindow?.packageName != pack }
        Thread.sleep(1500)
        h.shot("l-01-the-box")
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow") // the one press there that is the box's
        Hands.shell("input keyevent $KEYCODE_BACK")
        Hands.sees("This TV allows it", 15_000)
        h.shot("l-02-allowed")
        h.ok()
        Hands.focusOn("Open when the box wakes up")
        assertTrue(tv.settings.now[All.ThisTv.wake])
    }

    @Test
    fun itComesAsTheBoxWakesOnlyWhenChosen() {
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        h.home()
        sleeps()
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        Thread.sleep(5000)
        assertFalse("nobody has asked for it", tv.isShown)
        assertFalse(watches())

        Hands.onMain { tv.settings.choose(All.ThisTv.wake, true) }
        h.open() // as somebody has the app open while they choose this
        Hands.until("something waits for the box to wake up") { watches() }
        h.home()
        sleeps()
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        Hands.until("the app, and not the box's home", 20_000) { tv.isShown }
        Thread.sleep(2500)
        h.shot("l-03-awake")
        Hands.onMain { tv.settings.choose(All.ThisTv.wake, false) }
        Hands.until("and nothing stays behind when nobody wants it any more") { !watches() }
    }

    @Test
    fun itComesWithTheBoxAndTakesNoLineThatSomebodyHas() {
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        val (a, b) = h.channels
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        h.home()
        // Somebody else has turned something on meanwhile.
        val theirs = kotlinx.coroutines.runBlocking {
            for (i in 0 until 100) if ((h.phone.line() as? Good)?.value?.state == "free") break else kotlinx.coroutines.delay(100)
            val boxes = tv.probe.caps(tallylamp.player.SoundOut.PASS)
            val on = h.phone.play(tallylamp.core.wire.PlayRequest(target = tallylamp.core.wire.Target(b.key), quality = "original", caps = boxes), kotlin.time.Duration.parse("20s"))
            assertTrue("$on", on is tallylamp.core.house.PlayAnswer.Playing)
            (on as tallylamp.core.house.PlayAnswer.Playing).session.id
        }
        val began = { Hands.onMain { Starts().onReceive(h.app, Intent(Intent.ACTION_BOOT_COMPLETED)) } }
        began()
        Thread.sleep(3000)
        assertFalse("nobody has asked for it", tv.isShown)
        Hands.onMain { tv.settings.choose(All.ThisTv.boot, true); tv.settings.choose(All.ThisTv.asLeft, 0); tv.settings.choose(All.ThisTv.opens, Opens.LAST) }
        began()
        Hands.until("it is there", 20_000) { tv.isShown }
        Hands.until("and leaves the line to who has it", 20_000) { h.state.trouble?.code == "busy" || h.state.question != null }
        h.shot("l-04-busy")
        assertEquals("the phone watches on", b.key, (kotlinx.coroutines.runBlocking { h.phone.line() } as Good).value.card?.key)
        Hands.onMain { h.hub.tuner.dismiss() }
        kotlinx.coroutines.runBlocking { h.phone.end(theirs, null) }
    }

    @Test
    fun theStartIsWhatSomebodyChose() {
        val (a, b) = h.channels
        fun again(how: Settings.() -> Settings) {
            h.home()
            Hands.onMain { tv.settings.change { it.with(All.ThisTv.asLeft, 0).how() } }
            h.open()
        }
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        again { with(All.ThisTv.opens, Opens.HOME) }
        Hands.until("Home") { tv.pages.top == Page.Home }
        again { with(All.ThisTv.opens, Opens.CHANNEL).with(All.ThisTv.channel, b.key) }
        h.plays("that channel, always", b.key)
        val film = (kotlinx.coroutines.runBlocking { h.phone.browse("films", mapOf("sort" to "title")) } as Good).value.cards.first { "4K" !in it.badges }
        Hands.onMain { tv.watch(film) }
        h.plays("a movie", film.key)
        again { with(All.ThisTv.opens, Opens.HOME) }
        Hands.until("Home, where the movie is the first thing") { tv.pages.top == Page.Home }
        again { with(All.ThisTv.opens, Opens.LAST) }
        Hands.until("the movie goes before the last channel") { tv.pages.top == Page.Watching && (h.state.card?.key == film.key || h.state.left?.key == film.key) }
        assertTrue(h.state.phase != Phase.FAILED)
    }

    @Test
    fun homeKeepsThePictureInACornerWhenSomebodyWantsThat() {
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(h.channels[0]) }
        h.plays("a channel", h.channels[0].key)
        Hands.shell("input keyevent $KEYCODE_HOME")
        Thread.sleep(3000)
        h.shot("l-05-corner")
        val shown = tv.player.state.value.picture.shown
        Thread.sleep(1500)
        assertTrue("it goes on: $shown", tv.isShown && tv.player.state.value.picture.shown > shown + 5)
        h.open()
        Thread.sleep(1500)
        h.shot("l-06-large-again")
        assertEquals(Phase.PLAYING, h.state.phase)
    }

    @Test
    fun whoIsWatchingIsAskedAtEveryStartAndThePinIsReallyChecked() {
        val sam = h.hub.boot.value!!.profile!!
        kotlinx.coroutines.runBlocking { assertTrue(h.phone.savePerson(sam.id, tallylamp.core.wire.ProfileRequest("Sam", "adult", pin = "2468")) is Good) }
        try {
            Hands.until("he has a PIN") { h.hub.boot.value!!.profile!!.hasPin }
            Hands.onMain { tv.settings.choose(All.Locks.ask, true); tv.settings.choose(All.ThisTv.asLeft, 0) }
            h.home()
            h.open()
            Hands.sees("Who's watching?")
            Hands.focusOn("Sam")
            h.shot("l-07-who")
            h.ok()
            Hands.sees("PIN of Sam")
            Hands.focusOn("1")
            Hands.press(KEYCODE_9, KEYCODE_9, KEYCODE_9, KEYCODE_9)
            Hands.focusOn("Done") // digits of the remote leave only OK to press
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.sees("That PIN isn't right") // although he was here before, and the house knows him
            Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8)
            Hands.focusOn("Done")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("in") { !tv.pages.top.gate }
        } finally {
            kotlinx.coroutines.runBlocking { h.phone.savePerson(sam.id, tallylamp.core.wire.ProfileRequest("Sam", "adult", pin = "")) }
        }
    }
}
