package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BeginningTest {
    /** What became of one opening: how long the first picture stood, how often it stopped after that, and whether the clock ran slower. */
    private data class Seen(val stood: Long, val stops: Int, val slow: Boolean)

    /**
     * Pieces as the house cuts them, from a sender that has sent [sent] seconds of the channel so many milliseconds after its first piece. The player looks every 10 ms, as the library does. [rule] false
     * is a player that begins with what is there.
     */
    private fun zap(rule: Boolean = true, sent: (Long) -> Double): Seen {
        var t = 0L
        val b = Beginning { t }.apply { if (rule) opens() }
        val buffer = Buffering(512L * 1024 * 1024)
        val pieces = sequence { yieldAll(listOf(0.5, 0.5, 1.0, 1.0)); while (true) yield(2.0) }
        fun here(): Double {
            var sum = 0.0
            for (p in pieces) if (sum + p <= sent(t) + 1e-9) sum += p else break
            return sum
        }
        var played = 0.0
        var stood = -1L
        var runs = false
        var stops = 0
        var slow = false
        while (t < 30_000) {
            val ahead = ((here() - played) * 1e6).toLong()
            if (runs) {
                played += 0.01 * if (slow) Beginning.A_TRACE else 1f
                if (ahead <= 10_000) {
                    runs = false
                    stops++
                }
            } else if (buffer.enough(ahead, stood >= 0, 1f) && (stood >= 0 || b.enough(ahead))) {
                runs = true
                if (stood < 0) {
                    stood = t
                    slow = b.slow
                }
            }
            t += 10
        }
        return Seen(stood, stops, slow)
    }

    @Test
    fun `a sender that gives ten seconds at once is seen moving at once`() = assertEquals(Seen(200, 0, false), zap { t -> if (t < 200) 0.6 else 11 + t / 1000.0 })

    /** Measured on the provider of a real house: 4.4 seconds of a channel in its first eight, and then all of it. */
    @Test
    fun `one that is slow in its first seconds stands once and never again`() {
        val late = { t: Long -> if (t < 8000) 0.5 + t / 1000.0 * 0.55 else 4.9 + (t - 8000) / 1000.0 * 2 }
        assertTrue("a player that begins at once stands again: ${zap(false, late)}", zap(false, late).stops > 0)
        val it = zap(sent = late)
        assertEquals("$it", 0, it.stops)
        assertTrue("$it", it.stood in 2500..5000)
        assertTrue(it.slow)
    }

    @Test
    fun `what the house had in stock says nothing about how fast the rest comes`() {
        val late = { t: Long -> minOf(t / 200.0 * 1.2, 1.2) + if (t < 8000) t / 1000.0 * 0.55 else 4.4 + (t - 8000) / 1000.0 * 2 }
        assertTrue(zap(false, late).stops > 0)
        val it = zap(sent = late)
        assertEquals("$it", 0, it.stops)
        assertTrue("$it", it.stood > 2000)
    }

    @Test
    fun `it holds wherever in the slow beginning somebody comes in`() {
        for (missed in 0L..7000L step 250) {
            // The picture of the house took a while, and some of the beginning is here at once.
            val it = zap { t -> 0.6 + (t + missed).let { if (it < 8000) it / 1000.0 * 0.55 else 4.4 + (it - 8000) / 1000.0 * 2 } }
            assertEquals("$missed ms later: $it", 0, it.stops)
        }
    }

    @Test
    fun `a large picture that takes a moment to fetch does not wait for long`() {
        val it = zap { t -> minOf(t / 1000.0 * 4, 11 + t / 1000.0) }
        assertEquals("$it", 0, it.stops)
        assertTrue("$it", it.stood <= 1300)
    }

    @Test
    fun `a sender that is a few times faster than it plays is not kept waiting for its fourth second`() {
        val it = zap { t -> minOf(0.6 + t / 1000.0 * 3, 11 + t / 1000.0) }
        assertEquals("$it", 0, it.stops)
        assertTrue("$it", it.stood <= 1200)
    }

    @Test
    fun `one that sends as it plays gets a piece in hand first`() {
        val even = { t: Long -> 0.5 + t / 1000.0 }
        assertTrue(zap(false, even).stops > 0)
        val it = zap(sent = even)
        assertEquals("$it", 0, it.stops)
        assertTrue("$it", it.stood <= 3600)
    }

    @Test
    fun `nobody looks at a first picture for ever`() = assertEquals(5000L, zap { t -> 0.5 + t / 1000.0 * 0.1 }.stood)

    @Test
    fun `whoever goes somewhere waits for nothing more than a picture`() {
        val b = Beginning { 0 }
        b.opens()
        assertFalse(b.enough(500_000))
        b.over()
        assertTrue(b.enough(500_000))
    }
}
