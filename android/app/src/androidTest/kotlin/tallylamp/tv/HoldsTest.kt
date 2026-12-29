package tallylamp.tv

import android.content.Intent
import android.util.Log
import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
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
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Phase
import tallylamp.core.wire.ProfileRequest
import tallylamp.tv.box.WakeWatch

/**
 * What has to hold whatever else happens on the box: nobody gets past the question who is watching but by its answer, the line goes back when the app is left in whatever way, and what was said to be
 * gone is gone. Each of these was broken once.
 */
class HoldsTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val pack get() = h.app.packageName

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun say(s: String) = Log.i("Holds", s).let { }

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { tv.settings.change { Settings() }; tv.only(Page.Home) }
        Thread.sleep(300)
    }

    @After
    fun end() {
        Hands.onMain { tv.settings.change { Settings() } }
    }

    private fun lineNow() = (runBlocking { h.phone.line() } as Good).value

    private fun <T> withPin(what: () -> T): T {
        val sam = h.hub.boot.value!!.profile!!
        runBlocking { assertTrue(h.phone.savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "2468")) is Good) }
        try {
            Hands.until("he has a PIN") { h.hub.boot.value!!.profile!!.hasPin }
            return what()
        } finally {
            runBlocking { h.phone.savePerson(sam.id, ProfileRequest("Sam", "adult", pin = "")) }
        }
    }

    private fun atTheGate(what: () -> Unit) = withPin {
        val a = h.channels[0]
        dump("before the gate")
        Hands.onMain { tv.watch(a) }
        try { h.plays("a channel", a.key) } catch (e: Throwable) { dump("did not play"); throw e }
        Hands.onMain { tv.settings.choose(All.Locks.ask, true); tv.settings.choose(All.ThisTv.asLeft, 0) }
        h.home()
        h.open()
        Hands.sees("Who's watching?")
        Thread.sleep(1500)
        assertEquals("nothing plays yet", null, h.state.session)
        what()
    }

    @Test fun gate_playKey() = atTheGate {
        Hands.press(KEYCODE_MEDIA_PLAY_PAUSE)
        Thread.sleep(6000)
        Hands.shot("b-gate-play")
        say("play at the gate: ${h.state.phase} ${h.state.session?.key} top=${tv.pages.top}")
        assertEquals("nobody said who they are, and it plays", null, h.state.session)
    }

    @Test fun gate_guideKey() = atTheGate {
        Hands.press(KEYCODE_GUIDE)
        Thread.sleep(1500)
        Hands.shot("b-gate-guide")
        say("guide at the gate: top=${tv.pages.top}")
        assertTrue("the guide key leads past the PIN: ${tv.pages.top}", tv.pages.top.gate)
    }

    @Test fun gate_searchKey() = atTheGate {
        Hands.press(KEYCODE_SEARCH)
        Thread.sleep(1500)
        Hands.shot("b-gate-search")
        assertTrue("the search key leads past the PIN: ${tv.pages.top}", tv.pages.top.gate)
    }

    /** The disk is full: what the house gives this TV cannot be written down. It goes on with it all the same, and says that it will not remember. */
    @Test fun aBoxWithoutRoomGoesOn() {
        val part = java.io.File(h.app.noBackupFilesDir, "tallylamp/sign-in.part")
        part.delete()
        part.mkdirs() // nothing can be written where a directory is
        try {
            Hands.onMain { h.hub.came(h.hub.boot.value!!.copy(state = "signed-out", profile = null)) }
            Hands.until("it has to be let in") { tv.pages.top == Page.Pairing }
            assertFalse("and does not think that it is", tv.files.signedIn)
            h.begin()
            assertTrue("it is in", tv.files.signedIn)
            Hands.sees("its storage is full")
            Hands.shot("b-no-room")
            Hands.onMain { tv.watch(h.channels[0]) }
            h.plays("and plays", h.channels[0].key)
        } finally {
            part.deleteRecursively()
            Hands.onMain { tv.files.cookies.write(tv.files.cookies.read()!!) }
        }
    }

    /** Another app on the box sends whatever it likes, also something nobody here can read. */
    @Test fun anotherAppHasNoSay() {
        val (a, b) = h.channels
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        Hands.shell("am start -n $pack/tallylamp.tv.MainActivity --es tallylamp.tv.OPEN_ON ${b.key} --es tallylamp.tv.OPEN_NAME x --ez tallylamp.tv.BY_ITSELF true")
        Thread.sleep(4000)
        assertEquals("another app on the box has changed the channel", a.key, h.state.session?.key)
        assertTrue(tv.isShown)
    }

    /** What this app has to say to itself goes another way: a reminder over another app that somebody has said yes to. */
    @Test fun itsOwnReminderDoes() {
        val (a, b) = h.channels
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        h.home()
        Hands.onMain { tallylamp.tv.box.InFront.come(h.app, itself = false, on = b) }
        h.plays("the one of the reminder", b.key)
        assertEquals(Page.Watching, tv.pages.top)
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW default")
    }

    @Test fun gate_phone() = atTheGate {
        val me = h.hub.boot.value!!.screen!!.id
        say("${runBlocking { h.phone.command(me, tallylamp.core.wire.Command(`do` = "play", target = tallylamp.core.wire.Target(h.channels[1].key))) }}")
        Thread.sleep(5000)
        say("phone at the gate: top=${tv.pages.top} ${h.state.phase}")
        assertTrue("${tv.pages.top}", tv.pages.top.gate)
    }

    @Test fun oneGoesAsAnotherComes() {
        val a = h.channels[0]
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        // Back twice, and the app's tile at once.
        Hands.onMain { tv.leave() }
        h.app.startActivity(Intent(h.app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Thread.sleep(15_000)
        Hands.shot("b-again")
        val front = Hands.shell("dumpsys activity activities").lines().firstOrNull { "mResumedActivity" in it }.orEmpty()
        say("in front: $front; isShown=${tv.isShown} remote=${tv.remote != null} phase=${h.state.phase} glass=${tv.player.glass != null}")
        val shown = tv.isShown
        val remote = tv.remote != null
        Hands.onMain { tv.watch(h.channels[1]) }
        Thread.sleep(8000)
        say("asked again: phase=${h.state.phase} line=${lineNow().state}")
        Hands.shell("input keyevent $KEYCODE_HOME")
        Thread.sleep(8000)
        val l = lineNow()
        say("after Home: line=${l.state} ${l.card?.key} phase=${h.state.phase} isShown=${tv.isShown}")
        assertTrue("it is in front ($front), and says shown=$shown remote=$remote; after Home the line is ${l.state}", shown && remote && l.state == "free")
    }

    @Test fun cornerIsClosed() {
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(h.channels[0]) }
        h.plays("a channel", h.channels[0].key)
        Hands.shell("input keyevent $KEYCODE_HOME")
        Thread.sleep(3000)
        say("corner: " + Hands.shell("am stack list").lines().filter { "pinned" in it || "Stack id" in it }.joinToString(" / "))
        val id = Hands.shell("am stack list").split("Stack id=").firstOrNull { "WindowingMode=pinned" in it }?.substringBefore(' ')
        say("pinned: $id")
        Hands.shell("am stack remove $id")
        Thread.sleep(6000)
        val l = lineNow()
        say("closed: shown=${tv.isShown} line=${l.state} phase=${h.state.phase}")
        assertTrue("shown=${tv.isShown}, line ${l.state}", !tv.isShown && l.state == "free")
    }

    @Test fun cornerIsDestroyed() {
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(h.channels[0]) }
        h.plays("a channel", h.channels[0].key)
        Hands.shell("input keyevent $KEYCODE_HOME")
        Thread.sleep(3000)
        Hands.onMain { tv.leave() } // the box ends the activity in the corner
        Thread.sleep(8000)
        val l = lineNow()
        say("destroyed in the corner: shown=${tv.isShown} line=${l.state} phase=${h.state.phase} glass=${tv.player.glass}")
        assertTrue("shown=${tv.isShown}, line ${l.state}", !tv.isShown && l.state == "free")
    }

    @Test fun undoneAndGone() {
        val ch = h.channels[2]
        val now = System.currentTimeMillis() / 1000
        val r = (runBlocking { h.phone.record(tallylamp.core.wire.RecordRequest(channel = ch.key, start = now + 7200, stop = now + 9000, fromReel = false, title = "Harbor Derby")) } as Good).value
        Hands.until("the TV knows it") { tv.keeping.all.orEmpty().any { it.id == r.id } }
        Hands.onMain { tv.keeping.remove(listOf(r)) }
        Thread.sleep(500)
        Hands.onMain { tv.leave() }
        Hands.until("left") { !tv.isShown }
        Thread.sleep(12_000)
        val there = (runBlocking { h.phone.recordings() } as Good).value.any { it.id == r.id }
        say("a recording taken off, and the app left: still planned=$there")
        runBlocking { h.phone.removeRecording(r.id) }
        assertFalse("\"Canceling the recording\", it said, and it will", there)
    }

    @Test fun wakeSwitchedOnAndOff() {
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        Thread.sleep(1000)
        Hands.shell("logcat -c")
        Hands.onMain { tv.settings.choose(All.ThisTv.wake, true) }
        Thread.sleep(700)
        Hands.onMain { tv.settings.choose(All.ThisTv.wake, false) }
        Thread.sleep(8000)
        // Again, and faster than the other process can begin.
        Hands.onMain { tv.settings.choose(All.ThisTv.wake, true) }
        Thread.sleep(20)
        Hands.onMain { tv.settings.choose(All.ThisTv.wake, false) }
        Thread.sleep(9000)
        val there = Hands.shell("dumpsys activity services $pack")
        assertFalse("the wait for the box goes on though nobody wants it", "WakeWatch" in there)
        val log = Hands.shell("logcat -d -b main,system,crash").lines().filter { "did not then call" in it || "FATAL EXCEPTION" in it || "has crashed" in it || "RemoteServiceException" in it || "waiting for start foreground" in it }
        say("on and off: $log")
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW default")
        assertTrue("$log", log.none { "did not then call" in it || "FATAL" in it })
    }

    private fun dump(what: String) = Hands.onMain {
        val s = h.state
        val p = tv.player.state.value
        say("$what: pages=${tv.pages.all.map { it.id }} shown=${tv.isShown} tuner=${s.phase} card=${s.card?.key} session=${s.session?.id} tuning=${s.tuning?.stage} trouble=${s.trouble?.code} left=${s.left?.key} place=${s.place.at} | player=${p.phase} tag=${p.tag} old=${p.old} wanted=${p.wanted} shown=${p.picture.shown} at=${p.at} trouble=${p.trouble} | standing=${h.hub.standing.value} line=${h.hub.line.value?.state} mine=${h.hub.line.value?.mine}")
    }

    /** The app opens with Home, as somebody chose. A channel is put on, and then they go to another app. */
    @Test fun opensWithHomeAndIsLeft() {
        Hands.onMain { tv.settings.change { it.with(All.ThisTv.opens, tallylamp.core.settings.Opens.HOME).with(All.ThisTv.asLeft, 0) } }
        h.home()
        h.open()
        Hands.until("Home") { tv.pages.top == Page.Home }
        dump("opened with Home")
        val a = h.channels[1]
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        h.home()
        for (n in 1..4) { Thread.sleep(10_000); say("${n * 10} s after Home: line=${lineNow().let { "${it.state} ${it.card?.key} viewers=${it.viewers.map { v -> v.screen }}" }}"); dump("away") }
        assertEquals("the line, 40 s after the app was left", "free", lineNow().state)
    }

    @Test fun undoneAndHome() {
        val ch = h.channels[2]
        val now = System.currentTimeMillis() / 1000
        val r = (runBlocking { h.phone.record(tallylamp.core.wire.RecordRequest(channel = ch.key, start = now + 7200, stop = now + 9000, fromReel = false, title = "Harbor Derby")) } as Good).value
        Hands.until("the TV knows it") { tv.keeping.all.orEmpty().any { it.id == r.id } }
        Hands.onMain { tv.keeping.remove(listOf(r)) }
        Thread.sleep(500)
        h.home()
        Thread.sleep(12_000)
        val there = (runBlocking { h.phone.recordings() } as Good).value.any { it.id == r.id }
        say("a recording taken off, and Home: still planned=$there")
        runBlocking { h.phone.removeRecording(r.id) }
        assertFalse("\"Canceling the recording\", it said, and it will", there)
    }

    @Test fun madeAnewByTheBox() {
        val a = h.channels[1]
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        Hands.onMain { tv.open(Page.Guide) }
        Thread.sleep(1500)
        dump("before")
        Hands.shell("settings put system font_scale 1.15")
        Thread.sleep(8000)
        dump("letters larger")
        Hands.shot("b-anew")
        val ok = h.state.phase == Phase.PLAYING && tv.player.state.value.phase == tallylamp.player.Phase.PLAYING && tv.isShown && tv.pages.top == Page.Guide && tv.remote != null
        Hands.shell("settings put system font_scale 1.0")
        Thread.sleep(6000)
        dump("as before")
        h.home()
        Thread.sleep(5000)
        assertTrue("ok=$ok, line ${lineNow().state}", ok && lineNow().state == "free")
    }

    private fun locksSettings(on: Boolean) {
        kotlinx.coroutines.runBlocking { assertTrue(h.phone.saveLocks(h.hub.boot.value!!.screen!!.id, tallylamp.core.wire.LockRules(0, false, on)) is tallylamp.core.house.Good) }
        Hands.until("the TV knows") { h.hub.boot.value!!.locks!!.settings == on }
    }

    @Test fun pinInThePanel() = withPin {
        Hands.onMain { tv.settings.change { it.with(All.About.keys, true) }; tv.only(Page.Home) }
        locksSettings(true)
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.sees("Settings are locked")
        Hands.press(KEYCODE_2, KEYCODE_4, KEYCODE_6, KEYCODE_8)
        Thread.sleep(500)
        Hands.shot("b-pin-panel")
        val panel = Hands.words.substringAfter("Press a button").substringBefore("Settings are")
        assertFalse("the digits of a PIN stand on the screen: $panel", Regex("KEYCODE_[2468]|, [2468] |(^| )[2468],").containsMatchIn(panel))
        assertTrue(panel, "A digit of a PIN" in panel)
        say("the panel beside the PIN pad: ${Hands.words.substringBefore("Settings are").take(300)} ... ${Hands.words.takeLast(300)}")
        locksSettings(false)
        Hands.onMain { tv.settings.change { Settings() }; tv.only(Page.Home) }
    }

    /** A reminder that is due while the question who is watching stands there. */
    @Test fun gate_reminder() = atTheGate {
        val c = h.channels[3]
        val now = System.currentTimeMillis() / 1000
        runBlocking { h.phone.remind("${c.key}@${now + 40}", tallylamp.core.wire.ReminderRequest(c.key, now + 40, "Harbor Derby", 0)) }
        Hands.until("a card", 70_000) { tv.reminders.card != null }
        Thread.sleep(2500)
        Hands.shot("b-gate-reminder")
        say("at the gate: ${Hands.words.take(300)}")
        assertFalse("it says whose it is and what: ${Hands.words}", "Harbor Derby" in Hands.words)
        Hands.press(KEYCODE_DPAD_DOWN)
        Thread.sleep(700)
        say("focus: ${Hands.focused}")
        Hands.press(KEYCODE_DPAD_CENTER)
        Thread.sleep(3000)
        say("after OK: top=${tv.pages.top} ${h.state.phase} ${h.state.card?.key}")
        assertTrue("a reminder leads past the PIN: ${tv.pages.top}", tv.pages.top.gate && h.state.session == null)
    }

    /** The same, and back after a moment. Who wants to begin at Home is at Home then too, and what they put on from there plays, and ends when the app is left. */
    @Test fun opensWithHomeIsLeftAndComesBack() {
        Hands.onMain { h.hub.tuner.stop() } // on Home with a picture in the corner it would be as it was
        Hands.onMain { tv.settings.change { it.with(All.ThisTv.opens, tallylamp.core.settings.Opens.HOME).with(All.ThisTv.asLeft, 5) } }
        val a = h.channels[1]
        for (n in 1..2) {
            h.home()
            h.open()
            Hands.until("Home, time $n") { tv.pages.top == Page.Home }
            Thread.sleep(1500)
            assertTrue("nothing begins by itself: ${h.state.phase}", h.state.phase == Phase.IDLE)
            Hands.onMain { tv.watch(a) }
            h.plays("a channel", a.key)
        }
        h.home()
        Hands.until("it is given back") { h.state.phase == Phase.IDLE }
        dump("after leaving")
    }
}
