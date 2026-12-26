package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ReelTest {
    /** As internal/media/hls writes it: a stretch from six in the evening, and one that began two hours later. */
    private val broken = """
        #EXTM3U
        #EXT-X-VERSION:6
        #EXT-X-TARGETDURATION:6
        #EXT-X-SERVER-CONTROL:CAN-SKIP-UNTIL=36.0,CAN-BLOCK-RELOAD=YES
        #EXT-X-START:TIME-OFFSET=-9.990,PRECISE=YES
        #EXT-X-MEDIA-SEQUENCE:100
        #EXT-X-DISCONTINUITY-SEQUENCE:3
        #EXT-X-PROGRAM-DATE-TIME:2026-01-01T18:00:00.000Z
        #EXTINF:4.00000,
        100.ts
        #EXTINF:4.00000,
        101.ts
        #EXT-X-DISCONTINUITY
        #EXT-X-PROGRAM-DATE-TIME:2026-01-01T20:00:00.500Z
        #EXTINF:5.00000,
        102.ts
        #EXTINF:5.00000,
        103.ts
    """.trimIndent()
    private val six = 1767290400.0
    private val eight = six + 7200.5

    private fun window(text: String, reel: Reel = Reel()) = Listing.read(text).let { reel.take(it); it.window(reel) }

    @Test
    fun `a moment after a break is counted from its own date`() {
        val w = window(broken)
        assertEquals(six + 5, w.moment(5.0)!!, 0.001)
        assertEquals(eight + 1, w.moment(9.0)!!, 0.001) // the library would say six + 9
        assertEquals(eight + 10, w.moment(18.0)!!, 0.001)
    }

    @Test
    fun `a moment is found again at its place`() {
        val w = window(broken)
        for (place in listOf(0.0, 3.5, 7.9, 8.0, 12.0, 17.9)) assertEquals(place, w.place(w.moment(place)!!)!!, 0.001)
        assertEquals("in the hole: where it goes on", 8.0, w.place(six + 3600, nearest = true)!!, 0.001)
        assertEquals("before all of it", 0.0, w.place(six - 100, nearest = true)!!, 0.001)
        assertEquals("after all of it", 18.0, w.place(eight + 100, nearest = true)!!, 0.001)
        for (none in listOf(six + 3600, six - 100, eight + 100)) assertNull("the server has to be asked", w.place(none))
    }

    @Test
    fun `where two stretches overlap the later one counts`() {
        // A provider sends some seconds that have been when it is opened again.
        val w = window(broken.replace("20:00:00.500", "18:00:06.000"))
        assertEquals(8.5, w.place(six + 6.5)!!, 0.001)
        assertEquals(5.0, w.place(six + 5)!!, 0.001)
    }

    @Test
    fun `a delta update keeps what it leaves out`() {
        val reel = Reel()
        window(broken, reel)
        val delta = """
            #EXTM3U
            #EXT-X-TARGETDURATION:6
            #EXT-X-MEDIA-SEQUENCE:100
            #EXT-X-SKIP:SKIPPED-SEGMENTS=3
            #EXT-X-PROGRAM-DATE-TIME:2026-01-01T20:00:05.500Z
            #EXTINF:5.00000,
            103.ts
            #EXTINF:4.00000,
            104.ts
        """.trimIndent()
        val l = Listing.read(delta)
        reel.take(l)
        assertEquals(3, l.skipped)
        // The player's own list is whole again: five pieces from number 100 on.
        val w = Window(100, doubleArrayOf(0.0, 4.0, 8.0, 13.0, 18.0), 22.0, reel)
        assertEquals(six + 4, w.moment(4.0)!!, 0.001)
        assertEquals(eight, w.moment(8.0)!!, 0.001)
        assertEquals(eight + 11, w.moment(19.0)!!, 0.001)
    }

    @Test
    fun `a film has no moments`() {
        val w = window("#EXTM3U\n#EXTINF:2.0,\n0.m4s\n#EXTINF:2.0,\n1.m4s\n#EXT-X-ENDLIST")
        assertNull(w.moment(1.0))
        assertNull(w.place(1.0))
        assertNull(Window(0, doubleArrayOf(), 0.0, Reel()).moment(0.0))
    }

    @Test
    fun `the piece to fetch first is the one the player will ask for`() {
        assertEquals("102.ts", Listing.read(broken).opening()!!.name) // 9.99 s from the end is a hair inside it
        assertEquals("100.ts", Listing.read(broken.replace("-9.990", "0.000")).opening()!!.name)
        assertEquals("101.ts", Listing.read(broken.replace("-9.990", "4.000")).opening()!!.name)
        assertEquals("103.ts", Listing.read(broken.replace("-9.990", "99")).opening()!!.name)
    }

    @Test
    fun `where to begin is said once and first`() {
        val text = Listing.beginAt(broken, -3.0)
        assertEquals(1, Regex("#EXT-X-START").findAll(text).count())
        assertTrue(text.startsWith("#EXTM3U\n#EXT-X-START:TIME-OFFSET=-3.000,PRECISE=YES\n"))
        assertEquals(-3.0, Listing.read(text).startsAt!!, 0.0)
        assertEquals(4, Listing.read(text).pieces.size)
    }

    @Test
    fun `the library gets the list without dates and with all else`() {
        val text = Listing.withoutMoments(broken)
        assertEquals(0, Regex("DATE-TIME").findAll(text).count())
        assertEquals(broken.lines().size - 2, text.lines().size)
        assertTrue("#EXT-X-DISCONTINUITY\n#EXTINF:5" in text)
    }

    @Test
    fun `fragments bring their opening along`() {
        val l = Listing.read("#EXTM3U\n#EXT-X-MAP:URI=\"i7.mp4\",BYTERANGE=\"5@0\"\n#EXTINF:1.0,\n7.m4s\n")
        assertEquals("i7.mp4", l.opening()!!.map)
    }
}
