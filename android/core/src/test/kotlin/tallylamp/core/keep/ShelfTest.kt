package tallylamp.core.keep

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.WireJson
import tallylamp.core.settings.RecordingOrder
import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Feed
import tallylamp.core.wire.Program
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

private const val DAY = 86_400L

private fun rec(id: Long, start: Long, title: String = "The Late Lamp", state: String = "done", series: Long = 0, channel: String = "c:a", seen: Boolean = false, bytes: Long = 0, progress: Progress? = null, more: (Recording) -> Recording = { it }) =
    more(Recording(id, Card("r:$id", "recording", title, seen = seen, progress = progress), channel, "A", start, start + 3600, state, series = series, bytes = bytes))

private fun series(id: Long, title: String) = Series(id, title, "c:a", "A", Card("c:a", "channel", "A"), kept = 0, rule = SeriesRule("c:a", title), say = "")

class ShelfTest {
    @Test
    fun `of several that were not deleted it says how many, and why`() {
        val changed = Failed.Refused(409, "changed", "The Late Lamp was changed meanwhile, so it was not deleted.")
        val away = Failed.Unreachable(Failed.GONE, "Can't reach the server.")
        val episodes = listOf(rec(1, 10), rec(2, 20), rec(3, 30))
        val show = "The Late Lamp"
        assertNull(notDeleted(episodes, emptyList(), show))
        assertEquals("1 episode of The Late Lamp was changed meanwhile, so it was not deleted.", notDeleted(episodes, listOf(episodes[1] to changed), show))
        assertEquals("2 episodes of The Late Lamp were changed meanwhile, so they were not deleted.", notDeleted(episodes, episodes.drop(1).map { it to changed }, show))
        assertEquals("also where only one was watched", "1 episode of The Late Lamp was changed meanwhile, so it was not deleted.", notDeleted(episodes.take(1), listOf(episodes[0] to changed), show))
        val mixed = listOf(rec(1, 10), rec(2, 20, "Quiz"))
        assertEquals("2 recordings were changed meanwhile, so they were not deleted.", notDeleted(mixed, mixed.map { it to changed }))
        assertEquals("of one, the house's own sentence", changed.say, notDeleted(mixed.take(1), listOf(mixed[0] to changed)))
        assertEquals("what else went wrong says more", away.say, notDeleted(episodes, listOf(episodes[0] to changed, episodes[1] to away), show))
    }

    @Test
    fun `a series stands together, the unwatched before the watched and the newest first`() {
        val k = shelve(
            listOf(rec(1, 10, series = 7, bytes = 5), rec(2, 20, series = 7, bytes = 5, seen = true), rec(3, 30, series = 7), rec(4, 40, series = 7, state = "scheduled"), rec(5, 50, "Quiz")),
            listOf(series(7, "The Late Lamp")),
        )
        assertEquals(listOf(3L, 1L, 2L), k.shows.single().episodes.map { it.id })
        assertEquals(2, k.shows.single().unseen)
        assertEquals(10L, k.shows.single().bytes)
        assertEquals(listOf(5L), k.single.map { it.id })
        assertEquals(listOf(4L), k.coming.map { it.id })
    }

    @Test
    fun `one that runs late ends when the recorder stops, not when the program does`() {
        assertEquals(3610L, rec(1, 10).ends)
        assertEquals(3610L + 30 * 60, rec(1, 10, state = "recording") { it.copy(padStop = 30) }.ends)
    }

    @Test
    fun `an ended series stays together, a new one is there before it has anything, and two parts of an evening are no show`() {
        val k = shelve(listOf(rec(1, 10), rec(2, 10 + DAY, "Late Lamp!"), rec(3, 30, "Quiz", channel = "c:b"), rec(4, 40, "Quiz", channel = "c:b")), listOf(series(7, "Morning")))
        assertEquals(listOf("The Late Lamp" to 2, "Morning" to 0), k.shows.map { it.title to it.episodes.size })
        assertNull(k.shows[0].series)
        assertEquals(listOf(4L, 3L), k.single.map { it.id })
    }

    @Test
    fun `what somebody has just taken away is gone at once, and a rule that was ended leaves its episodes`() {
        val all = listOf(rec(1, 10, series = 7), rec(2, 10 + DAY, series = 7), rec(3, 50, "Quiz"))
        val k = shelve(all, listOf(series(7, "The Late Lamp")), gone = setOf(3), ended = setOf(7))
        assertEquals(0, k.single.size)
        assertNull(k.shows.single().series)
        assertEquals(2, k.shows.single().episodes.size)
    }

