package tallylamp.core.watch

import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.MenuButton
import tallylamp.core.tune.EVENING
import tallylamp.core.tune.Phase
import tallylamp.core.tune.Place
import tallylamp.core.tune.TunerState
import tallylamp.core.tune.channel
import tallylamp.core.wire.Card
import tallylamp.core.wire.Chapter
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Program
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.PromptOption
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Session
import tallylamp.core.watch.Way.DOWN
import tallylamp.core.watch.Way.LEFT
import tallylamp.core.watch.Way.RIGHT
import tallylamp.core.watch.Way.UP

/** What lies over the picture, without the picture. */
class WatchTest {
    // ---- the bar ----

    private val rows = mapOf(
        BarRow.TIME to Things(emptyList()),
        BarRow.PLAY to Things(listOf(false, true, true, true, true, true), first = 1), // Live cannot be pressed on a channel that is live
        BarRow.RECENTS to Things(listOf(true, true, true), first = 1),
        BarRow.BUTTONS to Things(List(5) { true }),
    )

    private fun Over.go(vararg ways: Way) = ways.fold(this) { o, w -> o.moved(w, rows) }

    @Test
    fun `OK and OK again is the channel before, and the rows stand in their order`() {
        val open = Over().bar(BarRow.RECENTS, at = 1)
        assertEquals(BarRow.RECENTS to 1, open.row to open.at())
        assertEquals("Play, and not Live", BarRow.PLAY to 1, open.go(UP).run { row to at() })
        assertEquals("the line of time over it", BarRow.TIME, open.go(UP, UP).row)
        assertEquals("and nothing over that", BarRow.TIME, open.go(UP, UP, UP).row)
        assertEquals(BarRow.BUTTONS to 0, open.go(DOWN, DOWN).run { row to at() })
        assertEquals("each row keeps its place while the bar is open", BarRow.RECENTS to 2, open.go(RIGHT, DOWN, RIGHT, UP).run { row to at() })
        assertEquals("the ends are ends", 2, open.go(RIGHT, RIGHT, RIGHT, RIGHT).at())
        assertEquals("what cannot be pressed is passed over", 1, open.go(UP, LEFT, LEFT).at())
    }

    @Test
    fun `when a row has nothing in it nobody gets stuck there`() {
        val film = rows - BarRow.RECENTS
        assertEquals(BarRow.BUTTONS, Over().bar(BarRow.PLAY, 1).moved(DOWN, film).row)
        assertEquals("nobody has been on another channel yet", 0, Over().bar(BarRow.RECENTS, 1).settled(rows + (BarRow.RECENTS to Things(listOf(true)))).at())
        assertEquals("the last tile was taken out: the one beside it", 1, Over().bar(BarRow.RECENTS, 2).settled(rows + (BarRow.RECENTS to Things(listOf(true, true)))).at())
        assertEquals("Live, just reached, cannot be pressed any more", 1, Over().bar(BarRow.PLAY, 0).settled(rows).at())
    }

    @Test
    fun `the present channel is no tile, and the one before it is the first`() {
        val s = TunerState(card = channel(1), previous = channel(7), recents = listOf(channel(1), channel(3), channel(7), channel(4)))
        assertEquals(listOf(7, 3, 4), recentsOf(s).map { it.number })
        assertEquals(emptyList<Card>(), recentsOf(TunerState(card = channel(1))))
    }

    // ---- the line of time ----

    private val a = Program(EVENING - 5400, EVENING - 1800, "Low Tide")
    private val b = Program(EVENING - 1800, EVENING + 1800, "Evening Watch")
    private val c = Program(EVENING + 1800, EVENING + 3600, "Late Watch")
    private val old = Program(EVENING - 9000, EVENING - 5400, "Noon")
    private fun live(start: Long = EVENING - 6000, catchup: Int = 0, ends: Long = 0) = LiveInfo(start, EVENING, ends, listOf(old, a, b, c), catchup)

