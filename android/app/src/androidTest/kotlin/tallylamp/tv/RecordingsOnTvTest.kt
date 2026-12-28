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
import tallylamp.core.keep.OwnTime
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.tune.Phase
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.SeriesRule
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Press
import tallylamp.tv.recordings.LATE_ABOUT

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

    /**
     * With large words and margins the two buttons of the page do not fit beside each other. And under "Default" stands what that comes to, for a repeating recording with the rule of the late
     * evening after it: two sentences, which then are three lines.
     */
    @Test
    fun thePageAndWhatTheDefaultComesToReadWholeWithLargeWordsAndMargins() {
        Hands.onMain { tv.settings.change { Settings().with(All.Look.text, Size.LARGE).with(All.ThisTv.sides, 8).with(All.ThisTv.ends, 8) } }
        try {
            open()
            Hands.sees("No recordings")
            Thread.sleep(500)
            h.shot("r-00-margins")
            assertEquals("no words of the page are cut", emptySet<String>(), Hands.cut)
            Hands.onMain { tv.keeping.ownTime(OwnTime.empty(now, tv.keeping.says, h.channels[0]).copy(from = 4 * 60, nights = emptySet())) } // late in the evening or early in the morning, wherever the house and this TV are
            h.goTo("End late")
            h.ok()
            Hands.sees(LATE_ABOUT)
            Thread.sleep(500)
            h.shot("r-00-end-late")
            assertEquals("no words are cut", emptySet<String>(), Hands.cut)
        } finally {
            Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() } }
        }
    }

    @Test
    fun nothingYetSaysHowToBegin() {
        open()
        Hands.sees("No recordings")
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
        Hands.sees("Next 2 hours")
        h.shot("r-01-what")
        h.ok()
        Hands.sees("Recording ")
        open()
        Hands.sees("Recording now")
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
        Hands.sees("Watch live")
        h.shot("r-03-menu")
        h.goTo("Stop and keep")
        h.ok()
        Hands.focusOn("Keep recording") // nobody stops one by pressing OK twice
        h.shot("r-04-stop")
        Hands.press(KEYCODE_DPAD_RIGHT)
        h.ok()
        Hands.sees("Saved ")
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
        Hands.sees("Upcoming")
        h.goTo("A Very Long Name")
        h.shot("r-10-clash")
        Hands.sees("Overlaps The Harbor Game")
        h.ok() // what is to come cannot be played: OK opens what can be done
        Hands.focusOn("Record even if someone is watching")
        h.goTo("Change times")
        h.shot("r-11-menu")
        h.ok()
        Hands.focusOn("Day")
        h.goTo("Duration")
        h.ok()
        Hands.focusOn("0 hours")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP)
        h.shot("r-12-long")
        h.ok()
        h.goTo("End late")
        h.ok()
        Hands.focusOn(if (all.first { it.channel == b.key }.padStop == 5) "5 minutes" else "None")
        h.goTo("None", KEYCODE_DPAD_UP)
        h.ok()
        h.goTo("Save")
        h.shot("r-13-times")
        h.ok()
        // It overlaps the other one: the house's words say what becomes of it, in a sheet that has room for all of them.
        Hands.sees("saved from catch-up later")
        Hands.focusOn("OK")
        h.shot("r-13b-conflict")
        h.ok()
        val it = all.first { it.channel == b.key }
        assertEquals("forty minutes, one hour more and five minutes", 105 * 60L, it.stop - it.start)
        assertEquals("a zero is a zero, and not what the house has", 0, it.padStop)
        Hands.until("the sheet is gone") { !tv.sheets.any }
        h.goTo("A Very Long Name")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Select multiple")
        h.ok()
        Hands.sees("1 selected")
        h.goTo("The Harbor Game", KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees("2 selected")
        h.shot("r-14-several")
        h.back()
        Hands.until("Back ends that") { "selected" !in Hands.words }
        assertEquals("and nothing else", Page.Recordings, tv.pages.top)
    }

    @Test
    fun aTimeOfOnesOwnEveryWeekday() {
        Hands.onMain { tv.watch(h.channels[1]) }
        h.plays("a channel")
        open()
        h.goTo("Record a series", KEYCODE_DPAD_UP)
        Hands.press(KEYCODE_DPAD_RIGHT)
        Hands.focusOn("Schedule a recording")
        h.ok()
        Hands.focusOn("Day")
        h.shot("r-20-own")
        h.goTo("Start time")
        h.ok()
        Hands.focusOn("Hour")
        Hands.onMain { }
        h.shot("r-21-clock")
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP, KEYCODE_DPAD_DOWN)
        h.ok()
        h.goTo("Repeat")
        h.ok()
        Hands.focusOn("Never")
        h.goTo("Weekdays")
        h.shot("r-22-again")
        h.ok()
        h.goTo("Schedule recording")
        h.ok()
        Hands.until("a rule by the clock") { tv.keeping.series.size == 1 }
        val s = tv.keeping.series.single()
        assertEquals(60, s.rule.minutes)
        // Weekdays as this TV counts them. The house keeps the rule by its own clock, where the same hour can be the evening before.
        val days = s.coming.map { java.time.Instant.ofEpochSecond(it.start).atZone(java.time.ZoneId.systemDefault()).dayOfWeek.value }
        assertTrue("on weekdays here: $days, kept as ${s.rule.nights} at ${s.rule.at}", days.isNotEmpty() && days.all { it in 1..5 })
        assertEquals(h.channels[1].key, s.channel)
        assertTrue("${s.coming}", s.coming.size in 4..6)
        h.shot("r-23-by-the-clock")
    }

    @Test
    fun aShowByItsNameAndItsPage() {
        // A show the pretend guide really has: any with two showings ahead.
        val p = house { h.phone.guide(scope = "mine", limit = 20, hours = 12.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.filter { it.s > now }.groupBy { it.t }.values.firstOrNull { it.size > 1 }?.first()?.let { g.channels[i] to it } } }
        open()
        h.goTo("Record a series", KEYCODE_DPAD_UP)
        h.ok()
        Hands.sees("Show title")
        h.shot("r-30-find")
        Hands.onMain { tv.sheets.clear(); tv.keeping.show(rule = SeriesRule(p.first.key, p.second.t)) }
        Hands.focusOn("Days of the week")
        Hands.sees(p.second.t.take(12))
        Thread.sleep(900) // the house has said what it would do
        h.shot("r-31-rule")
        h.goTo("Keep episodes")
        h.ok()
        h.goTo("Latest 5")
        h.ok()
        h.goTo("Record series")
        h.shot("r-32-rule-with-dates")
        h.ok()
        Hands.until("its own page") { tv.pages.top is Page.Recorded }
        Hands.sees("Next")
        h.shot("r-33-show")
        assertEquals("last" to 5, house { h.phone.series() }.single().rule.let { it.keep to it.keepN })
        h.goTo("Edit", KEYCODE_DPAD_LEFT, 2)
        h.ok()
        Hands.focusOn("Days of the week")
        h.ok()
        h.goTo("Weekdays")
        h.ok()
        h.goTo("Save")
        h.ok()
        Hands.until("changed") { tv.keeping.series.singleOrNull()?.rule?.nights == listOf(1, 2, 3, 4, 5) && !tv.sheets.any }
        h.back()
        Hands.until("where they came from") { tv.pages.top == Page.Recordings }
        Hands.sees("By series")
        h.goTo(p.second.t.take(12))
        h.shot("r-34-by-show")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Stop recording this series")
        h.ok()
        Hands.sees("What was recorded stays")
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
        h.goTo("Select multiple")
        h.ok()
        h.goTo("Apple Hour")
        h.ok()
        Hands.sees("2 selected")
        h.goTo("Delete ", KEYCODE_DPAD_RIGHT, 3)
        h.ok()
        Hands.sees("Deleting 2 recordings")
        Hands.focusOn("Mango Hour")
        h.shot("r-40-two-gone")
        Hands.until("the house has one", 20_000) { tv.keeping.all?.size == 1 }
        assertEquals("Mango Hour", all.single().card.title)

        // A program the guide has more than once: what was missed or is partial can be had again.
        val p = house { h.phone.guide(scope = "mine", limit = 20, hours = 12.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.filter { it.s > now }.groupBy { it.t }.values.firstOrNull { it.size > 1 }?.first()?.let { g.channels[i] to it } } }
        val card = tallylamp.core.wire.Card("r:99", "recording", p.second.t)
        val missed = Recording(99, card, p.first.key, p.first.name, p.second.s, p.second.e, "missed", note = "The box was off.")
        Hands.onMain { tv.keeping.run(tallylamp.core.keep.Does.AGAIN, missed) }
        Hands.sees("OK to record")
        h.shot("r-41-again")
        h.ok()
        Hands.until("one more to come") { tv.keeping.all?.size == 2 }

        // Being told at a time, which begins with the channel that was on last.
        Hands.onMain { tv.sheets.clear(); tv.keeping.remindAt(b) }
        Hands.sees("Set a custom reminder")
        h.goTo("Day")
        h.ok()
        Hands.focusOn("Today")
        Hands.press(KEYCODE_DPAD_DOWN)
        h.ok()
        h.shot("r-42-remind")
        h.goTo("Set reminder")
        h.ok()
        Hands.sees("You'll be reminded")
        for (i in 0 until 50) if (house { h.phone.reminders() }.isEmpty()) Thread.sleep(100)
        assertEquals(b.key, house { h.phone.reminders() }.single().channel)
        house { h.phone.forgetReminder(h.phone.reminders().let { (it as Good).value.single().key }) }
    }

    /** A recording as short as a test can wait for, which is on its shelf after. */
    private fun kept(channel: String, title: String, fromReel: Boolean = true): Recording {
        val r = house { h.phone.record(RecordRequest(channel, 0, now + 900, title, fromReel = fromReel)) }
        Hands.eventually("it runs, and has a picture", 60_000) { all.first { it.id == r.id }.since > 0 }
        Thread.sleep(6000)
        house { h.phone.stopRecording(r.id) }
        Hands.until("$title is on its shelf", 60_000) { tv.keeping.all.orEmpty().any { it.id == r.id && it.state != "recording" } }
        return tv.keeping.all!!.first { it.id == r.id }
    }

    /** With nothing on, nothing else draws the page anew: another order has to do that by itself. */
    @Test
    fun anotherOrderSortsThePageWithNothingOn() {
        val (a, b) = h.channels
        // Both begin when they are asked for: taken from what the server holds of a channel, which is newer would depend on what was watched before this test.
        kept(a.key, "Apple Hour", fromReel = false)
        kept(b.key, "Zebra Hour", fromReel = false)
        open()
        fun byName() = Hands.words.let { it.indexOf("Apple Hour") < it.indexOf("Zebra Hour") }
        Hands.sees("One-time recordings")
        Thread.sleep(3000) // what the house still had to say about the two has been said
        assertEquals(Phase.IDLE, h.state.phase)
        assertTrue("newest first: ${Hands.words}", !byName())
        h.goTo("Schedule a recording", KEYCODE_DPAD_UP)
        h.goTo("Sort: Newest first", KEYCODE_DPAD_UP, 3)
        h.ok()
        h.goTo("By name")
        h.ok()
        Hands.until("by name: ${Hands.words}", 5000) { byName() }
        h.shot("r-43-by-name")
    }

    @Test
    fun aRecordingHasNoVersionsAndCloseCloses() {
        Hands.onMain { tv.watch(h.channels[0]) }
        h.plays("a channel", h.channels[0].key)
        val r = kept(h.channels[0].key, "The Harbor Game")
        Hands.onMain { tv.keeping.play(r) }
        h.plays("the recording", r.card.key)
        assertTrue("there is nothing to name", h.state.session!!.variants.isEmpty())
        // Only a key that somebody has given to it leads here: the button is not offered.
        Hands.onMain { tv.watch.takes(KeyOutcome.Run(Action.VERSIONS, Key("code:999"), Press.SHORT)) }
        Hands.sees("No versions available")
        Hands.focusOn("Close")
        h.ok()
        Hands.until("it closes") { !tv.sheets.any }
    }

    @Test
    fun aTabStaysWhatItWasAndAllThatIsToComeKeepsWhatRuns() {
        val (a, b) = h.channels
        Hands.onMain { tv.watch(a) }
        h.plays("a channel", a.key)
        val soon = now / 3600 * 3600 + 5 * 3600
        val coming = (0 until 6).map { i -> house { h.phone.record(RecordRequest(a.key, soon + i * 3600, soon + i * 3600 + 1800, "Coming Hour $i", fromReel = false)) } }
        house { h.phone.addSeries(SeriesRule(b.key, "Nothing Of This Name")) }
        kept(a.key, "The Kept One")
        house { h.phone.record(RecordRequest(a.key, 0, now + 900, "The Running One", fromReel = true)) }
        open()
        Hands.until("all of it is there") { tv.keeping.kept()?.let { it.coming.size == 6 && it.running.size == 1 && it.shows.size == 1 && it.single.size == 1 } == true }
        h.goTo("Show all 6 upcoming")
        h.ok()
        Hands.sees("The Running One") // asking for all of what is to come takes nothing away
        h.shot("r-50-all-upcoming")
        h.goTo("Coming Hour 5") // the last of them is below the edge of the screen

        h.goTo("Upcoming", KEYCODE_DPAD_UP)
        h.goTo("Series", KEYCODE_DPAD_RIGHT, 3)
        Hands.sees("Nothing Of This Name")
        for (r in coming) house { h.phone.removeRecording(r.id) }
        Hands.until("the TV has heard") { tv.keeping.kept()?.coming?.isEmpty() == true }
        Thread.sleep(500)
        Hands.sees("Nothing Of This Name")
        assertTrue("the tab of the one-time recordings is not what was open: ${Hands.words}", "The Kept One" !in Hands.words)
        h.shot("r-51-series-stays")
    }
}
