package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Feed
import tallylamp.core.wire.HistoryItem
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Side
import tallylamp.core.wire.Target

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
        assertEquals("Take back “More like this”", it.first { e -> e.does == Do.MORE }.label)
    }

    @Test
    fun whatIsToComeBeginsWithARemind() {
        val later = Card("c:a", "program", "Quiz", sub = "Harbor News", starts = 2000, ends = 3000)
        assertEquals(listOf(Do.REMIND, Do.RECORD, Do.RECORD_ALL, Do.LATER), does(later))
        assertEquals("a child records nothing", listOf(Do.REMIND, Do.LATER), does(later, may = May(record = false)))
        assertEquals("it has begun since", Do.PLAY, does(later.copy(starts = 900)).first())
        assertEquals("Don't remind me", Menus.of(later, Marked().with(Of.REMINDED, "c:a@2000", Marked.YES), now, May()).first().label)
        assertFalse("its channel shows something else now", Menus.isOn(later.copy(starts = 100, ends = 900), now))
    }

    @Test
    fun whatIsOverPlaysAsLongAsItsChannelHasIt() {
        val was = Card("c:a", "program", "Quiz", sub = "Harbor News", starts = 100, ends = 200, play = Target("c:a", start = 100, stop = 200))
        assertFalse(Menus.isOn(was, now))
        assertTrue(Menus.plays(was, now))
        assertEquals(listOf(Do.PLAY, Do.RECORD_ALL, Do.LATER), does(was))
        assertEquals("Play", Menus.first(was, Marked(), now).label)
        assertFalse("nobody keeps it", Menus.plays(was.copy(play = null), now))
    }

    @Test
    fun aGameHasItsFeedsAndBothSides() {
        val e = EventCard("e:1", "Gulls at Otters", Side("Otters", "t:otters"), Side("Gulls", "t:gulls"), start = "", stop = "", hue = "sport", state = "live", begins = 900, ends = 2000, feeds = listOf(Feed("c:1", "1", "Gulls broadcast"), Feed("c:2", "2", "Otters broadcast")))
        val it = Menus.game(e, Marked(), now, May(), reminded = false, records = false) { key -> key == "t:gulls" }
        assertEquals(listOf(Do.PLAY, Do.RECORD, Do.FEED, Do.FEED, Do.FOLLOW, Do.FOLLOW), it.map { x -> x.does })
        assertEquals(listOf("Stop following Gulls", "Follow Otters"), it.takeLast(2).map { x -> x.label })
    }

    @Test
    fun theBigButtonOfAnAnswer() {
        fun says(c: Card) = Menus.first(c, Marked(), now).label
        assertEquals("Watch", says(Card("c:a", "channel", "A")))
        assertEquals("Resume S1 E2, 34 min left", says(Card("s:a/1/2", "episode", "A", progress = Progress(640.0, 2700.0, 0))))
        assertEquals("Remind me", says(Card("e:a", "event", "A", starts = 5000)))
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
        assertEquals(listOf(1L, 2L, 3L), left(HistoryView(days = 7)))
        assertTrue("older ones are not asked for", HistoryView(days = 7).ends(all, at(20, 1), say))
    }
}
