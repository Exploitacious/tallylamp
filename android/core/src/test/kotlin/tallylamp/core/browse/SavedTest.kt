package tallylamp.core.browse

import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.SavedProgram
import tallylamp.core.wire.Target
import tallylamp.core.words.Say

class SavedTest {
    private val now = 1_798_000_000L
    private val say = Say(zone = ZoneId.of("UTC"))
    private fun one(state: String, start: Long, play: Boolean = false, until: Long = 0, goes: String = "") =
        SavedProgram(Saved.key("c:a", start), "c:a", start, start + 3600, Card("c:a", "program", "Quiz $state", sub = "Harbor News", play = if (play) Target("c:a", start = start) else null), state, until, goes)

    @Test
    fun `what can be watched now stands first and what is gone last`() {
        val all = listOf(one("gone", now - 90_000), one("coming", now + 9000), one("archive", now - 9000, play = true), one("coming", now + 600), one("on", now - 60, play = true), one("recorded", now - 80_000, play = true), one("a word of a newer house", now, play = true))
        assertEquals(listOf("on", "archive", "recorded", "coming", "coming", "a word of a newer house", "gone"), Saved.ordered(all).map { it.state })
        assertEquals("the next one first", now + 600, Saved.ordered(all).first { it.state == "coming" }.start)
        assertFalse("nobody knows what that means", Saved.plays(all.last()))
        assertTrue(Saved.plays(all[2]))
    }

    @Test
    fun `each says what can be done with it`() {
        fun why(p: SavedProgram) = Saved.card(p, say, now).why
        assertEquals("Available until ${Say.midway(say.day(now + 3 * 86_400, now))}", why(one("archive", now - 9000, true, until = now + 3 * 86_400)))
        assertEquals("Still available", why(one("archive", now - 9000, true)))
        assertEquals("Recorded", why(one("recorded", now - 9000, true)))
        assertEquals("", why(one("coming", now + 9000)))
        assertEquals("Leaves the list January 9", why(one("gone", now - 9000, goes = "Leaves the list January 9")))
        val c = Saved.card(one("coming", now + 600), say, now)
        assertEquals("it is known as a reminder of it is", "c:a@${now + 600}", c.id)
    }

    @Test
    fun `the menu of a program puts it on the list and takes it off`() {
        fun of(p: ProgramNow) = Menus.program(p, Marked(), now, May()).firstOrNull { it.does == Do.SAVE }
        val later = ProgramNow("Quiz", now + 600, now + 4200)
        assertEquals("what the house cannot keep is not offered", null, of(later))
        assertEquals(Menus.LIST, of(later.copy(savable = true))?.label)
        assertEquals(Menus.UNLIST, of(later.copy(savable = true, saved = true))?.label)
        val film = later.copy(savable = true, title = Card("m:quiz", "film", "Quiz"))
        assertEquals("two lists would be a riddle", listOf(Menus.LIST, "Add the movie to watchlist"), Menus.program(film, Marked(), now, May()).filter { it.does == Do.SAVE || it.does == Do.LIST }.map { it.label })
    }

    @Test
    fun `a watchlist that has more of a kind than the question named is not emptied of it`() {
        val film = Card("m:one", "film", "One")
        val show = Card("s:two", "show", "Two")
        val program = one("coming", now + 600)
        val list = tallylamp.core.wire.Library(watchlist = listOf(film, show), programs = listOf(program))
        assertFalse(Saved.holdsMore(list, "films", setOf("m:one")))
        assertFalse("what is gone is no more", Saved.holdsMore(tallylamp.core.wire.Library(), "all", setOf("m:one")))
        assertFalse("another kind came", Saved.holdsMore(list.copy(watchlist = list.watchlist + Card("s:new", "show", "New")), "films", setOf("m:one")))
        assertTrue(Saved.holdsMore(list.copy(watchlist = list.watchlist + Card("m:new", "film", "New")), "films", setOf("m:one")))
        assertTrue(Saved.holdsMore(list, "programs", emptySet()))
        assertTrue(Saved.holdsMore(list, "shows", emptySet()))
        assertTrue("everything is every kind", Saved.holdsMore(list, "all", setOf("m:one", "s:two")))
        assertFalse(Saved.holdsMore(list, "all", setOf("m:one", "s:two", program.key)))
    }
}
