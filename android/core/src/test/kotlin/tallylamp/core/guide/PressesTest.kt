package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test

class PressesTest {
    private val now = at("20:10")
    private val kept = channel(1, catchup = 2)
    private val plain = channel(2)
    private fun cell(from: String, to: String, kind: CellKind = CellKind.PROGRAM) = Cell().apply { set(at(from), at(to), kind) }

    @Test
    fun `ok watches, then fills the screen, and asks about what is to come`() {
        val on = cell("20:00", "21:00")
        val next = cell("21:00", "22:00")
        val past = cell("18:00", "19:00")
        assertEquals(Ok.WATCH, okOn(on, plain, now, null))
        assertEquals("another channel is on", Ok.WATCH, okOn(on, plain, now, OnGlass("c:1")))
        assertEquals("again", Ok.FULL, okOn(on, plain, now, OnGlass("c:2")))
        assertEquals("of the same channel something from the past is on", Ok.WATCH, okOn(on, plain, now, OnGlass("c:2", at("18:00"))))
        assertEquals(Ok.COMING, okOn(next, plain, now, OnGlass("c:2")))
        assertEquals(Ok.REPLAY, okOn(past, kept, now, OnGlass("c:1")))
        assertEquals(Ok.FULL, okOn(past, kept, now, OnGlass("c:1", at("18:00"))))
        assertEquals("nobody has it", Ok.ABOUT, okOn(past, plain, now, null))
        assertEquals("but it is still on the reel", Ok.REPLAY, okOn(past, plain, now, null, kept = true))
        assertEquals("further back than it keeps", Ok.ABOUT, okOn(cell("-3 18:00", "-3 19:00"), kept, now, null))
        assertEquals("a channel nobody has listings of", Ok.WATCH, okOn(cell("-3 00:00", "4 00:00", CellKind.NO_LISTINGS), plain, now, null))
        assertEquals("a hole in the listings", Ok.NOTHING, okOn(cell("22:00", "23:00", CellKind.GAP), plain, now, null))
        assertEquals("a row that is not here", Ok.NOTHING, okOn(on, null, now, null))
    }

    @Test
    fun `left from now opens the groups, and goes back when somebody wants that`() {
        assertEquals(Leftward.GROUPS, leftOf(true, kept, past = false))
        assertEquals(Leftward.EARLIER, leftOf(true, kept, past = true))
        assertEquals("nothing to go back to", Leftward.GROUPS, leftOf(true, plain, past = true))
        assertEquals("from what is to come it goes to now first", Leftward.EARLIER, leftOf(false, plain, past = false))
    }
}
