package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.words.ROOM
import tallylamp.core.words.at
import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Feed
import tallylamp.core.wire.HistoryItem
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Side
import tallylamp.core.wire.Target
import tallylamp.core.words.Say
import tallylamp.core.keep.span

class MenusTest {
    private val now = 1000L
    private fun does(c: Card, m: Marked = Marked(), may: May = May()) = Menus.of(c, m, now, may).map { it.does }

    @Test
    fun aPosterHasPlayMyListWatchedMoreLikeThisAndNotForMe() {
        val film = Card("m:a", "film", "A")
        assertEquals(listOf(Do.PLAY, Do.OPEN, Do.LIST, Do.SEEN, Do.MORE, Do.LESS), does(film))
        val going = film.copy(progress = Progress(10.0, 100.0, 0))
        assertEquals("and what was begun has its beginning and a way out", listOf(Do.PLAY, Do.RESTART, Do.OPEN, Do.LIST, Do.SEEN, Do.FORGET, Do.MORE, Do.LESS), does(going))
        assertEquals("Resume", Menus.of(going, Marked(), now, May()).first().label)
    }

    @Test
    fun whatWasSaidIsTakenBackByTheSameLine() {
        val m = Marked().with(Of.LISTED, "s:a", Marked.YES).with(Of.TASTE, "s:a", Marked.MORE)
        val it = Menus.of(Card("s:a/1/2", "episode", "A"), m, now, May())
        assertTrue("an episode is on the list with its show", it.first { e -> e.does == Do.LIST }.on)
        assertEquals("Undo “More like this”", it.first { e -> e.does == Do.MORE }.label)
    }

    private fun of(p: ProgramNow, may: May = May(), m: Marked = Marked(), inGuide: Boolean = true) = Menus.program(p, m, now, may, inGuide)
    private val later = ProgramNow("Quiz", 2000, 3000)

    @Test
    fun whatIsToComeBeginsWithARemind() {
        assertEquals(listOf(Do.REMIND, Do.RECORD, Do.RECORD_ALL, Do.TIMES, Do.ABOUT), of(later).map { it.does })
        assertEquals("a child records nothing", listOf(Do.REMIND, Do.ABOUT), of(later, May(record = false)).map { it.does })
        assertEquals("5 minutes before", of(later).first().note)
        assertEquals("At start time", of(later.copy(before = 0)).first().note)
        assertEquals("the warning is longer than the wait, so it comes at once", "Right away", of(later.copy(start = now + 60)).first().note)
        assertEquals(Menus.CANCEL_REMINDER, of(later.copy(told = true)).first().label)
        assertEquals("Cancel recording", of(later.copy(recording = Recording(1, Card("r:1", "recording", "Quiz"), "c:a", "A", 2000, 3000, "scheduled")))[1].label)
        assertEquals("on a page there is a way into the guide", Do.IN_GUIDE, of(later, inGuide = false).let { it[it.size - 2].does })
        val card = Card("c:a", "program", "Quiz", sub = "Harbor News", starts = 2000, ends = 3000)
        assertFalse("its channel shows something else now", Menus.isOn(card.copy(starts = 100, ends = 900), now))
    }

    @Test
    fun whatIsOnIsWatchedFirst() {
        val on = ProgramNow("Quiz", 900, 1500)
        assertEquals(listOf("Watch", "Record"), of(on).take(2).map { it.label })
        assertEquals("nobody is reminded of what has begun", 0, of(on).count { it.does == Do.REMIND })
        assertEquals(listOf("Full screen", "Start over"), of(on.copy(here = true, kept = true)).take(2).map { it.label })
        assertEquals("Stop recording", of(on.copy(recording = Recording(1, Card("r:1", "recording", "Quiz"), "c:a", "A", 900, 1500, "recording")))[1].label)
    }