    @Test
    fun `a part that rounds to the whole length is not said twice`() {
        assertEquals("1 minute, partial", lengthOf(rec(1, 100, state = "partial") { it.copy(stop = 160, secs = 50) }))
        assertEquals("1 minute of 1 hour", lengthOf(rec(1, 100, state = "partial") { it.copy(stop = 3700, secs = 60) }))
    }

    @Test
    fun `the order is the one somebody chose`() {
        val all = listOf(rec(1, 10, "Zebra", channel = "c:1", bytes = 9), rec(2, 90, "The Apple", channel = "c:2", bytes = 1), rec(3, 50, "Mango", channel = "c:3", bytes = 5))
        fun ids(o: RecordingOrder) = shelve(all, emptyList(), o).single.map { it.id }
        assertEquals(listOf(2L, 3L, 1L), ids(RecordingOrder.DATE))
        assertEquals(listOf(2L, 3L, 1L), ids(RecordingOrder.NAME))
        assertEquals(listOf(1L, 3L, 2L), ids(RecordingOrder.SIZE))
        val waits = shelve(listOf(rec(1, 10, state = "scheduled"), rec(2, 90, state = "waiting"), rec(3, 5, state = "missed"), rec(4, 7, state = "recording")), emptyList())
        assertEquals("what waits for the line comes first", listOf(2L, 1L), waits.coming.map { it.id })
        assertEquals(listOf(4L) to listOf(3L), waits.running.map { it.id } to waits.missed.map { it.id })
    }

    @Test
    fun `play goes on with what was begun, then with the newest that is new`() {
        fun p(pos: Double, at: Long) = Progress(pos, 100.0, at)
        val list = listOf(rec(1, 10, series = 7, progress = p(50.0, 5)), rec(2, 20, series = 7, progress = p(50.0, 9)), rec(3, 30, series = 7, progress = p(2.0, 99)))
        assertEquals(2L, shelve(list, listOf(series(7, "x"))).shows[0].next!!.id)
        assertEquals(3L, shelve(list.map { it.copy(card = it.card.copy(progress = null)) }, listOf(series(7, "x"))).shows[0].next!!.id)
        assertNull(shelve(emptyList(), listOf(series(7, "x"))).shows[0].next)
    }

    @Test
    fun `a child is offered nothing the house would refuse`() {
        val forbidden = setOf(Does.AGAIN, Does.HOLD, Does.LET_GO, Does.COMES_FIRST, Does.GIVES_WAY, Does.TIMES, Does.STOP, Does.END_SERIES, Does.CANCEL, Does.DROP, Does.OFF_LIST, Does.DELETE)
        for (state in listOf("scheduled", "recording", "waiting", "done", "partial", "missed")) {
            val r = rec(1, 10, state = state, series = 3) { it.copy(goes = "Goes on January 9", since = 12) }
            assertEquals(state, emptySet<Does>(), does(r, grown = false).toSet() intersect forbidden)
            assertTrue("$state: a grown-up can take it away", does(r, grown = true).last() in setOf(Does.CANCEL, Does.DROP, Does.OFF_LIST, Does.DELETE))
        }
    }

    @Test
    fun `what can be done goes with what it is`() {
        fun of(state: String, more: (Recording) -> Recording = { it }) = does(rec(1, 10, state = state, more = more), true)
        assertEquals(listOf(Does.FROM_START, Does.LIVE, Does.TIMES, Does.STOP, Does.DROP), of("recording") { it.copy(since = 11) })
        assertEquals("nothing has come in yet: no beginning, and nothing to keep or delete", listOf(Does.LIVE, Does.TIMES, Does.CANCEL), of("recording"))
        assertEquals(listOf(Does.COMES_FIRST, Does.TIMES, Does.CANCEL), of("scheduled"))
        assertEquals(listOf(Does.PLAY, Does.SEEN, Does.GOES, Does.DELETE), of("done"))
        assertEquals(listOf(Does.RESUME, Does.FROM_START, Does.SEEN, Does.GOES, Does.DELETE), of("done") { it.copy(card = it.card.copy(progress = Progress(50.0, 100.0, 1))) })
        assertEquals(listOf(Does.AGAIN, Does.OFF_LIST), of("missed"))
        val others = setOf(Does.BESIDE, Does.ELSEWHERE)
        assertEquals("beside what is on, and in another app", others, does(rec(1, 10, state = "done"), grown = false, beside = true, elsewhere = true).toSet() intersect others)
        assertEquals("only what is here", emptySet<Does>(), does(rec(1, 10, state = "scheduled"), grown = true, beside = true, elsewhere = true).toSet() intersect others)
        assertEquals("a part of it is here", listOf(Does.PLAY, Does.SEEN, Does.DELETE), of("waiting") { it.copy(card = it.card.copy(play = Target("r:1"))) })
        assertEquals("18 minutes of 1 hour", lengthOf(rec(1, 0, state = "partial") { it.copy(secs = 1080) }))
        // A minute that misses some seconds is not "1 minute of 1 minute".
        assertEquals("1 minute, partial", lengthOf(rec(1, 0, state = "partial") { it.copy(stop = it.start + 60, secs = 45) }))
    }

