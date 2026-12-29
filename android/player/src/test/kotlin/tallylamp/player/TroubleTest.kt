package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TroubleTest {
    private val live = Patience(true)
    private val film = Patience(false)

    @Test
    fun `not yet is waited for as long as the server tries`() {
        assertNotNull("a lost source is tried for 45 s", live.next(Miss(503, tries = 30, forMs = 60_000)))
        assertNull(live.next(Miss(503, tries = 60, forMs = 90_000)))
        assertNotNull("a film can wait for the line", film.next(Miss(503, tries = 200, forMs = 5 * 60_000)))
        assertNull(film.next(Miss(503, tries = 500, forMs = 10 * 60_000)))
    }

    @Test
    fun `the server's own word for when to ask again counts`() {
        assertEquals(2000L, live.next(Miss(503, againMs = 2000)))
        assertEquals("but not for minutes", 5000L, live.next(Miss(503, againMs = 60_000)))
        assertEquals(250L, live.next(Miss(503)))
        assertEquals(2000L, live.next(Miss(503, tries = 9)))
    }

    @Test
    fun `what will not change is told at once`() {
        for (status in listOf(410, 404, 401, 403, 416)) assertNull("$status", live.next(Miss(status, piece = true)))
    }

    @Test
    fun `a network that is gone for a moment is no reason to stop`() {
        assertEquals(250L, live.next(Miss(0)))
        assertEquals(4000L, live.next(Miss(0, tries = 40, forMs = 30_000)))
        assertNull(live.next(Miss(0, tries = 40, forMs = 60_000)))
    }

    @Test
    fun `what cannot be read is asked for twice more`() {
        assertNotNull(live.next(Miss(garbled = true, tries = 2)))
        assertNull(live.next(Miss(garbled = true, tries = 3)))
    }

    @Test
    fun `every answer has its own word`() {
        assertEquals(Trouble.Kind.OVER, live.trouble(Miss(410)).kind)
        assertEquals(Trouble.Kind.PIECE_GONE, live.trouble(Miss(404, piece = true)).kind)
        assertEquals(Trouble.Kind.NOT_THERE, live.trouble(Miss(404)).kind)
        assertEquals(Trouble.Kind.REFUSED, live.trouble(Miss(403)).kind)
        assertEquals(Trouble.Kind.NOT_READY, live.trouble(Miss(503)).kind)
        assertEquals(Trouble.Kind.SERVER, live.trouble(Miss(502)).kind)
        assertEquals(Trouble.Kind.NO_ANSWER, live.trouble(Miss(0)).kind)
        assertEquals(Trouble.Kind.BAD_MEDIA, live.trouble(Miss(garbled = true)).kind)
    }

    @Test
    fun `it helps itself once a minute`() {
        var now = 0L
        val r = Repairs { now }
        assertEquals(Repair.HERE, r.of(Trouble.Kind.CANT_SHOW))
        now += 30_000
        assertEquals("the cure did not last", Repair.NONE, r.of(Trouble.Kind.CANT_SHOW))
        now += 60_000
        assertEquals(Repair.HERE, r.of(Trouble.Kind.FROZEN))
        assertEquals(2, r.count)
    }

    @Test
    fun `it does not open again what the server ended`() {
        val r = Repairs { 0 }
        for (k in listOf(Trouble.Kind.OVER, Trouble.Kind.PIECE_GONE, Trouble.Kind.NOT_READY, Trouble.Kind.NO_ANSWER, Trouble.Kind.REFUSED)) assertEquals("$k", Repair.NONE, r.of(k))
        assertEquals(0, r.count)
        assertEquals("a pause longer than the window", Repair.AT_START, r.of(Trouble.Kind.OTHER, leftWindow = true))
    }

    @Test
    fun `a picture that stands is noticed and one that waits is not`() {
        val s = Stillness(10_000)
        assertFalse(s.look(0, true, 100))
        assertFalse(s.look(9_000, true, 100))
        assertTrue(s.look(10_000, true, 100))
        assertFalse("a new one", s.look(10_250, true, 101))
        assertFalse(s.look(15_000, false, 101))
        assertFalse("the wait does not count", s.look(24_000, true, 101))
        assertTrue(s.look(25_001, true, 101))
    }
}