    @Test
    fun whatIsOverPlaysAsLongAsItsChannelHasIt() {
        val was = Card("c:a", "program", "Quiz", sub = "Harbor News", starts = 100, ends = 200, play = Target("c:a", start = 100, stop = 200))
        assertFalse(Menus.isOn(was, now))
        assertTrue(Menus.plays(was, now))
        assertEquals("Play", Menus.first(was, Marked(), now).label)
        assertFalse("nobody keeps it", Menus.plays(was.copy(play = null), now))
        val over = ProgramNow("Quiz", 100, 200, kept = true)
        assertEquals("and it can be kept for good", listOf("Watch from beginning", "Save as a recording", "Program details"), of(over).map { it.label })
        assertEquals("nobody has it any more: there is only something to read", listOf(Do.ABOUT), of(over.copy(kept = false)).map { it.does })
    }

    @Test
    fun whatTheLibraryHasOfAProgramIsNamed() {
        val film = Card("m:dune", "film", "Quiz", year = 1984)
        val it = of(later.copy(title = film))
        assertEquals(Menus.LIST to "", it.first { e -> e.does == Do.LIST }.let { e -> e.label to e.note })
        assertEquals("Quiz, 1984", it.first { e -> e.does == Do.OPEN }.note)
        assertEquals(Menus.UNLIST, of(later.copy(title = film), m = Marked().with(Of.LISTED, "m:dune", Marked.YES)).first { e -> e.does == Do.LIST }.label)
        assertEquals("called otherwise there, it says so", "The Quiz", of(later.copy(title = film.copy(title = "The Quiz"))).first { e -> e.does == Do.LIST }.note)
    }

    @Test
    fun aChannelHasTheSameMenuEverywhere() {
        assertEquals(
            listOf(Do.STAR, Do.PROGRAMS, Do.LISTS, Do.VERSIONS, Do.REMIND_AT, Do.RECORD_AT, Do.CHANGE, Do.LOCK, Do.START, Do.HIDE),
            Menus.channel(ChannelNow(false), May()).map { it.does },
        )
        assertEquals("and what is done once in years is behind one line", listOf(Do.NAME, Do.NUMBER, Do.LOGO, Do.SHIFT, Do.LISTINGS), Menus.changes(ChannelNow(false)).map { it.does })
        assertEquals("where a list is sorted by hand", 1, Menus.channel(ChannelNow(false, moves = true), May()).count { it.does == Do.MOVE })
        // A lock is the household's, so the line says whom it is about before it is pressed.
        assertEquals("Remove lock for everyone", Menus.channel(ChannelNow(false, locked = true), May()).single { it.does == Do.LOCK }.label)
        assertEquals("Applies to everyone. Shared TVs ask for an adult's PIN.", Menus.channel(ChannelNow(false), May()).single { it.does == Do.LOCK }.note)
        assertTrue("a child leaves the guides of the house alone", Menus.channel(ChannelNow(false), May(record = false, grown = false)).none { it.does in setOf(Do.CHANGE, Do.LOCK) })
        assertEquals(listOf("Remove from favorites", "Reset start screen to Home", "Show channel"), Menus.channel(ChannelNow(favorite = true, starts = true, hidden = true), May()).filter { it.on }.map { it.label })
    }

    private fun booked(id: Long, title: String, from: Long, to: Long, state: String = "scheduled", more: (Recording) -> Recording = { it }) =
        more(Recording(id, Card("r:$id", "recording", title), "c:a", "A", from, to, state, since = if (state == "recording") from else 0))

    @Test
    fun recordStaysWhereOnlyAStretchIsBookedAndTheStretchGoesByItsName() {
        val says = Say(zone = java.time.ZoneOffset.UTC)
        val program = ProgramNow("A Cellar", 3600, 9000, says = says)
        val last = booked(7, "Last fifteen minutes", 8100, 9000)
        val part = of(program.copy(parts = listOf(last)))
        assertEquals("Record books the whole program", listOf("Remind me", "Record", "Cancel “Last fifteen minutes”", "Record series"), part.take(4).map { it.label })
        assertFalse(part[1].on)
        assertEquals("the line holds the booking it was drawn for", Entry(Do.UNRECORD, "Cancel “Last fifteen minutes”", says.range(8100, 9000), arg = "7", of = last), part[2])
        val whole = of(program.copy(recording = booked(8, "All night", 0, 20_000)))
        assertEquals("another booking that keeps all of it", listOf("Remind me", "Cancel “All night”", "Program details"), whole.map { it.label })
        assertEquals(Entry(Do.UNRECORD, "Cancel “All night”", says.range(0, 20_000), on = true, arg = "8", of = booked(8, "All night", 0, 20_000)), whole[1])
        assertEquals("and the program's own says what it always has", "Cancel recording", of(program.copy(recording = booked(9, "A Cellar", 3600, 9000)))[1].label)
        val running = ProgramNow("A Cellar", 900, 9000, says = says, parts = listOf(booked(7, "Last fifteen minutes", 950, 1100, "recording")))
        assertEquals(listOf("Watch", "Record", "Stop and delete “Last fifteen minutes”"), of(running).take(3).map { it.label })
    }