    @Test
    fun `the line is the program, and reaches from the one before it to now`() {
        val now = TimeLine.of(live(), EVENING.toDouble(), EVENING - 6.0)
        assertEquals(b.s.toDouble() to b.e.toDouble(), now.from to now.to)
        assertEquals(0.5f, now.share(EVENING.toDouble()), 0.001f)
        val back = TimeLine.of(live(), EVENING.toDouble(), a.s + 60.0)
        assertEquals("both programs", a.s.toDouble() to b.e.toDouble(), back.from to back.to)
        assertEquals(listOf("Low Tide", "Evening Watch"), back.parts.map { it.name })
        assertEquals("Low Tide", back.part(a.s + 60.0)!!.name)
        val far = TimeLine.of(live(catchup = 7), EVENING.toDouble(), old.s + 60.0)
        assertEquals("a program of its own", old.s.toDouble() to old.e.toDouble(), far.from to far.to)
        assertEquals("the reel is all there is", EVENING - 6000.0, now.reach, 0.0)
        assertEquals("the archive goes on", Double.NEGATIVE_INFINITY, far.reach, 0.0)
    }

    @Test
    fun `something from the past ends with its program, and a channel without listings has a line too`() {
        val past = TimeLine.of(live(ends = a.e), a.s + 600.0, a.s + 100.0)
        assertEquals(a.s.toDouble() to a.e.toDouble(), past.from to past.to)
        assertEquals("what is to come in counts", a.e.toDouble(), past.until, 0.0)
        val bare = TimeLine.of(LiveInfo(EVENING - 90, EVENING), EVENING.toDouble(), EVENING - 6.0)
        assertEquals("not one that jumps with every minute", 1800.0, bare.to - bare.from, 0.0)
        assertEquals(emptyList<TimeLine.Part>(), bare.parts)
    }

    @Test
    fun `chapters are borders, and only those with a name are named`() {
        val film = TimeLine.of(6000.0, listOf(Chapter(0.0, "Chapter 1"), Chapter(900.0, "The harbor"), Chapter(4000.0, "12")))
        assertEquals(listOf("" to 900.0, "The harbor" to 4000.0, "" to 6000.0), film.parts.map { it.name to it.to })
        assertEquals(1, TimeLine.of(6000.0).parts.size)
    }

    @Test
    fun `a press is a step, and a held key runs faster and faster`() {
        val run = Run(from = 1000.0, step = 30.0, since = 5000)
        assertEquals(1030.0, run.at(5000), 0.0)
        assertEquals("nothing runs before the key repeats", 1030.0, run.at(5400), 0.0)
        assertEquals("four steps in the first second", 1150.0, run.at(6400), 0.1)
        val steps = (0..8).map { run.at(5400L + it * 1000) }.zipWithNext { x, y -> y - x }
        assertEquals("it never slows down", steps.sorted(), steps)
        assertTrue("two hours are crossed in the time somebody has patience for", run.at(5000 + 15_000) - 1000 > 7200)
        assertTrue(Run(1000.0, -10.0, 0).at(3000) < 990)
    }

    // ---- words ----

    @Test
    fun `facts are the ones that are true`() {
        fun q(w: Int, h: Int, fps: Double = 0.0, i: Boolean = false, range: String = "", measured: Boolean = true) = Quality(w, h, fps, 6240, interlace = i, range = range, measured = measured)
        assertEquals(listOf("1080i 59.94", "Dolby 5.1"), factsOf(q(1920, 1080, 29.97, i = true), 59.94, Heard("ac3", 6)))
        assertEquals("the fields are counted when nobody has said how many pictures", listOf("1080i 59.94"), factsOf(q(1920, 1080, 29.97, i = true), 0.0, null))
        assertEquals(listOf("1080p 23.98", "HDR10", "DTS 5.1"), factsOf(q(1920, 804, 23.976, range = "hdr10"), 0.0, Heard("dts", 6)))
        assertEquals(listOf("4K 50", "HLG", "Stereo", "6.2 Mb/s"), factsOf(q(3840, 2160, 50.0, range = "hlg"), 50.0, Heard("aac", 2), mbits = true))
        assertEquals(listOf("720 x 576 50"), factsOf(q(720, 576, 25.0, i = true), 50.0, null, numbers = true))
        assertEquals("a label is no fact", listOf("Stereo"), factsOf(q(1920, 1080, measured = false), 60.0, Heard("mp2", 2)))
    }

