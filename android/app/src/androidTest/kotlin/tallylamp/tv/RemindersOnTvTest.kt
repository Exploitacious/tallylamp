package tallylamp.tv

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
import tallylamp.core.settings.Then
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.ReminderRequest

/** Reminders on the box: over what plays, over another app, out of sleep, and what the TV does by itself (app/evening.sh tallylamp.tv.RemindersOnTvTest). */
class RemindersOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val pack get() = h.app.packageName

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begin() {
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        h.begin()
        Hands.onMain { tv.settings.change { Settings().with(All.Recordings.seconds, 20) } }
        runBlocking { (h.phone.reminders() as Good).value.forEach { h.phone.forgetReminder(it.key) } }
        Hands.onMain { tv.only(Page.Home) }
    }

    @After
    fun end() {
        Hands.onMain { tv.settings.change { Settings() } }
    }

    /** Where words stand on the screen, in any window there is: the card's own lies over another app's. */
    private fun boundsOf(what: String): android.graphics.Rect? {
        fun find(n: android.view.accessibility.AccessibilityNodeInfo?): android.view.accessibility.AccessibilityNodeInfo? {
            if (n == null || !n.refresh()) return null
            if (what in (n.text ?: n.contentDescription ?: "")) return n
            return (0 until n.childCount).firstNotNullOfOrNull { find(n.getChild(it)) }
        }
        val eyes = h.runner.uiAutomation
        eyes.serviceInfo = eyes.serviceInfo.apply { flags = flags or android.accessibilityservice.AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS }
        return eyes.windows.firstNotNullOfOrNull { find(it.root) }?.let { n -> android.graphics.Rect().also(n::getBoundsInScreen) }
    }

    /** Where the small picture stands that Android keeps in a corner, as the system has it: the test's eyes are not given that window. */
    private fun corner(): android.graphics.Rect {
        val all = Hands.shell("dumpsys activity activities")
        check("mode=pinned" in all) { "no window in a corner" }
        val at = checkNotNull(Regex("""mBounds=Rect\((\d+), (\d+) - (\d+), (\d+)\)""").find(all.substringAfter("mode=pinned"))) { "no place of the corner window" }.groupValues.drop(1).map { it.toInt() }
        return android.graphics.Rect(at[0], at[1], at[2], at[3])
    }

    /** Somebody adds it on a phone: it begins in [secs] seconds, and is told [before] minutes before that. */
    private fun remind(c: Card, title: String, secs: Long, before: Int = 0): String {
        val start = System.currentTimeMillis() / 1000 + secs
        runBlocking { assertTrue(h.phone.remind("${c.key}@$start", ReminderRequest(c.key, start, title, before)) is Good) }
        return "${c.key}@$start"
    }

    @Test
    fun overWhatPlaysNothingIsTakenAndOneMorePressWatches() {
        val (a, b) = h.channels
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        remind(b, "The Harbor Game", 90, before = 1)
        Hands.until("the card", 60_000) { tv.reminders.card != null }
        Hands.sees("The Harbor Game starts in")
        h.shot("m-00-over-the-picture")
        assertFalse("it takes nothing by itself", tv.corner.entered)
        h.ok() // may have been meant for something else
        Hands.until("it leads to the card") { tv.corner.entered }
        Hands.focusOn("Watch")
        h.shot("m-01-entered")
        assertEquals("and changes nothing", a.key, h.state.session?.key)
        h.goTo("Remind at start", KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.until("gone for now") { tv.reminders.card == null }
        Hands.until("and there again as it begins", 90_000) { tv.reminders.card != null }
        Hands.sees("The Harbor Game starts now")
        h.shot("m-02-begins")
        Hands.press(KEYCODE_DPAD_DOWN)
        Hands.focusOn("Watch")
        h.ok()
        h.plays("the channel somebody was reminded of", b.key)
        Thread.sleep(1500)
        assertTrue("once", tv.reminders.card == null)
    }

    @Test
    fun backSendsItAwayAndOnAPageTheArrowsLeadThere() {
        Hands.onMain { tv.settings.choose(All.Recordings.seconds, 120) } // a busy machine needs longer for these presses than a card stays
        val (a, b) = h.channels
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        remind(b, "A Very Long Name of a Documentary About the Lighthouses of the Northern Coast", 4)
        Hands.until("the card", 30_000) { tv.reminders.card != null }
        h.shot("m-03-long-name")
        h.back()
        Hands.until("Back closes it") { tv.reminders.card == null }
        assertEquals("and nothing else", Page.Watching, tv.pages.top)
        Hands.onMain { tv.open(Page.Settings()) }
        Hands.focusOn("This TV")
        remind(b, "Evening Song", 5)
        Hands.until("another one", 30_000) { tv.reminders.card != null }
        Hands.sees("Evening Song starts now")
        h.shot("m-04-on-a-page")
        assertTrue("focus stays where it was: ${Hands.focused}", "This TV" in Hands.focused)
        Hands.press(KEYCODE_DPAD_RIGHT)
        assertFalse("into the choices first", tv.corner.entered)
        h.goTo("Watch", KEYCODE_DPAD_RIGHT, 3)
        h.goTo("Dismiss", KEYCODE_DPAD_RIGHT, 3)
        h.ok()
        Hands.until("gone") { tv.reminders.card == null }
        Thread.sleep(300)
        assertTrue("back where they were: ${Hands.focused}", "Watch" !in Hands.focused && Hands.focused.isNotBlank())
        assertEquals(a.key, h.state.session?.key)
    }

    @Test
    fun byItselfTheChannelChangesAsItBegins() {
        val (a, b) = h.channels
        Hands.onMain { tv.settings.choose(All.Recordings.then, Then.SWITCH); tv.settings.choose(All.Recordings.seconds, 10) }
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        remind(b, "The Harbor Game", 5)
        Hands.until("the card", 30_000) { tv.reminders.card != null }
        Hands.sees("The TV switches to it automatically")
        h.shot("m-05-by-itself")
        h.plays("nobody said no", b.key)
    }

    @Test
    fun overAnotherApp() {
        val b = h.channels[1]
        h.home() // the box's own launcher is an app like any other
        remind(b, "The Harbor Game", 8)
        runBlocking { tv.reminders.looksAgain() } // what the box does every half hour
        Hands.until("the card", 40_000) { tv.reminders.card != null }
        Thread.sleep(1600) // for a moment the keys stay with the other app
        h.shot("m-06-over-another-app")
        assertFalse("the app stays behind", tv.isShown)
        h.ok()
        Hands.until("it comes to the front") { tv.isShown }
        h.plays("on that channel", b.key)
        assertEquals(Page.Watching, tv.pages.top)
        h.shot("m-07-and-watch")
    }

    @Test
    fun aSleepingBoxIsWokenOnlyWhenSomebodyWantsThat() {
        val b = h.channels[1]
        h.home()
        Hands.shell("input keyevent $KEYCODE_SLEEP")
        Hands.until("dark") { !h.app.getSystemService(android.os.PowerManager::class.java).isInteractive }
        remind(b, "The Quiet One", 6)
        runBlocking { tv.reminders.looksAgain() }
        Thread.sleep(12_000)
        assertFalse("it sleeps on", h.app.getSystemService(android.os.PowerManager::class.java).isInteractive)
        Hands.onMain { tv.settings.choose(All.Recordings.wake, true) }
        runBlocking { (h.phone.reminders() as Good).value.forEach { h.phone.forgetReminder(it.key) } }
        Hands.onMain { tv.reminders.notNow() }
        remind(b, "The Loud One", 8)
        runBlocking { tv.reminders.looksAgain() }
        Hands.until("awake", 40_000) { h.app.getSystemService(android.os.PowerManager::class.java).isInteractive }
        Hands.until("and says why", 20_000) { tv.reminders.card != null }
        h.shot("m-08-woken")
        Hands.onMain { tv.reminders.notNow() }
        assertTrue(h.state.phase != Phase.PLAYING)
    }

    @Test
    fun withThePictureInACornerAndNoLeaveToLieOverItTheBoxSaysIt() {
        val (a, b) = h.channels
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(a) }
        h.plays("a channel", a.key)
        Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW ignore")
        val said = java.util.concurrent.ConcurrentLinkedQueue<String>()
        h.runner.uiAutomation.setOnAccessibilityEventListener { e -> if (e.eventType == android.view.accessibility.AccessibilityEvent.TYPE_NOTIFICATION_STATE_CHANGED) said += e.text.joinToString(" ") }
        try {
            Hands.shell("input keyevent $KEYCODE_HOME")
            Hands.until("the picture is in the corner") { tv.inCorner }
            remind(b, "The Harbor Game", 8)
            runBlocking { tv.reminders.looksAgain() }
            Hands.until("the box's own line", 40_000) { said.any { "The Harbor Game" in it } }
            assertTrue("and no card inside the corner", tv.reminders.card == null)
        } finally {
            h.runner.uiAutomation.setOnAccessibilityEventListener(null)
            Hands.shell("appops set $pack SYSTEM_ALERT_WINDOW allow")
        }
    }

    @Test
    fun withThePictureInACornerTheCardStandsOverTheOtherApp() {
        val (a, b) = h.channels
        Hands.onMain { tv.settings.choose(All.ThisTv.corner, true); tv.watch(a) }
        h.plays("a channel", a.key)
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the picture is in the corner") { tv.inCorner }
        remind(b, "The Harbor Game", 8)
        runBlocking { tv.reminders.looksAgain() }
        Hands.until("the card", 40_000) { tv.reminders.card != null }
        Thread.sleep(1600) // for a moment the keys stay with the other app
        h.shot("m-09-over-the-corner")
        // In full, as over any other app: its words and both of its answers, and not a card as narrow as the corner.
        val screen = h.app.resources.displayMetrics
        for (word in listOf("The Harbor Game starts", "Watch", "Dismiss")) {
            val at = boundsOf(word)
            assertTrue("\"$word\" is there to be read: $at, in ${Hands.words}", at != null && at.width() > 0 && at.height() > 0)
        }
        val title = boundsOf("The Harbor Game starts")!!
        assertTrue("the card is as wide as ever: $title", title.width() > 368 * screen.density / 3)
        // And it does not hide what somebody has put in the corner.
        val small = corner()
        val card = android.graphics.Rect(title).apply { union(boundsOf("Dismiss")!!) }
        assertFalse("the card $card lies on the small picture $small", android.graphics.Rect.intersects(card, small))
        h.ok() // in our own window, under the other app, nobody would see it and no key would reach it
        Hands.until("it comes to the whole screen") { tv.isShown && !tv.inCorner }
        h.plays("on that channel", b.key)
        assertEquals(Page.Watching, tv.pages.top)
    }
}