    @Test
    fun `what a press offered to delete is not what has become more since, and what is gone is not counted`() {
        val booked = rec(1, 10, state = "scheduled")
        val running = rec(1, 10, state = "recording") { it.copy(since = 10) }
        val seen = rec(2, 20, seen = true)
        val unseen = rec(2, 20)
        assertEquals("a booking that has begun since", emptyList<Recording>() to listOf(booked), stillOffered(listOf(booked), listOf(running)))
        assertEquals("one that was recorded to its end meanwhile", emptyList<Recording>() to listOf(booked), stillOffered(listOf(booked), listOf(rec(1, 10))))
        assertEquals("one that ran when it was offered", listOf(running) to emptyList<Recording>(), stillOffered(listOf(running), listOf(rec(1, 10))))
        assertEquals("gone: in neither", emptyList<Recording>() to emptyList<Recording>(), stillOffered(listOf(booked), emptyList()))
        assertEquals("unwatched since", emptyList<Recording>() to listOf(seen), stillOffered(listOf(seen), listOf(unseen), watched = true))
        assertEquals("of no matter where watched was not said", listOf(seen) to emptyList<Recording>(), stillOffered(listOf(seen), listOf(unseen)))
    }

    @Test
    fun `a removal that waits is not carried out over what somebody else changed meanwhile`() {
        val was = listOf(rec(1, 10, state = "scheduled"), rec(2, 20, state = "scheduled"))
        fun moved(was: List<Recording>, now: List<Recording>) = movedOf(was, now) { "$it changed" }
        assertNull("the echo of one's own press reads the same", moved(was, was))
        assertNull("one of two is gone: the other one still waits", moved(was, was.drop(1)))
        assertEquals("", moved(was, listOf(rec(3, 90))))
        for (other in listOf(was[0].copy(stop = was[0].stop + 600), was[0].copy(must = true), was[0].copy(keep = true), was[0].copy(goAfter = 3))) {
            assertEquals("1 changed", moved(was.take(1), listOf(other, was[1])))
            assertNull("the other one is as it was, and still goes", moved(was, listOf(other, was[1])))
        }
        assertNull("watched meanwhile is no change of it", moved(was, listOf(was[0].copy(card = was[0].card.copy(seen = true)), was[1])))
        // Where the house gives a stamp, that alone counts: it knows of changes that are not seen here, and what only time changes is none.
        val stamped = was.map { it.copy(stamp = "a${it.id}") }
        assertNull(moved(stamped, stamped.map { it.copy(stop = it.stop + 60, state = "recording") }))
        assertEquals("2 changed", moved(stamped, stamped.map { it.copy(stamp = "b") }))
    }

    @Test
    fun `a sentence about a booking holds while that one is booked as it was`() {
        val made = rec(1, 10, state = "scheduled")
        assertTrue(stillBooked(made, listOf(made.copy(state = "recording"))))
        assertFalse(stillBooked(made, emptyList()))
        assertFalse("another booking under another id is another one", stillBooked(made, listOf(made.copy(id = 2))))
        assertFalse(stillBooked(made, listOf(made.copy(state = "done"))))
        assertFalse(stillBooked(made, listOf(made.copy(stop = made.stop + 60))))
        assertFalse(stillBooked(made, listOf(made.copy(clash = "Overlaps another recording"))))
    }