    @Test
    fun `languages have their names`() {
        assertEquals(listOf("English", "English", "English", "German", "German", "French", "Norwegian"), listOf("en", "eng", "en-US", "ger", "deu", "fre", "no").map(::languageOf))
        assertEquals(listOf("", "", "", "", ""), listOf("", "und", "qaa", "xq", "original").map(::languageOf))
        assertEquals("Spanish, says what is seen", soundName(Heard("aac", 2, "spa", role = "described"), 2))
        assertEquals("Sound 2", soundName(Heard("aac", 2), 2))
    }

    @Test
    fun `times are said as people say them`() {
        val t = Times(zone = TimeZone.getTimeZone("America/New_York"))
        val eight = 1_766_624_400L // Wed Dec 24, 2025, 8:00 PM there
        assertEquals("8:00 PM", t.clock(eight))
        assertEquals("8:00 to 9:30 PM", t.range(eight, eight + 5400))
        assertEquals("11:30 AM to 12:30 PM", t.range(eight - 30_600, eight - 27_000))
        assertEquals("20:00 to 21:30", Times(true, TimeZone.getTimeZone("America/New_York")).range(eight, eight + 5400))
        assertEquals("8:00:07 PM", t.exact(eight + 7))
        assertEquals("Tomorrow 1:00 AM", t.moment(eight + 5 * 3600, eight))
        assertEquals("Friday 8:00 PM", t.moment(eight + 2 * 86_400, eight))
        assertEquals("Wed Dec 17 8:00 PM", t.moment(eight - 7 * 86_400, eight))
        assertEquals(listOf("0:09", "4:18", "1:14:22"), listOf(9.0, 258.4, 4462.0).map(Times::span))
        assertEquals(listOf("1 min left", "24 min left", "2 h left", "1 h 10 min left"), listOf(20.0, 1440.0, 7200.0, 4200.0).map(Times::left))
    }

    // ---- the buttons ----

    @Test
    fun `the buttons stand as somebody put them, and a new one beside its neighbour`() {
        val all = MenuButton.entries.map { it.id }
        assertEquals(all, buttonsOf(emptyList(), emptyList()).map { it.id })
        assertEquals("what an older app had no idea of", listOf("sound", "picture", "versions", "search", "channels", "favorite", "record", "subtitles"), ordered(listOf("sound", "search", "a-later-one")).map { it.id }.filter { it in listOf("sound", "picture", "versions", "search", "channels", "favorite", "record", "subtitles") })
        assertFalse(MenuButton.LEAVE in buttonsOf(emptyList(), listOf("leave")))
        assertFalse(MenuButton.MULTIVIEW in buttonsOf(emptyList(), emptyList()) { it != MenuButton.MULTIVIEW })
    }

    @Test
    fun `a carried button passes the ones that are seen`() {
        val seen = buttonsOf(emptyList(), listOf("channels"))
        val once = carried(emptyList(), seen, "search", 1)
        assertEquals("over the one that is left out too", listOf("channels", "favorite", "search", "record"), once.take(4))
        assertEquals(once, carried(once, buttonsOf(once, listOf("channels")), "favorite", -1))
        assertEquals("and back", "search", buttonsOf(carried(once, buttonsOf(once, listOf("channels")), "search", -1), listOf("channels")).first().id)
    }

    // ---- the sleep timer ----