    @Test
    fun aPartOfAGameIsNotTheGame() {
        val says = Say(zone = java.time.ZoneOffset.UTC)
        val e = EventCard("e:1", "Comets at Vipers", start = "", stop = "", hue = "sport", state = "later", begins = 5000, ends = 9000)
        fun menu(booked: Recording? = null, parts: List<Recording> = emptyList(), may: May = May()) =
            Menus.game(e, Marked(), now, may, reminded = false, booked = booked, parts = parts, says = says) { false }.filter { it.does == Do.RECORD || it.does == Do.UNRECORD }.map { it.label }
        assertEquals(listOf("Record", "Cancel “The end”"), menu(parts = listOf(booked(3, "The end", 8000, 9000))))
        assertEquals(listOf("Cancel recording"), menu(booked(4, "Comets at Vipers", 4000, 11_000) { it.copy(event = "e:1") }))
        assertEquals("a child changes nothing", emptyList<String>(), menu(booked(4, "Comets at Vipers", 4000, 11_000), may = May(record = false)))
    }

    @Test
    fun aGameOnItsCardAloneKnowsWhatIsBookedOfItToo() {
        val says = Say(zone = java.time.ZoneOffset.UTC)
        val card = Card("e:1", "event", "Comets at Vipers", starts = 5000, ends = 9000, play = Target("e:1"))
        fun menu(booked: Recording? = null, parts: List<Recording> = emptyList(), may: May = May()) = Menus.of(card, Marked(), now, may, booked = booked, parts = parts, says = says).map { it.label }
        val whole = booked(4, "Comets at Vipers", 4000, 11_000) { it.copy(event = "e:1") }
        val end = booked(3, "The end", 8000, 9000)
        assertEquals(listOf("Remind me", "Record", "Try channel"), menu())
        assertEquals("booked already: no second Record", listOf("Remind me", "Cancel recording", "Try channel"), menu(whole))
        assertEquals(listOf("Remind me", "Record", "Cancel “The end”", "Try channel"), menu(parts = listOf(end)))
        assertEquals(listOf("Remind me", "Try channel"), menu(whole, may = May(record = false)))
        val cancel = Menus.unrecord(whole, Board.game(card).span, says, whole = true)
        assertEquals("the second button of Home and of a search takes it away", cancel, Menus.second(card, Marked(), now, May(), Do.REMIND, booked = cancel))
        assertEquals("Record", Menus.second(card, Marked(), now, May(), Do.REMIND)!!.label)
        assertEquals("a child is offered neither", null, Menus.second(card, Marked(), now, May(record = false), Do.REMIND, booked = cancel))
    }