    @Test
    fun `a line of a menu takes the booking it was drawn for, as it was drawn, and nothing in its place`() {
        val program = Span(3600, 7200, "The Late Lamp")
        fun booked(id: Long, from: Long = 3600, to: Long = 7200, state: String = "scheduled") = rec(id, from, state = state) { it.copy(stop = to, since = if (state == "recording") from else 0) }
        val drawn = booked(1)
        assertEquals(Take.Remove(drawn), takeOf(drawn, listOf(drawn), program))
        assertEquals("the program's own that has begun meanwhile is stopped, which asks first", Take.Stop(booked(1, state = "recording")), takeOf(drawn, listOf(booked(1, state = "recording")), program))
        assertEquals("another one stands where it stood", Take.Changed, takeOf(drawn, listOf(booked(2)), program))
        assertEquals("nothing does", Take.Gone, takeOf(drawn, listOf(booked(3, 20_000, 30_000)), program))
        assertEquals("other hours than the line said", Take.Changed, takeOf(drawn, listOf(booked(1, to = 9000)), program))
        assertEquals("over by now, so there is something to lose", Take.Changed, takeOf(drawn, listOf(booked(1, state = "done")), program))
        val stretch = booked(4, 6300, 7200)
        assertEquals(Take.Remove(stretch), takeOf(stretch, listOf(stretch), program))
        assertEquals("the line said Cancel, and now there is something to delete", Take.Changed, takeOf(stretch, listOf(booked(4, 6300, 7200, "recording")), program))
        val game = Span(3600, 7200, "Comets at Vipers", "e:1")
        assertEquals("a game is booked anew on another feed", Take.Changed, takeOf(drawn, listOf(booked(5).copy(channel = "c:b", event = "e:1")), game))
    }

    @Test
    fun `the button finds what runs on a channel`() {
        val all = listOf(rec(1, 10, state = "done"), rec(2, 20, state = "recording"), rec(3, 900, state = "scheduled"))
        assertEquals(2L, all.runningOn("c:a")!!.id)
        assertNull(all.runningOn("c:b"))
    }
}

class RuleClockTest {
    private val ny = ZoneId.of("America/New_York")
    private val gmt = ZoneId.of("GMT")
    private val london = ZoneId.of("Europe/London")
    private fun t(text: String, zone: ZoneId = ny) = java.time.LocalDateTime.parse(text).atZone(zone).toEpochSecond()
    private val now = t("2026-12-26T12:00:00") // a Saturday
    private val weekdays = setOf(1, 2, 3, 4, 5)

    @Test
    fun `a screen in the household's zone says an evening rule as it stands`() {
        assertEquals(Wall(18 * 60 + 15, weekdays), RuleClock.here(Wall(18 * 60 + 15, weekdays), ny, ny, now))
        assertEquals(Wall(18 * 60 + 15, weekdays), RuleClock.there(Wall(18 * 60 + 15, weekdays), ny, ny, now))
    }

    @Test
    fun `after midnight the household counts the evening before, and a screen the calendar's day`() {
        // Chosen on the screen: a quarter past midnight on weekdays. The server's evening of Sunday to Thursday.
        val sent = RuleClock.there(Wall(15, weekdays), ny, ny, now)
        assertEquals(Wall(15, setOf(0, 1, 2, 3, 4)), sent)
        assertEquals(Wall(15, weekdays), RuleClock.here(sent, ny, ny, now))
        assertEquals("every day stays every day", Wall(15, emptySet()), RuleClock.there(Wall(15, emptySet()), ny, ny, now))
    }

    @Test
    fun `a screen in another zone says and sends its own hour and days`() {
        // 2 AM on Monday in GMT is 9 PM on Sunday in New York.
        assertEquals(Wall(21 * 60, setOf(0)), RuleClock.there(Wall(2 * 60, setOf(1)), gmt, ny, now))
        assertEquals(Wall(2 * 60, setOf(1)), RuleClock.here(Wall(21 * 60, setOf(0)), ny, gmt, now))
        assertEquals(Wall(18 * 60 + 15, weekdays), RuleClock.here(Wall(13 * 60 + 15, weekdays), ny, gmt, now))
        assertEquals(Wall(13 * 60 + 15, weekdays), RuleClock.there(Wall(18 * 60 + 15, weekdays), gmt, ny, now))
    }

    @Test
    fun `over a change to daylight saving time the rule keeps the household's hour and the screen says what that is then`() {
        val rule = Wall(20 * 60, emptySet())
        // New York goes forward on March 14 2027, London on March 28: between, they are four hours apart and not five.
        assertEquals(Wall(1 * 60, emptySet()), RuleClock.here(rule, ny, london, t("2027-03-01T12:00:00")))
        assertEquals(Wall(0, emptySet()), RuleClock.here(rule, ny, london, t("2027-03-20T12:00:00")))
        val moments = RuleClock.next(rule, ny, t("2027-03-13T12:00:00"))
        assertEquals("the hour of the wall is the same, the day in between an hour short", listOf(t("2027-03-13T20:00:00"), t("2027-03-14T20:00:00")), moments.take(2))
        assertEquals(23 * 3600L, moments[1] - moments[0])
    }

