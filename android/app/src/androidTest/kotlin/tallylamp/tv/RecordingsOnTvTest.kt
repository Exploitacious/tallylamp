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
import tallylamp.core.guide.Marks
import tallylamp.core.keep.Does
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RecordWrite
import tallylamp.core.keep.Show
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Size
import tallylamp.core.browse.Board
import tallylamp.core.tune.Phase
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.SeriesRule
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Press
import tallylamp.tv.cards.Acts
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.recordings.LATE_ABOUT
import tallylamp.tv.recordings.RecordingMenu
import tallylamp.tv.recordings.ShowMenu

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

    /** A later program of a channel, long enough that a quarter of an hour at its end is only a part of it. */
    private fun later(channel: String) = house { h.phone.channel(channel) }.schedule.first { it.s > now + 3600 && it.e - it.s >= 30 * 60 }

    private fun guideAt(channel: String, start: Long) {
        Hands.onMain { tv.sheets.clear(); tv.only(Page.Guide) }
        Hands.until("the guide") { GuideDesk.now != null }
        Hands.onMain { GuideDesk.now!!.goTo(channel, start) }
        Hands.until("on the program") { GuideDesk.now?.grid?.let { it.channel?.key == channel && it.here.program?.start == start } == true }
    }

    /** The guide, the program's menu and its sheet, each with a picture. [says]: what the menu takes a booking away by. */
    private fun looksAt(channel: String, start: Long, tag: String, says: String) {
        guideAt(channel, start)
        Thread.sleep(1200) // its words and marks
        h.shot("$tag-1-guide")
        Hands.hold(KEYCODE_DPAD_CENTER)
        Hands.sees(says)
        h.goTo(says)
        h.shot("$tag-2-menu")
        h.goTo("Program details", KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.sees(says)
        Thread.sleep(600)
        h.shot("$tag-3-sheet")
        h.back()
        Hands.onMain { tv.sheets.clear() }
    }

    @Test
    fun aStretchBookedByHandIsShownAsAPartAndRecordBooksTheWholeProgram() {
        val c = h.channels[0]
        val p = later(c.key)
        val name = "The last quarter of an hour, kept for somebody who was late"
        val part = house { h.phone.record(RecordRequest(c.key, p.e - 900, p.e, name, fromReel = false)) }
        fun marks() = tv.keeping.marks.of(c.key, p.s, p.e, p.t)
        try {
            for ((size, tag) in listOf(Size.NORMAL to "r-30-part", Size.LARGE to "r-31-part-large")) {
                Hands.onMain { tv.settings.change { Settings().with(All.Look.text, size) } }
                Hands.until("the outlined mark") { marks() == Marks.RECORD or Marks.PART }
                guideAt(c.key, p.s)
                Hands.sees("Part will be recorded")
                Hands.sees("will record")
                looksAt(c.key, p.s, tag, "Cancel “")
            }
            // "Record" books the whole program, and both bookings stand.
            guideAt(c.key, p.s)
            Hands.hold(KEYCODE_DPAD_CENTER)
            h.goTo("Record", KEYCODE_DPAD_DOWN)
            h.ok()
            Hands.eventually("two bookings") { all.size == 2 }
            Hands.until("the full mark") { marks() == Marks.RECORD }
            val whole = all.first { it.id != part.id }
            for ((size, tag) in listOf(Size.NORMAL to "r-32-whole", Size.LARGE to "r-33-whole-large")) {
                Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings().with(All.Look.text, size) } }
                looksAt(c.key, p.s, tag, "Cancel recording")
            }
            // Canceling the program takes its own booking and leaves the stretch.
            house { h.phone.removeRecording(whole.id) }
            Hands.until("a part again") { marks() == Marks.RECORD or Marks.PART }
            // And the line that names the stretch takes that one.
            guideAt(c.key, p.s)
            Hands.hold(KEYCODE_DPAD_CENTER)
            h.goTo("Cancel “")
            h.ok()
            Hands.sees("Canceled “")
            Hands.eventually("gone after its Undo", 20_000) { all.isEmpty() }
        } finally {
            Hands.onMain { tv.sheets.clear(); tv.settings.change { Settings() } }
        }
    }

    @Test
    fun whatSomebodyElseChangedMeanwhileIsLeftAndAMenuDrawnEarlierTakesNothingBookedSince() {
        val c = h.channels[1]
        val soon = now / 3600 * 3600 + 3 * 3600
        val r = house { h.phone.record(RecordRequest(c.key, soon, soon + 3600, "The Harbor Game", fromReel = false)) }
        open()
        Hands.until("it is here") { tv.keeping.all?.size == 1 }
        Hands.onMain { tv.keeping.remove(tv.keeping.all!!) }
        Hands.sees("Canceling the recording of The Harbor Game")
        house { h.phone.saveRecording(r.id, RecordWrite(c.key, soon, soon + 5400, "The Harbor Game")) }
        Hands.sees("The Harbor Game was changed meanwhile, so it was not deleted.")
        h.shot("r-40-changed-meanwhile")
        Thread.sleep(8000)
        assertEquals("it stands", listOf(r.id), all.map { it.id })

        // A menu that was drawn for one booking takes that one, and not the one that stands in its place now.
        h.goTo("The Harbor Game")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Cancel recording")
        house { h.phone.removeRecording(r.id) }
        val since = house { h.phone.record(RecordRequest(c.key, soon, soon + 3600, "The Harbor Game", fromReel = false)) }
        h.ok()
        Thread.sleep(9000)
        assertEquals("the new booking stands", listOf(since.id), all.map { it.id })
    }

    /** Books [p] the way another device does, and waits until this TV has read it and drawn what follows from it. */
    private fun booksElsewhere(channel: String, start: Long, stop: Long, title: String): Recording {
        val it = house { h.phone.record(RecordRequest(channel, start, stop, title, fromReel = false)) }
        Hands.until("this TV knows of it") { tv.keeping.all?.any { r -> r.id == it.id } == true }
        Thread.sleep(1500)
        return it
    }

    /** One press, and what the house has once an Undo would have passed. */
    private fun pressesAndWaits(): List<Long> {
        h.ok()
        Thread.sleep(9000)
        return all.map { it.id }
    }

    private fun none() {
        Hands.onMain { tv.sheets.clear(); tv.notices.finish() }
        // One whose Undo has just passed may be going by itself.
        for (r in all) runBlocking { h.phone.removeRecording(r.id) }
        Hands.until("nothing is booked") { tv.keeping.all?.isEmpty() == true }
    }

    /** The ring stays on "Record" while another device books the same program, and the press takes nothing of theirs. */
    private fun recordStaysUnderTheRing(channel: String, start: Long, stop: Long, title: String) {
        val theirs = booksElsewhere(channel, start, stop, title)
        assertTrue("still Record under the ring, and not ${Hands.ringOn}", "Record" in Hands.ringOn && "Cancel" !in Hands.ringOn)
        assertEquals("their booking stands", listOf(theirs.id), pressesAndWaits())
    }

    @Test
    fun theMenuOfTheGuideNeverTurnsRecordIntoACancelUnderTheRing() {
        val c = h.channels[0]
        val p = later(c.key)
        guideAt(c.key, p.s)
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Record", KEYCODE_DPAD_DOWN)
        recordStaysUnderTheRing(c.key, p.s, p.e, p.t)
    }

    @Test
    fun aCancelInAMenuDrawnEarlierDoesNotTakeWhatWasBookedAnew() {
        val c = h.channels[0]
        val p = later(c.key)
        val first = booksElsewhere(c.key, p.s, p.e, p.t)
        guideAt(c.key, p.s)
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Cancel recording")
        house { h.phone.removeRecording(first.id) }
        val anew = booksElsewhere(c.key, p.s, p.e, p.t)
        h.ok()
        Hands.sees("was changed meanwhile, so it was not deleted.")
        Thread.sleep(9000)
        assertEquals("the new one stands", listOf(anew.id), all.map { it.id })
    }

    @Test
    fun thePageOfAProgramNeverTurnsRecordIntoACancelUnderTheRing() {
        val c = h.channels[0]
        val p = later(c.key)
        guideAt(c.key, p.s)
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Program details", KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.sees("Record series")
        h.goTo("Record", KEYCODE_DPAD_DOWN)
        recordStaysUnderTheRing(c.key, p.s, p.e, p.t)
    }

    /** The sheet that asks what to record, where the program's own row is the Record choice. */
    @Test
    fun theSheetThatAsksWhatToRecordKeepsItsRows() {
        val c = h.channels[0]
        val p = later(c.key)
        Hands.onMain { tv.keeping.asksWhat(h.hub.lineup.value!![c.key]!!, p) }
        Hands.sees("Custom schedule")
        Thread.sleep(600)
        val row = Hands.ringOn
        assertTrue("the ring is on the program's row: $row", p.t in row)
        val theirs = booksElsewhere(c.key, p.s, p.e, p.t)
        assertEquals("the row stands", row, Hands.ringOn)
        assertEquals("their booking stands", listOf(theirs.id), pressesAndWaits())
    }

    /** The button beside the best answer of a search stands on a page, for as long as somebody likes. */
    @Test
    fun theButtonOfASearchKeepsItsWordsUnderTheRing() {
        // A program that is the best answer to its own name: a title that the library has too is answered with that.
        val best = h.channels.asSequence().flatMap { c -> house { h.phone.channel(c.key) }.schedule.asSequence().filter { it.s > now + 3600 }.map { it.t } }.distinct().take(80)
            .firstNotNullOf { t -> house { h.phone.search(t) }.top?.takeIf { it.kind == "program" && it.starts > now + 3600 } }
        Hands.onMain { tv.only(Page.Search(best.title)) }
        Hands.sees("Record")
        Thread.sleep(1500)
        var found = false
        for (n in 0 until 30) {
            if (Hands.ringOn.trim() == "Record") { found = true; break }
            Hands.press(if (n % 3 == 2) KEYCODE_DPAD_DOWN else KEYCODE_DPAD_RIGHT)
        }
        assertTrue("no way to the Record button, only to ${Hands.ringOn}: ${Hands.words}", found)
        val theirs = booksElsewhere(best.key, best.starts, best.ends, best.title)
        assertEquals("still Record under the ring", "Record", Hands.ringOn.trim())
        h.shot("r-50-search-held")
        assertEquals("their booking stands", listOf(theirs.id), pressesAndWaits())
    }

    @Test
    fun aGameOnItsCardKnowsWhatIsBookedOfItToo() {
        val e = house { h.phone.games("week") }.events.first { it.begins > now + 3600 && it.feeds.isNotEmpty() && it.ends - it.begins >= 3600 }
        val card = Board.card(e, now)
        fun menu() {
            Hands.onMain { tv.sheets.clear(); tv.only(Page.Home); Acts(tv, h.hub).menu(card) }
            Hands.sees("Try channel")
        }
        // A stretch booked by hand on one of its feeds, which the card alone does not name.
        val part = booksElsewhere(e.feeds.first().channel, e.begins, e.begins + 900, "The first quarter of an hour")
        menu()
        Hands.sees("Cancel “The first quarter of an hour”")
        Hands.sees("will record")
        h.goTo("Record", KEYCODE_DPAD_DOWN) // and the whole game can still be booked
        h.shot("r-51-game-card-part")
        h.goTo("Cancel “", KEYCODE_DPAD_DOWN)
        h.ok()
        Hands.sees("Canceled “The first quarter of an hour”")
        Hands.eventually("gone after its Undo", 20_000) { all.none { it.id == part.id } }

        // Booked as the game it is: its card offers the cancel and no second Record.
        Hands.onMain { tv.sheets.clear() }
        val whole = house { h.phone.record(RecordRequest(e.feeds.first().channel, e.begins, e.ends, e.title, fromReel = false, event = e.key)) }
        Hands.until("this TV knows of it") { tv.keeping.all?.any { it.id == whole.id } == true }
        menu()
        Hands.sees("Cancel recording")
        h.shot("r-52-game-card-whole")
        assertTrue("no second Record: ${Hands.words}", Hands.words.split(" | ").none { it == "Record" })
    }

    /** Two stretches with names as long as they come, which is the most that can be said under the times of a program. */
    @Test
    fun whatIsSaidOfAPartDoesNotRunOverTheHoursOfTheGuide() {
        val c = h.channels[0]
        val p = later(c.key)
        val dp = tv.app.resources.displayMetrics.density
        try {
            for ((size, tag) in listOf(Size.NORMAL to "r-53-head", Size.LARGE to "r-54-head-large")) {
                // Without the preview the head is at its lowest.
                Hands.onMain { tv.settings.change { Settings().with(All.Look.text, size).with(All.Guide.window, false) } }
                /** What lies right under the head, which ends 22 dp of margin and 146 of its own down: the day and the time over the channels. */
                fun ruler(): Pair<Long, List<Int>> {
                    guideAt(c.key, p.s)
                    Thread.sleep(1500)
                    val minute = now / 60
                    val shot = Hands.now()
                    val px = ArrayList<Int>()
                    for (y in (169 * dp).toInt() until (194 * dp).toInt()) for (x in (32 * dp).toInt() until (240 * dp).toInt()) px += shot.getPixel(x, y)
                    return minute to px
                }
                var same: Boolean? = null
                for (n in 0 until 3) {
                    val (before, bare) = ruler()
                    booksElsewhere(c.key, p.e - 900, p.e, "Grandma wants the last quarter of this one because she is late again and will not ask anybody what happened in it")
                    booksElsewhere(c.key, p.s, p.s + 900, "And the first quarter of an hour for the children, who have to be in bed long before the end of it comes around")
                    val (after, booked) = ruler()
                    h.shot(tag)
                    none()
                    // The clock in that corner moves with the minute.
                    if (before == after) {
                        same = bare == booked
                        break
                    }
                }
                assertEquals("$tag: the head stays off the hours", true, same)
            }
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
        Hands.press(KEYCODE_DPAD_UP)
        Hands.focusOn("1 hour") // one of them is an hour, and not "1 hours"
        Hands.press(KEYCODE_DPAD_RIGHT, KEYCODE_DPAD_UP)
        Hands.focusOn("45 minutes")
        assertEquals("each unit is read whole", emptyList<String>(), Hands.cut.filter { it.startsWith("hour") || it.startsWith("minute") })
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
        Hands.press(KEYCODE_DPAD_UP, KEYCODE_DPAD_UP) // to the row of buttons, and there to the one that was pressed last
        h.goTo("Record a series", KEYCODE_DPAD_LEFT, 2)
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

    /** A booking of this very program, drawn in an open menu, and this TV's own change to it under that menu. */
    @Test
    fun whatThisTvChangedItselfAMomentAgoIsNoReasonToKeepIt() {
        val c = h.channels[1]
        val p = later(c.key)
        booksElsewhere(c.key, p.s, p.e, p.t)
        guideAt(c.key, p.s)
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Cancel recording")
        Hands.onMain { tv.keeping.run(Does.COMES_FIRST, tv.keeping.all!!.single()) }
        Hands.until("this TV has priority on it") { tv.keeping.all?.single()?.must == true }
        h.ok()
        Hands.eventually("canceled by the line of the menu", 25_000) { all.isEmpty() }

        // The change still on its way, and the app left before the chance to undo has passed.
        booksElsewhere(c.key, p.s, p.e, p.t)
        Hands.onMain {
            val was = tv.keeping.all!!.single()
            tv.keeping.run(Does.COMES_FIRST, was)
            tv.keeping.remove(listOf(was))
        }
        h.home()
        Hands.eventually("canceled after its own change", 25_000) { all.isEmpty() }
        h.open()
    }

    @Test
    fun severalGoAsTheyWereTickedAndOneThatWasChangedSinceIsKept() {
        val c = h.channels[0]
        val soon = now / 3600 * 3600 + 5 * 3600
        val (a, b) = listOf("Zebra Hour", "Apple Hour").mapIndexed { i, name -> house { h.phone.record(RecordRequest(c.key, soon + i * 7200, soon + i * 7200 + 1800, name, fromReel = false)) } }
        open()
        h.goTo("Zebra Hour")
        Hands.hold(KEYCODE_DPAD_CENTER)
        h.goTo("Select multiple")
        h.ok()
        h.goTo("Apple Hour")
        h.ok()
        Hands.sees("2 selected")
        house { h.phone.saveRecording(b.id, RecordWrite(c.key, 0, 0, "Apple Hour", must = true)) }
        Hands.until("this TV knows") { tv.keeping.all?.first { it.id == b.id }?.must == true }
        h.goTo("Delete ", KEYCODE_DPAD_RIGHT, 3)
        h.ok()
        Hands.sees("1 recording was changed meanwhile, so it was not deleted.")
        Hands.eventually("the other one goes", 25_000) { all.map { it.id } == listOf(b.id) }
        assertTrue(a.id != b.id)
    }

    /** "Stop recording this series" ends the rule as it was when the menu opened, and no newer one. */
    @Test
    fun theRuleAMenuEndsIsTheOneItWasOpenedOn() {
        val (channel, title) = house { h.phone.guide(scope = "mine", limit = 20, hours = 12.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.filter { it.s > now + 1200 }.firstOrNull()?.let { g.channels[i].key to it.t } } }
        val rule = SeriesRule(channel, title, every = true)
        val series = house { h.phone.addSeries(rule) }
        Hands.until("an episode is booked") { tv.keeping.all?.any { it.series == series.id && it.state == "scheduled" } == true }
        val episode = tv.keeping.all!!.filter { it.series == series.id && it.state == "scheduled" }.minBy { it.start }
        open()
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(episode, null) } }
        h.goTo("Stop recording this series")
        house { h.phone.saveSeries(series.id, rule.copy(keep = "last", keepN = 3)) }
        Hands.until("this TV has read the new rule") { tv.keeping.series.singleOrNull()?.rule?.keepN == 3 }
        h.ok()
        Hands.sees("was changed meanwhile, so it was not ended.")
        Thread.sleep(8000)
        assertEquals("the rule stands", listOf(series.id), house { h.phone.series() }.map { it.id })
    }

    /** What a show that is not recorded anymore has left behind offers nothing to stop. */
    @Test
    fun anEpisodeOfAnEndedSeriesOffersNoStopOfIt() {
        val (channel, title) = house { h.phone.guide(scope = "mine", limit = 20, hours = 2.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.firstOrNull { it.s <= now && it.e > now + 600 }?.let { g.channels[i].key to it.t } } }
        val series = house { h.phone.addSeries(SeriesRule(channel, title, every = true)) }
        Hands.eventually("what is on is being recorded", 60_000) { all.any { it.series == series.id && it.state == "recording" && it.since > 0 } }
        house { h.phone.endSeries(series.id) }
        val left = all.single { it.series == series.id }
        open()
        Hands.until("this TV knows that the series has ended") { tv.keeping.ruled && tv.keeping.series.isEmpty() && tv.keeping.all?.any { it.id == left.id } == true }
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(left, null) } }
        Hands.sees("Stop and keep")
        Thread.sleep(1000)
        assertTrue(Hands.words, "Stop recording this series" !in Hands.words)
        // One episode alone is on no page of a show: the number of the ended series leads nowhere.
        assertTrue(Hands.words, "View all episodes" !in Hands.words)
    }

    /** The rules are read where the recordings are looked at. Away from there, a menu reads them for itself. */
    @Test
    fun aSeriesThatEndedWhileNobodyLookedIsNotOfferedToStop() {
        val (channel, title) = house { h.phone.guide(scope = "mine", limit = 20, hours = 2.0) }.let { g -> g.rows.withIndex().firstNotNullOf { (i, row) -> row.firstOrNull { it.s <= now && it.e > now + 600 }?.let { g.channels[i].key to it.t } } }
        val series = house { h.phone.addSeries(SeriesRule(channel, title, every = true)) }
        Hands.eventually("what is on is being recorded", 60_000) { all.any { it.series == series.id && it.state == "recording" && it.since > 0 } }
        open()
        Hands.until("this TV knows the rule") { tv.keeping.series.any { it.id == series.id } && tv.keeping.all?.any { it.series == series.id } == true }
        Hands.onMain { tv.only(Page.Home) }
        Thread.sleep(1500)
        house { h.phone.endSeries(series.id) }
        val left = all.single { it.series == series.id }
        Thread.sleep(2000)
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(left, null) } }
        Hands.sees("Stop and keep")
        Thread.sleep(2000)
        assertTrue(Hands.words, "Stop recording this series" !in Hands.words)
    }

    @Test
    fun aBookingThatHasSinceBegunIsNotCanceledByAMenuThatOfferedNothingMore() {
        val c = h.channels[0]
        val r = house { h.phone.record(RecordRequest(c.key, now + 30, now + 1800, "The Harbor Game", fromReel = false, padStart = 0)) }
        Hands.until("this TV knows of it") { tv.keeping.all?.any { it.id == r.id } == true }
        val drawn = tv.keeping.all!!.single()
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(drawn, null) } }
        h.goTo("Cancel recording")
        Hands.until("it has a picture", 90_000) { tv.keeping.all?.single()?.since?.let { it > 0 } == true }
        h.ok()
        Hands.sees("The Harbor Game was changed meanwhile, so it was not deleted.")
        Thread.sleep(8000)
        assertEquals("what was recorded stays", listOf(r.id), all.map { it.id })
    }

    @Test
    fun aMenuOrAQuestionAboutWhatIsGoneCloses() {
        val c = h.channels[0]
        val p = later(c.key)
        val booked = booksElsewhere(c.key, p.s, p.e, "The Harbor Game")
        val drawn = tv.keeping.all!!.single()
        Hands.onMain { tv.sheets.show("recording") { RecordingMenu(drawn, null) } }
        h.goTo("Cancel recording")
        house { h.phone.removeRecording(booked.id) }
        Hands.sees("The Harbor Game was removed meanwhile.")
        Hands.until("the menu is gone") { !tv.sheets.any }

        val runs = house { h.phone.record(RecordRequest(c.key, 0, now + 900, "The Late Lamp", fromReel = true)) }
        Hands.until("it runs", 60_000) { tv.keeping.all?.any { it.id == runs.id && it.state == "recording" && it.since > 0 } == true }
        val running = tv.keeping.all!!.first { it.id == runs.id }
        Hands.onMain { tv.keeping.stops(running) }
        Hands.sees("Stop and keep")
        house { h.phone.stopRecording(runs.id) }
        Hands.sees("The Late Lamp is not being recorded anymore.")
        Hands.until("the question is gone") { !tv.sheets.any }
    }

    @Test
    fun deletingTheWatchedTakesOnlyWhatIsStillWatched() {
        val c = h.channels[0]
        val (a, b) = listOf(c to "The Late Lamp", h.channels[1] to "The Early Lamp").map { (on, name) -> kept(on.key, name) }
        for (r in listOf(a, b)) house { h.phone.seen(r.card.key, true) }
        Hands.until("both are watched") { tv.keeping.all?.count { it.card.seen } == 2 }
        val show = Show("lamps", "The Lamps", c.title, null, tv.keeping.all!!.filter { it.id in setOf(a.id, b.id) })
        Hands.onMain { tv.sheets.show("show") { ShowMenu(show) } }
        h.goTo("Delete 2 watched episodes")
        house { h.phone.seen(a.card.key, false) }
        Hands.until("this TV knows") { tv.keeping.all?.first { it.id == a.id }?.card?.seen == false }
        h.ok()
        Hands.sees("Deleting 1 episode of The Lamps. 1 episode of The Lamps was changed meanwhile, so it was not deleted.")
        Hands.eventually("the watched one goes", 25_000) { all.map { it.id } == listOf(a.id) }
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
