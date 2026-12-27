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
        h.goTo(All.ThisTv.wake.label)
        h.ok()
        Hands.sees(tallylamp.tv.settings.PERMISSION)
        h.shot("l-00-allow")
        Hands.focusOn("Open Android settings")
        h.ok()
        Hands.until("the box's own list", 20_000) { !tv.isShown || h.runner.uiAutomation.rootInActiveWindow?.packageName != pack }
        Thread.sleep(1500)
        h.shot("l-01-the-box")
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow") // the one press there that is the box's
        Hands.shell("input keyevent $KEYCODE_BACK")
        Hands.sees("Permission granted", 15_000)
        h.shot("l-02-allowed")
        h.ok()
        Hands.focusOn(All.ThisTv.wake.label)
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
        // A reminder comes meanwhile: its card stands in the lower right corner, and neither lies over the other.
        val at = System.currentTimeMillis() / 1000 + 6
        kotlinx.coroutines.runBlocking {
            assertTrue(h.phone.remind("${b.key}@$at", tallylamp.core.wire.ReminderRequest(b.key, at, "The Loud One", 0)) is Good)
            tv.reminders.looksAgain()
        }
        Hands.until("the card", 40_000) { tv.reminders.card != null }
        h.shot("l-04-busy-and-reminded")
        fun boundsOf(what: String): android.graphics.Rect {
            fun find(n: android.view.accessibility.AccessibilityNodeInfo?): android.view.accessibility.AccessibilityNodeInfo? {
                if (n == null || !n.refresh()) return null
                if (what in (n.text ?: n.contentDescription ?: "")) return n
                return (0 until n.childCount).firstNotNullOfOrNull { find(n.getChild(it)) }
            }
            return android.graphics.Rect().also { checkNotNull(find(h.runner.uiAutomation.rootInActiveWindow)) { "$what is nowhere: ${Hands.words}" }.getBoundsInScreen(it) }
        }
        val said = boundsOf("Up and Down change channels")
        val card = boundsOf("The Loud One starts")
        // The card begins with its padding and the channel's plate, some 96 dp before its words.
        assertTrue("$said lies beside $card", said.right < card.left - 96 * h.app.resources.displayMetrics.density)
        Hands.onMain { tv.reminders.notNow() }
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

    /** What a paused movie came to in the app that was here before: its address had expired while the box slept, it was asked for five times, and then the screen stayed black. */
    @Test
    fun aPausedMovieIsThereAgainWhateverBecameOfItsAddress() {
        fun answers() = kotlinx.coroutines.runBlocking { h.phone.boot() is Good }
        val film = (kotlinx.coroutines.runBlocking { h.phone.browse("films", mapOf("sort" to "title")) } as Good).value.cards.first { "4K" !in it.badges }
        Hands.onMain { tv.watch(film) }
        h.plays("a movie", film.key)
        Hands.onMain { h.hub.tuner.seek(h.state.place.duration * 0.6) }
        Hands.until("it plays there") { h.state.phase == Phase.PLAYING && h.state.place.at > 5 && !tv.player.state.value.seeking }
        Thread.sleep(2000)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("it stands") { h.state.phase == Phase.PAUSED }
        val at = h.state.place.at
        val first = h.state.session!!.id

        // The box goes to sleep, and the house is started anew meanwhile: nothing of what was open is left there.
        sleeps()
        Hands.anewTheHouse(::answers)
        Hands.shell("input keyevent $KEYCODE_WAKEUP")
        Thread.sleep(700)
        h.shot("l-08-on-the-way-back")
        Hands.until("its picture is there, and stands", 30_000) { h.state.phase == Phase.PAUSED && tv.player.state.value.let { !it.old && it.times.picture >= 0 } }
        h.shot("l-09-as-it-was")
        assertTrue("another session", h.state.session!!.id != first)
        assertEquals(at, h.state.place.at, 2.0)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        h.plays("one press, and it goes on", film.key)
        assertEquals(at, h.state.place.at, 6.0)

        // Nobody has told the app of anything: it stands in front of them, and the house has forgotten it.
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Hands.until("it stands") { h.state.phase == Phase.PAUSED }
        val then = h.state.place.at
        Hands.anewTheHouse(::answers)
        Thread.sleep(8000) // a beat has heard about it by now
        assertEquals("nothing to read about it, nothing black", Phase.PAUSED, h.state.phase)
        assertTrue("the picture stands", Hands.colors(h.shot("l-10-forgotten"), 0.1, 0.1, 0.9, 0.6) > 20)
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        h.plays("and it goes on", film.key)
        assertEquals(then, h.state.place.at, 6.0)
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
            Hands.sees("Enter Sam's PIN")
            Hands.focusOn("1")
            Hands.press(KEYCODE_9, KEYCODE_9, KEYCODE_9, KEYCODE_9)
            Hands.focusOn("Done") // digits of the remote leave only OK to press
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.sees("Incorrect PIN") // although he was here before, and the house knows him
            Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8)
            Hands.focusOn("Done")
            Hands.press(KEYCODE_DPAD_CENTER)
            Hands.until("in") { !tv.pages.top.gate }
        } finally {
            kotlinx.coroutines.runBlocking { h.phone.savePerson(sam.id, tallylamp.core.wire.ProfileRequest("Sam", "adult", pin = "")) }
        }
    }
}