    @Test
    fun `the server's sentence stands where this clock agrees, and is written here where it does not`() {
        val says = Say(zone = gmt)
        val rule = SeriesRule("c:a", "Lumen 6 PM", nights = listOf(1, 2, 3, 4, 5), at = "13:15", minutes = 60)
        val server = "Lumen 6 PM, Mondays to Fridays from 1:15 PM to 2:15 PM on Lumen, keeps all episodes."
        assertEquals(server, RuleClock.says(rule, server, "Lumen", Say(zone = ny), ny, now))
        assertEquals("Lumen 6 PM, Mondays to Fridays from 6:15 PM to 7:15 PM on Lumen, keeps all episodes.", RuleClock.says(rule, server, "Lumen", says, ny, now))
        val unnamed = SeriesRule("c:a", "Lumen", at = "13:15", minutes = 60)
        assertEquals("called after its channel, it is said once", "Every day from 6:15 PM to 7:15 PM on Lumen, keeps all episodes.", RuleClock.says(unnamed, "Every day from 1:15 PM to 2:15 PM on Lumen, keeps all episodes.", "Lumen", says, ny, now))
        val show = SeriesRule("c:a", "Porch Light", nights = listOf(1, 3), at = "23:00", keep = "last", keepN = 5, must = true)
        assertEquals(
            "Porch Light, Tuesdays and Thursdays around 4 AM on Lumen, new episodes, keeps the latest 5, records even if someone is watching",
            RuleClock.says(show, "Porch Light, Mondays and Wednesdays around 11 PM on Lumen, new episodes, keeps the latest 5", "Lumen", says, ny, now),
        )
        val named = SeriesRule("c:a", "Porch Light", names = listOf("Ada Park"), at = "20:00", every = true)
        assertEquals("Porch Light, any night with Ada Park around 01:00 on Lumen, including repeats, keeps all episodes", RuleClock.says(named, "x", "Lumen", Say(h24 = true, zone = gmt), ny, now))
        assertEquals("a rule for any time names no hour", "as it was", RuleClock.says(SeriesRule("c:a", "Porch Light"), "as it was", "Lumen", says, ny, now))
    }

    @Test
    fun `recording hours over midnight say the day they end on, and a moment of another day says which`() {
        val says = Say(zone = ny)
        assertEquals("8:00 to 9:00 PM", says.times(t("2026-12-26T20:00:00"), t("2026-12-26T21:00:00")))
        assertEquals("11:00 PM to 12:00 AM", says.times(t("2026-12-26T23:00:00"), t("2026-12-27T00:00:00")))
        assertEquals("11:15 PM to 12:15 AM Sun", says.times(t("2026-12-26T23:15:00"), t("2026-12-27T00:15:00")))
        // Stopped within the minute it began: one time, not the same one twice.
        assertEquals("7:47 AM", says.times(t("2026-12-26T07:47:05"), t("2026-12-26T07:47:45")))
        val stamp = "\u001f" + t("2026-12-27T00:15:00") + "\u001f"
        assertEquals("by its name: \"tomorrow\" counted from another day than today would be wrong", "Stopped at 12:15 AM Sun.", says.written("Stopped at $stamp.", "Stopped at 5:15 AM.", now))
        assertEquals("Stopped at 12:15 AM.", says.written("Stopped at $stamp.", "", t("2026-12-27T00:05:00")))
        assertEquals("a sentence with no time is shown as it is", "Deletes on January 9", says.written("", "Deletes on January 9", now))
        assertEquals("New York time", Say.zoneName(ny))
    }
}

class OwnTimeTest {
    private val ny = ZoneId.of("America/New_York")
    private val says = Say(zone = ny)
    private fun t(text: String) = ZonedDateTime.parse("${text}[America/New_York]").toEpochSecond()
    private val now = t("2026-12-26T12:00:00-05:00") // a Saturday

    @Test
    fun `the form says the channel and the hours once, and a name somebody typed`() {
        val c = Card("c:a", "channel", "Lumen")
        val once = OwnTime(c, day = LocalDate.of(2026, 12, 26), from = 18 * 60 + 15)
        assertEquals("Lumen. Today, 6:15 to 7:15 PM.", once.comes(says, now))
        assertEquals("Porch Light. Today, 6:15 to 7:15 PM.", once.copy(name = " Porch Light ").comes(says, now))
        assertEquals("Lumen. Today, 6:15 PM.", once.comes(says, now, reminds = true))
        // The 26th is a Saturday.
        assertEquals("Lumen. Weekdays, 6:15 to 7:15 PM. Next: Monday.", once.copy(nights = setOf(1, 2, 3, 4, 5)).comes(says, now))
        assertEquals("Lumen. Every day, 11:45 PM to 12:45 AM. Next: today.", once.copy(from = 23 * 60 + 45, nights = emptySet()).comes(says, now))
    }

