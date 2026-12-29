package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.Home
import tallylamp.core.wire.Lead
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Progress
import tallylamp.core.wire.Row
import tallylamp.core.wire.Target

/** A page that is being used does not move under a thumb. */
class SettleTest {
    private fun film(key: String, sub: String = "") = Card("m:$key", "film", key, sub = sub)
    private fun program(channel: String, title: String, from: Int, to: Int) = Card("c:$channel", "program", title, starts = from.toLong(), ends = to.toLong())
    private fun row(id: String, vararg cards: Card) = Row(id, id, "poster", cards.toList())
    private fun List<Row>.keys(id: String) = first { it.id == id }.cards.map { it.title }

    @Test
    fun whatIsNewWaitsAtTheEndOfItsRow() {
        val shown = listOf(row("picked", film("A"), film("B"), film("C")), row("new-films", film("D")))
        val fresh = listOf(row("because", film("X")), row("new-films", film("E"), film("D")), row("picked", film("N"), film("C", sub = "seen"), film("A")))
        val now = Settle.rows(shown, fresh)
        assertEquals("the rows stay where they are, and a new one comes last", listOf("picked", "new-films", "because"), now.map { it.id })
        assertEquals("B is gone, N is new", listOf("A", "C", "N"), now.keys("picked"))
        assertEquals("the words change in place", "seen", now[0].cards[1].sub)
        assertEquals(listOf("D", "E"), now.keys("new-films"))
    }

    @Test
    fun aProgramStaysUntilItIsOverAlthoughANewDealLeavesItOut() {
        val shown = listOf(row("on-for-you", program("one", "Harbor Quiz", 100, 200), program("two", "Lantern Row", 300, 400), program("three", "Over", 10, 90)))
        val now = Settle.rows(shown, listOf(row("on-for-you", program("four", "Lantern Row", 500, 600), program("five", "Other", 300, 500))), now = 150)
        assertEquals("not the second showing of what is held", listOf("Harbor Quiz", "Lantern Row", "Other"), now.keys("on-for-you"))
        val quiz = now[0].cards[0]
        assertEquals("it has begun, and says so", OnAir("Harbor Quiz", 100, 200), quiz.on)
        assertEquals(Target("c:one"), quiz.play)
        assertTrue("unless somebody said no to it", Settle.rows(shown, emptyList(), 150) { it.title == "Harbor Quiz" }.keys("on-for-you") == listOf("Lantern Row"))
    }

    @Test
    fun whatLeadsGivesWayOnlyWhenItIsNoLongerTrue() {
        val shown = Home(Lead(film("A"), "Continue", "Resume"))
        val fresh = Home(Lead(film("B"), "New in English", "Play"))
        assertEquals("m:A", Settle.home(shown, fresh, over = false).lead?.card?.key)
        assertEquals("m:B", Settle.home(shown, fresh, over = true).lead?.card?.key)
        assertEquals("the same thing in newer words", "Next episode", Settle.home(shown, Home(Lead(film("A"), "Next episode", "Play")), over = false).lead?.reason)
    }

    @Test
    fun somebodyTookAwayWhatLed() {
        val home = Home(Lead(film("A"), "Continue", "Resume"), listOf(row("continue", film("A"), film("B")), row("favorites", Card("c:x", "channel", "Harbor News"))))
        assertEquals("m:B", Settle.lead(home) { it.title == "A" }?.card?.key)
        assertEquals("Watch Harbor News", Settle.lead(home) { it.kind == "film" }?.action)
        assertNull(Settle.lead(Home()) { false })
    }

    @Test
    fun aTileThatIsOldSaysWhatItNamedAsNext() {
        val on = OnAir("Evening Watch", 100, 200, "Late Watch")
        assertSame(on, Settle.on(on, 150))
        assertEquals("Late Watch", Settle.on(on, 250)?.title)
        assertNull("nobody knows any more", Settle.on(on, 200 + 3600))
        assertTrue(Settle.outrun(listOf(Card("c:x", "channel", "X", on = on)), 201))
        assertTrue("not a recording, which is over for good", !Settle.outrun(listOf(Card("r:1", "recording", "X", on = on, progress = Progress(1.0, 2.0, 3))), 201))
    }
}
