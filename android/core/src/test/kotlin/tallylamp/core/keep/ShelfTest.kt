package tallylamp.core.keep

import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.WireJson
import tallylamp.core.settings.RecordingOrder
import tallylamp.core.wire.Card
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
        val forbidden = setOf(Does.HOLD, Does.LET_GO, Does.COMES_FIRST, Does.GIVES_WAY, Does.TIMES, Does.STOP, Does.END_SERIES, Does.CANCEL, Does.DROP, Does.OFF_LIST, Does.DELETE)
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
        assertEquals("nothing has come in yet, so there is no beginning", Does.LIVE, of("recording").first())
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
    fun `the button finds what is recorded of a channel and of a program`() {
        val all = listOf(rec(1, 10, state = "done"), rec(2, 20, state = "recording"), rec(3, 900, state = "scheduled"))
        assertEquals(2L, all.runningOn("c:a")!!.id)
        assertNull(all.runningOn("c:b"))
        assertEquals(3L, all.of("c:a", 900)!!.id)
        assertNull("over", all.of("c:a", 10))
    }
}

class OwnTimeTest {
    private val ny = ZoneId.of("America/New_York")
    private val says = Say(zone = ny)
    private fun t(text: String) = ZonedDateTime.parse("${text}[America/New_York]").toEpochSecond()
    private val now = t("2026-12-26T12:00:00-05:00") // a Saturday

    @Test
    fun `a time of one's own is that hour of that day, also on the day the clock is changed`() {
        val o = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 11, 1), from = 60 * 20, minutes = 90) // the clock went back that morning
        assertEquals(t("2026-11-01T20:00:00-05:00"), o.start(ny))
        assertEquals(t("2026-11-01T21:30:00-05:00"), o.stop(ny))
        assertEquals("Lumen 8:00 PM", o.title(says))
        assertEquals("That time has already passed", o.wrong(ny, now))
        assertEquals("Choose a channel", o.copy(channel = null).wrong(ny, now))
        assertNull("again and again it is never over", o.copy(nights = setOf(1)).wrong(ny, now))
        val late = OwnTime(Card("c:a", "channel", "Lumen"), day = LocalDate.of(2026, 12, 31), from = 23 * 60 + 30, minutes = 60)
        assertEquals("through midnight", t("2027-01-01T00:30:00-05:00"), late.stop(ny))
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
        val rule = p.copy(nights = setOf(3, 1), before = 0).rule(says)
        assertEquals(listOf<Any?>("21:00", 75, listOf(1, 3), 0, null), listOf(rule.at, rule.minutes, rule.nights, rule.padStart, rule.padStop))
        val back = OwnTime.of(Series(4, "Porch Light", "c:a", "Lumen", c, kept = 0, rule = rule, say = ""), now, says)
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
}