    @Test
    fun `a saved name that was made from the channel is not taken for typed when the form is opened again`() {
        val at = t("2026-12-28T18:15:00-05:00")
        fun saved(title: String) = Recording(7, Card("r:7", "recording", title), "c:a", "Lumen", at, at + 3600, "scheduled")
        for (made in listOf("Lumen", "Lumen 6:15 PM", "Lumen 18:15", "Lumen 6:15\u00a0PM")) { // with an hour by either clock, as they were made before
            val form = OwnTime.of(saved(made), says)
            assertEquals(made, "Lumen. Today, 6:15 to 7:15 PM.", form.copy(day = LocalDate.of(2026, 12, 26)).comes(says, now))
            assertEquals("a rule that moves to another channel takes its name along", "Harbor", form.copy(channel = Card("c:b", "channel", "Harbor")).title())
        }
        for (typed in listOf("Porch Light", "Lumen at night", "Lumen 2", "Harbor 6:15 PM")) assertEquals(typed, OwnTime.of(saved(typed), says).copy(from = 60).title())
        val rule = Series(3, "Lumen 6:15 PM", "c:a", "Lumen", Card("c:a", "channel", "Lumen"), kept = 0, rule = SeriesRule("c:a", "Lumen 6:15 PM", at = "18:15", minutes = 60, nights = listOf(1, 2, 3, 4, 5)), say = "")
        assertEquals("Lumen. Weekdays, 6:15 to 7:15 PM. Next: Monday.", OwnTime.of(rule, now, says, ny).comes(says, now))
    }