    @Test
    fun aGameHasItsFeedsAndBothSides() {
        val e = EventCard("e:1", "Gulls at Otters", Side("Otters", "t:otters"), Side("Gulls", "t:gulls"), start = "", stop = "", hue = "sport", state = "live", begins = 900, ends = 2000, feeds = listOf(Feed("c:1", "1", "Gulls broadcast"), Feed("c:2", "2", "Otters broadcast")))
        val it = Menus.game(e, Marked(), now, May(), reminded = false) { key -> key == "t:gulls" }
        assertEquals(listOf(Do.PLAY, Do.RECORD, Do.FEED, Do.FEED, Do.FOLLOW, Do.FOLLOW), it.map { x -> x.does })
        assertEquals(listOf("Stop following Gulls", "Follow Otters"), it.takeLast(2).map { x -> x.label })
        val may = May(beside = true, elsewhere = true)
        fun of(e: EventCard) = Menus.game(e, Marked(), now, may, reminded = false) { false }.map { x -> x.does }
        assertTrue("a game that is on can stand beside another, and play in another app, as anything can", of(e).containsAll(listOf(Do.BESIDE, Do.ELSEWHERE)))
        assertTrue("one that has not begun cannot", of(e.copy(state = "soon", begins = 5000, ends = 9000)).none { x -> x == Do.BESIDE || x == Do.ELSEWHERE })
    }

    @Test
    fun theBigButtonOfAnAnswer() {
        fun says(c: Card) = Menus.first(c, Marked(), now).label
        assertEquals("Watch", says(Card("c:a", "channel", "A")))
        assertEquals("Resume S1 E2, 34 minutes left", says(Card("s:a/1/2", "episode", "A", progress = Progress(640.0, 2700.0, 0))))
        assertEquals("Remind me", says(Card("e:a", "event", "A", starts = 5000)))
        // It says what a press does, and not how things stand: that stands beside it.
        assertEquals(Menus.CANCEL_REMINDER, Menus.first(Card("e:a", "event", "A", starts = 5000), Marked(), now, reminded = true).label)
        assertEquals("Open", says(Card("s:a", "show", "A")))
        assertEquals("Watch", says(Card("c:a", "program", "A", starts = 900, on = OnAir("A", 900, 2000))))
    }

    @Test
    fun aMarkOnAShowIsOneOnItsEpisodesUntilOneIsSaidToBeOtherwise() {
        val m = Marked().with(Of.SEEN, "s:a", Marked.YES).with(Of.SEEN, "s:a/2", Marked.NO).with(Of.SEEN, "s:a/2/3", Marked.YES)
        assertTrue(m.seen("s:a/1/1", false))
        assertFalse(m.seen("s:a/2/1", true))
        assertTrue(m.seen("s:a/2/3", false))
    }

    @Test
    fun whatSomebodySaidNoToIsOffEveryShelf() {
        val m = Marked().with(Of.TASTE, "s:a", Marked.LESS)
        assertTrue("its episode", m.away(Card("s:a/1/2", "episode", "A")))
        assertTrue("and where it is on TV", m.away(Card("c:x", "program", "A", about = "s:a")))
        assertTrue("watched is over in Continue watching only", Marked().with(Of.SEEN, "m:b", Marked.YES).let { it.over(Card("m:b", "film", "B")) && !it.away(Card("m:b", "film", "B")) })
    }

    @Test
    fun aDayOfTheHistory() {
        val say = Say(zone = ROOM)
        fun item(id: Long, at: Long, kind: String) = HistoryItem(id, at, 600.0, Card("$kind:$id", kind, "$id"))
        val all = listOf(item(1, at(20), "channel"), item(2, at(19), "film"), item(3, at(23, day = 25), "episode"), item(4, at(20, day = 2), "film"))
        assertEquals(listOf("Today", "Yesterday", "Wed Dec 2"), byDay(all, at(20, 1), say).map { it.name })
        assertEquals(1200.0, byDay(all, at(20, 1), say)[0].secs, 0.0)
        fun left(v: HistoryView) = all.filter { v.has(it, at(20, 1), say) }.map { it.id }
        assertEquals("what is on now is no past", listOf(2L, 3L, 4L), left(HistoryView(withoutNow = true)))
        assertEquals(listOf(2L, 4L), left(HistoryView(kind = "film")))
        assertEquals(listOf(3L), left(HistoryView(kind = "show")))
        assertEquals("the channels alone", listOf(1L), left(HistoryView(kind = "channel")))
        assertEquals(listOf(1L, 2L, 3L), left(HistoryView(days = 7)))
        assertTrue("older ones are not asked for", HistoryView(days = 7).ends(all, at(20, 1), say))
    }
}
