package tallylamp.tv

import android.view.KeyEvent.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.SeriesRule

/** Recordings with the keys of a remote, against the real house, which records what the pretend provider sends (app/evening.sh tallylamp.tv.RecordingsOnTvTest). */
class RecordingsOnTvTest {
    private val h = HouseHands.it
    private val tv get() = h.tv
    private val now get() = System.currentTimeMillis() / 1000

    @get:Rule
    val sees = Hands.WhenItFails()

    private fun <T> house(ask: suspend () -> tallylamp.core.house.Answer<T>): T = runBlocking { when (val a = ask()) { is Good -> a.value; is Failed -> error("${a.code}: ${a.say}") } }
    private val all: List<Recording> get() = house { h.phone.recordings() }

    @Before
    fun begin() {
        h.begin()
        Hands.onMain { h.hub.tuner.stop() }
        for (s in house { h.phone.series() }) house { h.phone.endSeries(s.id) }
        for (r in all) house { h.phone.removeRecording(r.id) }
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(400)
    }

    private fun open() {
        Hands.onMain { tv.open(Page.Recordings) }
        Hands.sees("Recordings")
    }

    @Test
    fun nothingYetSaysHowToBegin() {
        open()
        Hands.sees("Nothing recorded yet")
        Hands.focusOn("Open the guide")
        h.shot("r-00-empty")
    }

    @Test
    fun whatIsOnIsRecordedWatchedFromTheStartStoppedAndTakenBack() {
        val c = h.channels[0]
        Hands.onMain { tv.watch(c) }
        h.plays("a channel", c.key)
        Hands.onMain { tv.open(Page.Home) }
        Hands.press(KEYCODE_MEDIA_RECORD) // the key works on every page
        Hands.sees("Two hours from now")
        h.shot("r-01-what")
        h.ok()
        Hands.sees("Recording ")
        open()
        Hands.sees("On the air")
        Hands.until("it runs, and has a picture", 60_000) { tv.keeping.kept()?.running?.singleOrNull()?.let { it.since > 0 } == true }
        h.goTo(tv.keeping.kept()!!.running.single().card.title)
        h.shot("r-02-running")
        Thread.sleep(8000) // something of it is here
        h.ok()
        val r = all.single()
        h.plays("the recording, while it is being made", r.card.key)
        assertEquals("full", Page.Watching, tv.pages.top)
        assertTrue("it is not over", all.single().state == "recording")

        h.back()
        Hands.until("back on the page") { tv.pages.top == Page.Recordings }
        h.goTo(r.card.title)
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees("Watch it live")
        h.shot("r-03-menu")
        h.goTo("Stop and keep")
        h.ok()
        Hands.focusOn("Go on recording") // nobody stops one by pressing OK twice
        h.shot("r-04-stop")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.sees("Kept ")
        Hands.until("it is on its shelf") { tv.keeping.kept()?.single?.size == 1 }
        h.shot("r-05-kept")

        h.goTo(r.card.title)
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Delete")
        h.ok()
        val gone = tv.keeping.kept()!!.isEmpty
        Hands.press(KEYCODE_DPAD_DOWN) // the first Down is Undo, as on every page, without looking: there are six seconds for it, and a busy machine needs some of them to look
        h.ok()
        assertTrue("gone at once", gone)
        Hands.until("back again") { tv.keeping.kept()?.single?.size == 1 }
        Thread.sleep(7000)
        assertEquals("and stays", 1, all.size)
        Hands.onMain { tv.keeping.remove(tv.keeping.kept()!!.single) }
        Hands.until("really gone after a while", 15_000) { tv.keeping.all?.isEmpty() == true }
        assertEquals(0, all.size)
    }