    @Test
    fun `a recording without a name is called after its channel without an hour`() {
        val c = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 12, 26), from = 6 * 60 + 15)
        assertEquals(listOf("Lumen", "Porch Light"), listOf(c.title(), c.copy(name = " Porch Light ").title()))
        assertEquals("Lumen", c.copy(nights = emptySet()).rule(says, ny, now).title)
    }

    @Test
    fun `recordings that go by their channel are one show only with those of their hour`() {
        val says = Say(zone = ZoneId.of("GMT"))
        fun own(id: Long, at: String) = rec(id, java.time.Instant.parse("${at}Z").epochSecond, "A").let { it.copy(card = it.card.copy(sub = "A", starts = it.start)) }
        val all = listOf(own(1, "2026-12-24T18:00:00"), own(2, "2026-12-25T18:00:00"), own(3, "2026-12-24T21:00:00"), own(4, "2026-12-25T21:00:00"), own(5, "2026-12-25T23:00:00"))
        val k = shelve(all, emptyList(), says = says)
        assertEquals(listOf("A at 9:00 PM" to listOf(4L, 3L), "A at 6:00 PM" to listOf(2L, 1L)), k.shows.map { s -> s.title to s.episodes.map { it.id } })
        assertEquals("one of an hour of its own stands alone", listOf(5L), k.single.map { it.id })
        // A weekly rule of the channel's name is called with its hour as well, on this screen's clock; a show that goes by a name is not.
        fun weekly(title: String, minutes: Int) = series(9, title).let { it.copy(rule = it.rule.copy(at = "18:00", minutes = minutes)) }
        assertEquals("A at 11:00 PM", seriesName(weekly("A", 60), says, ny, now))
        assertEquals("Quiz", seriesName(weekly("Quiz", 60), says, ny, now))
        assertEquals("by its episodes, not by the clock", "A", seriesName(weekly("A", 0), says, ny, now))
        assertEquals("A at 11:00 PM", shelve(emptyList(), listOf(weekly("A", 60)), says = says, named = { seriesName(it, says, ny, now) }).shows.single().title)
    }

    @Test
    fun `all episodes of an ended series are where they stand now, or nowhere`() {
        val at = t("2026-12-20T18:00:00-05:00")
        val kept = listOf(rec(1, at, series = 7), rec(2, at + 86400, series = 7))
        assertEquals("7", shelve(kept, listOf(series(7, "The Late Lamp"))).showOf(kept[0]))
        val after = shelve(kept, emptyList())
        assertEquals("by their name now", after.shows.single().id, after.showOf(kept[0]))
        assertNull("one alone has no page of a show", shelve(kept.take(1), emptyList()).showOf(kept[0]))
        // One that is still to come leads to its rule.
        val coming = rec(3, at, state = "scheduled", series = 7)
        assertEquals("7", shelve(listOf(coming), listOf(series(7, "The Late Lamp"))).showOf(coming))
    }

    @Test
    fun `the half of the day stays with its hour where a sentence wraps`() {
        assertEquals("It runs until 6:44\u00a0AM, or 11:00\u00a0PM.", Say.together("It runs until 6:44 AM, or 11:00 PM."))
        assertEquals("Watch 2 AMC films", Say.together("Watch 2 AMC films"))
        assertEquals(listOf("Waiting for Lumen to finish.", "Skipped.", ""), listOf("Waiting for Lumen to finish", "Skipped.", "").map(Say::sentence))
        assertEquals("what trails off has its end already", "Saving reminder\u2026", Say.sentence("Saving reminder\u2026"))
    }

    @Test
    fun `an hour that a name ends on is not said a second time`() {
        assertEquals("Overlaps Lumen 11:15 PM. Only one.", Say.once("Overlaps Lumen 11:15 PM at 11:15 PM. Only one."))
        assertEquals("Overlaps Lumen 23:15, so later.", Say.once("Overlaps Lumen 23:15 at 23:15, so later."))
        for (other in listOf("Overlaps Lumen 1:15 PM at 11:15 PM.", "Overlaps Lumen 11:15 PM at 1:15 PM.", "Overlaps The Game at 8:00 AM.")) assertEquals(other, Say.once(other))
    }

    @Test
    fun `the minutes turn round their own hour, and the hour stays as it was set`() {
        fun t(h: Int, m: Int) = h * 60 + m
        assertEquals(t(6, 15), turnsMinutes(t(6, 10), 1))
        assertEquals(t(6, 0), turnsMinutes(t(6, 55), 1))
        assertEquals(t(6, 55), turnsMinutes(t(6, 0), -1))
        assertEquals(t(23, 0), turnsMinutes(t(23, 55), 1))
        // From between two fives it goes to the one on that side.
        assertEquals(t(6, 10), turnsMinutes(t(6, 7), 1))
        assertEquals(t(6, 5), turnsMinutes(t(6, 7), -1))
    }

    @Test
    fun `a time of one's own is that hour of that day, also on the day the clock is changed`() {
        val o = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 11, 1), from = 60 * 20, minutes = 90) // the clock went back that morning
        assertEquals(t("2026-11-01T20:00:00-05:00"), o.start(ny))
        assertEquals(t("2026-11-01T21:30:00-05:00"), o.stop(ny))
        assertEquals("Lumen", o.title())
        assertEquals("That time has already passed", o.wrong(ny, now))
        assertEquals("Choose a channel", o.copy(channel = null).wrong(ny, now))
        assertNull("again and again it is never over", o.copy(nights = setOf(1)).wrong(ny, now))
        val late = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 12, 31), from = 23 * 60 + 30, minutes = 60)
        assertEquals("through midnight", t("2027-01-01T00:30:00-05:00"), late.stop(ny))
    }

    @Test
    fun `an alert whose moment has passed cannot be set, however long the hidden duration would run`() {
        val o = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 12, 26), from = 11 * 60 + 40) // twenty minutes ago, for an hour
        assertNull("a recording still has something to keep", o.wrong(ny, now))
        assertEquals("That time has already passed", o.wrong(ny, now, reminds = true))
        assertNull(o.copy(from = 12 * 60 + 5).wrong(ny, now, reminds = true))
    }

    @Test
    fun `the form begins with what it was opened from`() {
        val c = Card("c:a", "channel", "Lumen")
        assertEquals(LocalDate.of(2026, 12, 26) to 12 * 60 + 5, OwnTime.empty(now + 7, says, c).let { it.day to it.from })
        val p = OwnTime.of(c, Program(t("2026-12-26T21:00:00-05:00"), t("2026-12-26T22:15:00-05:00"), "Porch Light"), says)
        assertEquals(listOf("Porch Light", 21 * 60, 75), listOf(p.name, p.from, p.minutes))
        val r = OwnTime.of(rec(9, t("2026-12-27T09:00:00-05:00"), "Early", state = "scheduled") { it.copy(padStart = 3, padStop = 0, must = true) }, says)
        assertEquals(9L to 0, r.recording to r.after)
        assertEquals("a zero is said, and not left out", """{"channel":"c:a","start":${r.start(ny)},"stop":${r.stop(ny)},"title":"Early","padStart":3,"padStop":0,"must":true}""", WireJson.encodeToString(RecordWrite.serializer(), r.write(says)))
        val rule = p.copy(nights = setOf(3, 1), before = 0).rule(says, ny, now)
        assertEquals(listOf<Any?>("21:00", 75, listOf(1, 3), 0, null), listOf(rule.at, rule.minutes, rule.nights, rule.padStart, rule.padStop))
        val back = OwnTime.of(Series(4, "Porch Light", "c:a", "Lumen", c, kept = 0, rule = rule, say = ""), now, says, ny)
        assertEquals(listOf<Any?>(21 * 60, 75, setOf(1, 3), 4L), listOf(back.from, back.minutes, back.nights, back.rule))
    }

    @Test
    fun `how long episodes stay is said in words, also a choice of a phone's`() {
        assertEquals("Keep all", Keeping.of(SeriesRule("c", "t")).label)
        val odd = Keeping.of(SeriesRule("c", "t", keep = "last", keepN = 12))
        assertEquals("Latest 12", odd.label)
        assertTrue(odd in Keeping.choices(odd))
        assertFalse(odd in Keeping.choices(Keeping("", 0)))
        assertEquals("2 weeks after watching", Keeping("watched", 14).label)
    }

    @Test
    fun `a time or a number of days that was chosen elsewhere is among the choices`() {
        // Without it the sheet marks nothing, and what holds cannot be seen or kept.
        assertEquals(listOf(null, 0, 5, 45), paddingChoices(listOf(0, 5), 45))
        assertEquals(listOf(null, 0, 3, 5), paddingChoices(listOf(0, 5), 3))
        assertEquals(listOf(null, 0, 5), paddingChoices(listOf(0, 5), null))
        assertEquals(listOf(null, 0, 5), paddingChoices(listOf(0, 5), 5))
        assertEquals(listOf(0, 1, 2, 3, 5, 7, 14, 30, 45, 60, 90, -1), goesChoices(45))
        assertEquals(goesChoices(0), goesChoices(30))
    }

    @Test
    fun `a single one can go after some days, and an episode goes by its show`() {
        val r = Recording(1, Card("r:1", "recording", "Quiz", play = tallylamp.core.wire.Target("r:1")), "c:a", "A", 1000, 2000, "done")
        assertTrue(Does.GOES in does(r, grown = true))
        assertTrue("one that stays has no day", Does.GOES !in does(r.copy(keep = true), grown = true))
        assertTrue(Does.GOES !in does(r.copy(series = 7), grown = true))
        assertTrue(Does.GOES !in does(r, grown = false))
        assertEquals(listOf("Default: never", "Default: after 14 days", "Never", "After 1 day"), listOf(goesSay(0), goesSay(0, 14), goesSay(-1, 14), goesSay(1)))
        assertEquals("what could not be read is not said to be anything", "Default", goesSay(0, null))
    }

    @Test
    fun `a game knows its recording by what that was asked for, and one of its hour only where nothing says so`() {
        fun game(key: String, begins: Long, ends: Long = begins + 3 * 3600) = EventCard(key = key, title = "Comets at Vipers", start = "", stop = "", feeds = listOf(Feed("c:a", "1", "")), hue = "sport", state = "later", begins = begins, ends = ends)
        val asked = rec(1, 10_000, "Comets at Vipers", "scheduled", channel = "c:z") { it.copy(event = "e:1") }
        val shown = rec(2, 10_600, "Hockey tonight", "scheduled")
        assertEquals("its hour is not known, and the recording has one", 1L, listOf(asked).keepingAll(game("e:1", 0, 0))?.id)
        assertEquals("of two, the one that was asked for", 1L, listOf(shown, asked).keepingAll(game("e:1", 10_000))?.id)
        assertNull("the same sides a day later", listOf(asked).keepingAll(game("e:2", 10_000)))
        assertNull("a program of one of its feeds that keeps one hour of three is not the game", listOf(shown).keepingAll(game("e:1", 10_000)))
        assertEquals("it is a part of it", listOf(2L), listOf(shown).partsOf(game("e:1", 10_000)).map { it.id })
        assertEquals("all of the hours is all of the game", 2L, listOf(shown).keepingAll(game("e:1", 10_600, 14_200))?.id)
        assertNull("that is over before it begins", listOf(shown).keepingAll(game("e:1", 20_000)))
        assertNull(listOf(asked.copy(state = "done")).keepingAll(game("e:1", 10_000)))
    }

    @Test
    fun `before the rules are read a show is not said to have none`() {
        val twice = listOf(rec(1, 0, series = 9), rec(2, 2 * 86400, series = 9))
        assertEquals(listOf(true), shelve(twice, emptyList(), ruled = false).shows.map { it.unsure })
        assertEquals(listOf(false), shelve(twice, emptyList()).shows.map { it.unsure })
    }
}