    @Test
    fun `the timer warns, goes quiet and is over`() {
        val at = SleepAt.Time(until = 100_000, minutes = 1)
        assertNull(sleeping(SleepAt.Never, 0, "a", 1.0))
        assertEquals(listOf(false, true, true, true), listOf(30_000L, 45_000L, 95_000L, 100_000L).map { sleeping(at, it, null, null)!!.warns })
        assertEquals(listOf(1f, 0.5f, 0f), listOf(50_000L, 94_000L, 100_000L).map { sleeping(at, it, null, null)!!.loud })
        assertTrue(sleeping(at, 100_001, null, null)!!.over)
        val end = SleepAt.End("m:a")
        assertNull("nobody knows yet when that is", sleeping(end, 0, "m:a", null))
        assertFalse(sleeping(end, 0, "m:a", 30.0)!!.over)
        assertTrue(sleeping(end, 0, "m:a", 0.0)!!.over)
        assertNull("somebody has put on something else", sleeping(end, 0, "c:b", 0.0))
    }

    // ---- questions ----

    @Test
    fun `a stray OK gives nothing away`() {
        fun ids(vararg o: String, default: String = o.last()) = answersOf(Prompt("p", "?", options = o.map { PromptOption(it, it) }, deadline = 0, default = default)).map { it.id }
        assertEquals(listOf("keep", "let"), ids("let", "keep"))
        assertEquals("also where no answer gives it back", listOf("keep", "back"), ids("back", "keep", default = "back"))
        assertEquals(listOf("skip", "switch"), ids("switch", "skip", default = "switch"))
        assertEquals(listOf("remind", "ask"), ids("ask", "remind"))
        assertTrue(isStill(Prompt("p", "Still watching?", options = listOf(PromptOption("keep", "Yes")), deadline = 0, default = "stop")))
        assertFalse(isStill(Prompt("p", "?", options = listOf(PromptOption("let", "Let them"), PromptOption("keep", "Keep watching")), deadline = 0, default = "keep")))
    }

    // ---- what comes after ----

    private val next = Card("s:otter/1/2", "episode", "Otter Lane")
    private fun episode(at: Double, phase: Phase = Phase.PLAYING, credits: Double = 1200.0, note: String = "") = TunerState(
        phase = phase, place = Place(at = at, duration = 1300.0),
        session = Session("i", "s:otter/1/1", "episode", "file", "", Card("s:otter/1/1", "episode", "Otter Lane"), 0.0, next = next, credits = credits, nextNote = note, quality = Quality(measured = false), path = ""),
    )

    @Test
    fun `the next episode is offered in the credits`() {
        assertEquals(After.Nothing, afterOf(episode(1100.0), true))
        assertEquals(After.Offer(next, true, ""), afterOf(episode(1201.0), true))
        assertEquals("who does not want that is only asked", After.Offer(next, false, ""), afterOf(episode(1201.0), false))
        assertEquals("one is missing in between", After.Offer(next, false, "Episode 2 is not in the library."), afterOf(episode(1201.0, note = "Episode 2 is not in the library."), true))
        assertEquals("closed", After.Nothing, afterOf(episode(1250.0), true, refused = "s:otter/1/1"))
        assertEquals("and at the end nothing begins by itself either", After.Over(next, false, ""), afterOf(episode(1300.0, Phase.ENDED), true, refused = "s:otter/1/1"))
        assertEquals("nobody knows where the credits are", After.Nothing, afterOf(episode(1290.0, credits = 0.0), true))
        assertEquals(After.Over(next, true, ""), afterOf(episode(1300.0, Phase.ENDED, credits = 0.0), true))
    }

    @Test
    fun `a program from the past rolls on without a question`() {
        val s = episode(0.0, Phase.ENDED).run { copy(place = Place(live = LiveInfo(EVENING - 7200, EVENING - 3600, ends = EVENING - 3600))) }
        assertEquals(After.RollsOn(next), afterOf(s, false))
        assertEquals("a live channel has no end", After.Nothing, afterOf(s.copy(place = Place(live = LiveInfo(EVENING - 7200, EVENING))), true))
    }
}