    @Test
    fun whatIsToComeSaysWhatStandsInItsWayAndIsChanged() {
        val (a, b) = h.channels
        val soon = now / 3600 * 3600 + 3 * 3600
        house { h.phone.record(RecordRequest(a.key, soon, soon + 3600, "The Harbor Game", fromReel = false)) }
        house { h.phone.record(RecordRequest(b.key, soon + 600, soon + 3000, "A Very Long Name of a Documentary About the Lighthouses of the Northern Coast and Who Kept Them", fromReel = false)) }
        open()
        Hands.sees("To come")
        h.goTo("A Very Long Name")
        h.shot("r-10-clash")
        Hands.sees("Overlaps The Harbor Game")
        h.ok() // what is to come cannot be played: OK opens what can be done
        Hands.focusOn("Record it whoever is watching")
        h.goTo("Change the times")
        h.shot("r-11-menu")
        h.ok()
        Hands.focusOn("Day")
        h.goTo("How long")
        h.ok()
        Hands.focusOn("0 hours")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP)
        h.shot("r-12-long")
        h.ok()
        h.goTo("Run over")
        h.ok()
        Hands.focusOn(if (all.first { it.channel == b.key }.padStop == 5) "5 minutes" else "Not a minute")
        h.goTo("Not a minute", KEYCODE_DPAD_UP)
        h.ok()
        h.goTo("Save")
        h.shot("r-13-times")
        h.ok()
        Hands.sees("will be recorded")
        val it = all.first { it.channel == b.key }
        assertEquals("forty minutes, one hour more and five minutes", 105 * 60L, it.stop - it.start)
        assertEquals("a zero is a zero, and not what the house has", 0, it.padStop)
        Hands.until("the sheet is gone") { !tv.sheets.any }
        h.goTo("A Very Long Name")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Choose several")
        h.ok()
        Hands.sees("1 chosen")
        h.goTo("The Harbor Game", KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees("2 chosen")
        h.shot("r-14-several")
        h.back()
        Hands.until("Back ends that") { "chosen" !in Hands.words }
        assertEquals("and nothing else", Page.Recordings, tv.pages.top)
    }

