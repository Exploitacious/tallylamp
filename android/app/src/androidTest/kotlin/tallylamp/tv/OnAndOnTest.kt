package tallylamp.tv

import android.os.SystemClock
import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.Program
import tallylamp.core.wire.Target

/** What goes on by itself: the archive across the border of two programs, the picture over other apps, and "Still watching?" from a quarter of an hour on. */
class OnAndOnTest {
    private val tv = Evening.tv
    private val state get() = Evening.state
    private val a by lazy { Evening.channels[0] }

    @get:Rule
    val sees = Hands.WhenItFails()

    @Before
    fun begins() {
        Evening.begins()
        Evening.phoneStops()
    }

    private fun line() = (runBlocking { Evening.phone.line() } as Good).value.card?.key

    /** A program that is over for a while, on a channel with an archive. */
    private fun past(): Pair<Card, Program> = runBlocking {
        val now = System.currentTimeMillis() / 1000
        for (c in Evening.channels) {
            val d = (Evening.hub.client.channel(c.key) as Good).value
            if (d.channel.catchup > 0) d.schedule.lastOrNull { it.e < now - 2400 && it.e - it.s < 4000 }?.let { return@runBlocking c to it }
        }
        error("no channel here has an archive")
    }

    @Test
    fun nobodyWaitsAtTheBorderOfTwoPrograms() {
        val (card, p) = past()
        Hands.onMain { tv.watch(Target(card.key, start = p.e - 50, stop = p.e)) }
        Evening.plays("the end of a program", card.key)
        Evening.alone()
        val first = state.session!!.id
        // From here on the longest time in which no new picture came.
        var shown = 0
        var since = SystemClock.elapsedRealtime()
        var longest = 0L
        var said = ""
        Hands.until("the program after it, by itself", 120_000) {
            val s = tv.player.state.value
            if (s.picture.shown != shown) {
                if (s.at > p.e - 5) longest = maxOf(longest, SystemClock.elapsedRealtime() - since)
                shown = s.picture.shown
                since = SystemClock.elapsedRealtime()
            }
            if (state.tuning != null) said = state.tuning!!.say.ifEmpty { "a word" }
            state.phase == Phase.PLAYING && state.session?.id != first && state.place.at > p.e + 3
        }
        android.util.Log.i("OnAndOn", "at the border of two programs it stood for $longest ms")
        Hands.shot("t01-over-the-border")
        assertEquals("nobody had to read that anything was being opened", "", said)
        assertTrue("it stood for $longest ms", longest < 5000)
        assertEquals(card.key, state.card?.key)
        Hands.eventually("the house has one picture of this screen, and not two") { (runBlocking { Evening.phone.line() } as Good).value.viewers.size <= 1 }
        // Back over the same border: to the program before, at its end.
        while (Hands.onMain { state.place.at } > p.e + 8) Hands.press(KEYCODE_MEDIA_REWIND)
        Hands.press(KEYCODE_MEDIA_REWIND)
        Hands.until("before the border again", 60_000) { state.phase == Phase.PLAYING && state.place.at < p.e }
        android.util.Log.i("OnAndOn", "at ${state.place.at}, border ${p.e}, live ${state.place.live}")
        Hands.until("the program before it, by its name", 15_000) { state.program?.e == p.e }
        Hands.shot("t02-and-back")
    }

    @Test
    fun overOtherAppsItPausesAndPlaysAndLetsGoOfTheLine() {
        Hands.onMain { tv.settings.choose(All.Banner.buttonsOff, tv.settings.now[All.Banner.buttonsOff] - "over-apps") }
        Evening.watch(a)
        Evening.button("over-apps")
        Thread.sleep(4000)
        Hands.shot("t11-over-other-apps")
        val shown = tv.player.state.value.picture.shown
        Thread.sleep(2500)
        assertTrue("it goes on", tv.isShown && tv.player.state.value.picture.shown > shown + 5)
        Hands.shell("input keyevent $KEYCODE_MEDIA_PAUSE")
        Hands.until("paused from the box's own controls") { state.paused }
        Hands.shell("input keyevent $KEYCODE_MEDIA_PLAY")
        Hands.until("and on again") { !state.paused && state.phase == Phase.PLAYING }
        Hands.shell("input keyevent $KEYCODE_WINDOW")
        Thread.sleep(2500)
        Hands.shot("t12-its-menu")
        assertEquals(a.key, line())
        // "Close" of that menu takes the task out of the corner, and this is the same without knowing where the menu has it.
        val task = Regex("""taskId=(\d+): io\.github\.exploitacious\.tallylamp/""").find(Hands.shell("am stack list"))?.groupValues?.get(1) ?: error(Hands.shell("am stack list"))
        val stack = Hands.shell("am stack list").lines().filter { it.trimStart().startsWith("Stack id=") || "taskId=$task" in it }.zipWithNext().first { "taskId=$task" in it.second }.first.substringAfter("Stack id=").substringBefore(' ')
        Hands.shell("am stack remove $stack")
        Hands.until("closed") { !tv.isShown }
        Hands.eventually("and the line is let go") { line() == null }
        Evening.begins()
    }

    @Test
    fun aQuarterOfAnHourCanBeChosen() {
        Hands.onMain { tv.open(Page.Settings("THIS_TV")) }
        Hands.focusOn("This TV")
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.walk(KEYCODE_DPAD_DOWN, "Ask whether anybody still watches", 30)
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.sees("After 15 minutes")
        Hands.shot("t20-how-long")
        Hands.walk(KEYCODE_DPAD_DOWN, "After 15 minutes")
        Hands.press(KEYCODE_DPAD_CENTER)
        Hands.until("chosen") { tv.settings.now[All.ThisTv.still] == 15 }
        assertEquals("the house is asked for that with the next play", 15 to null, Hands.onMain { Evening.hub.tuner.settings.let { it.stillMinutes to it.still } })
    }
}

/** A quarter of an hour in which nobody touches anything, in real time: run alone (app/evening.sh tallylamp.tv.StillThereTest). */
class StillThereTest {
    @Test
    fun itAsksAndStopsEverythingWhenNobodyAnswers() {
        Evening.begins()
        Evening.phoneStops()
        val tv = Evening.tv
        val a = Evening.channels[0]
        Hands.onMain { tv.settings.choose(All.ThisTv.still, 15) }
        Evening.watch(a)
        val at = SystemClock.elapsedRealtime()
        Hands.until("the question", 17 * 60_000L) { Evening.state.prompt != null }
        val after = (SystemClock.elapsedRealtime() - at) / 60_000.0
        assertTrue("after $after minutes", after in 14.5..16.5)
        Hands.sees("Still watching?")
        Hands.shot("t30-still-watching")
        Hands.press(KEYCODE_DPAD_UP)
        Hands.until("any key is yes, and does nothing else") { Evening.state.prompt == null && Evening.state.card?.key == a.key }
        assertFalse(Evening.state.paused)
        assertEquals(Phase.PLAYING, Evening.state.phase)
    }
}