    @Test
    fun aTimeOfOnesOwnEveryWeekday() {
        Hands.onMain { tv.watch(h.channels[1]) }
        h.plays("a channel")
        open()
        h.goTo("Record a show", KEYCODE_DPAD_UP)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("A time of my own")
        h.ok()
        Hands.focusOn("Day")
        h.shot("r-20-own")
        h.goTo("From")
        h.ok()
        Hands.focusOn("Hour")
        Hands.onMain { }
        h.shot("r-21-clock")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP, KEYCODE_DPAD_DOWN)
        h.ok()
        h.goTo("Again")
        h.ok()
        Hands.focusOn("Once")
        h.goTo("Weekdays")
        h.shot("r-22-again")
        h.ok()
        h.goTo("Record it")
        h.ok()
        Hands.until("a rule by the clock") { tv.keeping.series.size == 1 }
        val s = tv.keeping.series.single()
        assertEquals(listOf(1, 2, 3, 4, 5) to 60, s.rule.nights to s.rule.minutes)
        assertEquals(h.channels[1].key, s.channel)
        assertTrue("${s.coming}", s.coming.size in 4..6)
        h.shot("r-23-by-the-clock")
    }

    @Test
    fun aShowByItsNameAndItsPage() {
        // A show the pretend guide really has: any with two showings ahead.
        val p = house { h.phone.guide(scope = "mine", limit = 20, hours = 12.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.filter { it.s > now }.groupBy { it.t }.values.firstOrNull { it.size > 1 }?.first()?.let { g.channels[i] to it } } }
        open()
        h.goTo("Record a show", KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees("What is it called?")
        h.shot("r-30-find")
        Hands.onMain { tv.sheets.clear(); tv.keeping.show(rule = SeriesRule(p.first.key, p.second.t)) }
        Hands.focusOn("Nights")
        Hands.sees(p.second.t.take(12))
        Thread.sleep(900) // the house has said what it would do
        h.shot("r-31-rule")
        h.goTo("Keep")
        h.ok()
        h.goTo("The last 5")
        h.ok()
        h.goTo("Record this show")
        h.shot("r-32-rule-with-dates")
        h.ok()
        Hands.until("its own page") { tv.pages.top is Page.Recorded }
        Hands.sees("Next")
        h.shot("r-33-show")
        assertEquals("last" to 5, house { h.phone.series() }.single().rule.let { it.keep to it.keepN })
        h.goTo("Change", KEYCODE_DPAD_LEFT, 2)
        h.ok()
        Hands.focusOn("Nights")
        h.ok()
        h.goTo("Weekdays")
        h.ok()
        h.goTo("Save")
        h.ok()
        Hands.until("changed") { tv.keeping.series.singleOrNull()?.rule?.nights == listOf(1, 2, 3, 4, 5) && !tv.sheets.any }
        h.back()
        Hands.until("where they came from") { tv.pages.top == Page.Recordings }
        Hands.sees("By show")
        h.goTo(p.second.t.take(12))
        h.shot("r-34-by-show")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Stop recording this show")
        h.ok()
        Hands.sees("What is here stays")
        h.shot("r-06-undo")
        Hands.until("the house ends it after a while", 15_000) { tv.keeping.series.isEmpty() }
        assertEquals(0, house { h.phone.series() }.size)
        Hands.onMain { tv.settings.choose(All.Recordings.ask, true) }
        assertTrue(h.state.phase != Phase.FAILED)
    }

    @Test
    fun severalAreDeletedOrderedAndLookedForAgain() {
        val (a, b) = h.channels
        val soon = now / 3600 * 3600 + 5 * 3600
        for ((i, name) in listOf("Zebra Hour", "Apple Hour", "Mango Hour").withIndex()) house { h.phone.record(RecordRequest(a.key, soon + i * 7200, soon + i * 7200 + 1800, name, fromReel = false)) }
        open()
        h.goTo("Zebra Hour")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Choose several")
        h.ok()
        h.goTo("Apple Hour")
        h.ok()
        Hands.sees("2 chosen")
        h.goTo("Delete ", KEYCODE_DPAD_RIGHT, 3)
        h.ok()
        Hands.sees("2 recordings deleted")
        Hands.focusOn("Mango Hour")
        h.shot("r-40-two-gone")
        Hands.until("the house has one", 20_000) { tv.keeping.all?.size == 1 }
        assertEquals("Mango Hour", all.single().card.title)

        // A program the guide has more than once: what was missed or is partial can be had again.
        val p = house { h.phone.guide(scope = "mine", limit = 20, hours = 12.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.filter { it.s > now }.groupBy { it.t }.values.firstOrNull { it.size > 1 }?.first()?.let { g.channels[i] to it } } }
        val card = tallylamp.core.wire.Card("r:99", "recording", p.second.t)
        val missed = Recording(99, card, p.first.key, p.first.name, p.second.s, p.second.e, "missed", note = "The box was off.")
        Hands.onMain { tv.keeping.run(tallylamp.core.keep.Does.AGAIN, missed) }
        Hands.sees("OK records it")
        h.shot("r-41-again")
        h.ok()
        Hands.until("one more to come") { tv.keeping.all?.size == 2 }

        // Being told at a time, which begins with the channel that was on last.
        Hands.onMain { tv.sheets.clear(); tv.keeping.remindAt(b) }
        Hands.sees("Remind me at a time")
        h.goTo("Day")
        h.ok()
        Hands.focusOn("Today")
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        h.shot("r-42-remind")
        h.goTo("Remind me")
        h.ok()
        Hands.sees("You'll be reminded")
        for (i in 0 until 50) if (house { h.phone.reminders() }.isEmpty()) Thread.sleep(100)
        assertEquals(b.key, house { h.phone.reminders() }.single().channel)
        house { h.phone.forgetReminder(h.phone.reminders().let { (it as Good).value.single().key }) }
    }
}
