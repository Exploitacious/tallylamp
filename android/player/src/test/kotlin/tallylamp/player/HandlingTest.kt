package tallylamp.player

import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.audio.AudioProcessor
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer
import java.nio.ByteOrder

class HandlingTest {
    private val mb = 1024 * 1024

    @Test
    fun `a channel begins with less than its first piece`() {
        val b = Buffering(512L * mb)
        assertTrue(b.enough(350_000, false, 1f))
        assertFalse(b.enough(300_000, false, 1f))
        assertFalse("after it ran dry it waits for more", b.enough(1_000_000, true, 1f))
        assertTrue(b.enough(1_500_000, true, 1f))
        assertFalse("at twice the speed half as long", b.enough(600_000, false, 2f))
    }

    @Test
    fun `memory has an end`() {
        val b = Buffering(512L * mb)
        assertTrue(b.more(63 * mb, 30_000_000))
        assertFalse(b.more(64 * mb, 30_000_000))
        assertTrue("a first second is always fetched", b.more(64 * mb, 900_000))
        b.live = false
        assertTrue(b.more(100 * mb, 30_000_000))
        assertFalse(b.more(112 * mb, 30_000_000))
        assertEquals("three small ones beside the main one", 20 * mb, Buffering(512L * mb, pane = true).most)
        assertEquals("a box that gives little", 32 * mb, Buffering(80L * mb).apply { live = false }.most)
    }

    @Test
    fun `what was played stays for half a minute, and of a heavy film for as long as it has room`() {
        val b = Buffering(512L * mb).apply { live = false }
        assertEquals("a first second says nothing yet", 500_000L, b.keepsUs(500_000))
        b.more(40 * mb, 30_000_000) // one megabyte a second, with ten seconds played
        assertEquals(30_000_000L, b.keepsUs(10_000_000))
        b.more(110 * mb, 9_000_000) // ten a second
        assertEquals("a third of 112 MB", 3_730_000L, b.keepsUs(2_000_000), 60_000L)
        assertEquals("small ones beside the main one keep nothing", 0L, Buffering(512L * mb, pane = true).keepsUs(10_000_000))
    }

    private fun assertEquals(what: String, want: Long, got: Long, within: Long) = assertTrue("$what: $got", got in want - within..want + within)

    @Test
    fun `the shapes of a picture`() {
        val wide = 2.4f to (3840 to 1600)
        fun size(shape: Shape, w: Int = 1920, h: Int = 1080, p: Pair<Float, Pair<Int, Int>> = wide) = fitted(w, h, p.first, p.second, shape, 1.15f)
        assertEquals(1920 to 800, size(Shape.FIT))
        assertEquals(2592 to 1080, size(Shape.FILL))
        assertEquals(1920 to 1080, size(Shape.STRETCH))
        assertEquals(2208 to 920, size(Shape.ZOOM))
        val old = 4f / 3 to (720 to 576)
        assertEquals(1440 to 1080, size(Shape.FIT, p = old))
        assertEquals(1920 to 1440, size(Shape.FILL, p = old))
        assertEquals("the dots of old channels are not square", 768 to 576, size(Shape.ONE_TO_ONE, p = old))
        assertEquals("nobody knows yet", 1920 to 1080, size(Shape.FIT, p = 0f to (0 to 0)))
    }

    @Test
    fun `words above a banner are as large as without it`() {
        val alone = wordHigh(150, 1080, 1080)
        assertEquals(87.5f, alone, 0.1f)
        assertEquals("the banner takes a third", alone, wordHigh(150, 1080, 720), 0f)
        assertEquals("the bar takes two thirds", 87.5f, wordHigh(150, 1080, 360), 2.6f)
        assertEquals("and where hardly anything is left, three lines still fit", 67.5f, wordHigh(150, 1080, 270), 0.1f)
        assertEquals("a corner of the guide has its own size", alone / 4, wordHigh(150, 270, 270), 0.1f)
    }

    @Test
    fun `words keep off what lies over the picture, in the half it lies in`() {
        assertEquals("with nothing there, what the banner takes", 0 to 300, keptOff(1080, 0, 300, emptyList()))
        assertEquals("a sentence at the head sends them below it", 134 to 0, keptOff(1080, 0, 0, listOf(44 to 134)))
        assertEquals("a card in the corner above it", 0 to 190, keptOff(1080, 0, 0, listOf(890 to 1036)))
        assertEquals("both at once, and what the banner takes where that is more", 134 to 420, keptOff(1080, 0, 420, listOf(44 to 134, 890 to 1036)))
        assertEquals("what stands beside the frame is nothing to it", 0 to 0, keptOff(400, 0, 0, listOf(-90 to -10, 420 to 480)))
        assertEquals("a small picture that a sentence crosses at its foot", 0 to 60, keptOff(400, 0, 0, listOf(340 to 430)))
    }

    @Test
    fun `large rows of captions are one block and never lie on each other`() {
        val lines = listOf(-1f, null, -2f, 1f)
        assertEquals("as they are made for, each keeps its place", listOf(listOf(0), listOf(1), listOf(2), listOf(3)), rowBlocks(lines, 100))
        assertEquals("what is no row, then the foot of the picture in its order, then its head", listOf(listOf(1), listOf(2, 0), listOf(3)), rowBlocks(lines, 150))
        assertEquals("two on one line stand beside each other, and are not put under one another", listOf(listOf(0), listOf(1), listOf(2)), rowBlocks(listOf(-1f, -1f, 1f), 150))
    }

    @Test
    fun `the proportions of a picture are those the library will tell`() {
        val old = Format.Builder().setWidth(720).setHeight(576).setPixelWidthHeightRatio(16f / 15).build()
        assertEquals(Proportions(720, 576, 16f / 15), proportionsOf(old, null))
        assertEquals(4f / 3, proportionsOf(old, null).ratio, 0.001f)
        val upright = Format.Builder().setWidth(1920).setHeight(1080).setRotationDegrees(90).build()
        assertEquals(Proportions(1080, 1920, 1f), proportionsOf(upright, null))
        assertEquals("nobody knows yet", 0f, Proportions().ratio, 0f)
    }

    @Test
    fun `louder does not break`() {
        assertEquals(2000, louder(1000, 2f).toInt())
        assertEquals(500, louder(1000, 0.5f).toInt())
        assertTrue(louder(30000, 4f) in 26000..32767)
        assertTrue("and never turns over", louder(-32768, 4f) < -26000)
        assertTrue(louder(20000, 2f) > louder(18000, 2f))
    }

    @Test
    fun `two loudspeakers get the voices from both`() {
        val s = shares(6)
        assertArrayEquals(floatArrayOf(.56f, 0f, 0f, .56f, .56f, .56f, 0f, 0f, .28f, 0f, 0f, .28f), s, 0f)
        for (n in 3..8) for (side in 0..1) assertTrue("$n", (0 until n).sumOf { shares(n)[it * 2 + side].toDouble() } <= 1.7)
    }

    @Test
    fun `nothing comes in now and then`() {
        val knobs = Knobs()
        val l = Loudness(knobs)
        l.configure(AudioProcessor.AudioFormat(48000, 2, C.ENCODING_PCM_16BIT))
        l.flush(AudioProcessor.StreamMetadata.DEFAULT)
        l.queueInput(AudioProcessor.EMPTY_BUFFER)
        assertFalse(l.output.hasRemaining())
        knobs.gainDb(6.02f)
        l.queueInput(ByteBuffer.allocateDirect(4).order(ByteOrder.nativeOrder()).putShort(1000).putShort(-1000).apply { flip() })
        val out = l.output
        assertEquals("6.02 dB are twice as loud", 2000.0, out.short.toDouble(), 2.0)
        assertEquals(-2000.0, out.short.toDouble(), 2.0)
    }

    @Test
    fun `only captions that say something are heard`() {
        fun b(vararg x: Int) = ByteArray(x.size) { x[it].toByte() }
        val filling = b(0xFC, 0x80, 0x80, 0xFD, 0x80, 0x80, 0xF8, 0, 0)
        assertFalse(Heard.says(false, filling, 0, filling.size))
        assertFalse(Heard.says(true, filling, 0, filling.size))
        val old = b(0xFC, 0x94, 0x2C, 0xFA, 0, 0)
        assertTrue(Heard.says(false, old, 0, old.size))
        assertFalse("not the newer kind", Heard.says(true, old, 0, old.size))
        val new = b(0xFC, 0x80, 0x80, 0xFF, 0x02, 0x21)
        assertTrue(Heard.says(true, new, 0, new.size))
        assertFalse(Heard.says(false, new, 0, new.size))
    }

    @Test
    fun `how much is kept ready can be chosen, and never takes more than half of the app's memory`() {
        val mb = 1024 * 1024
        val b = Buffering(512L * mb)
        b.ready = Ready.MUCH
        assertEquals(112 * mb, b.most)
        assertFalse("a network that stutters: longer once than again and again", b.enough(3_000_000, true, 1f))
        assertTrue(b.enough(3_750_000, true, 1f))
        assertTrue("the first picture comes as soon as ever", b.enough(350_000, false, 1f))
        b.ready = Ready.LITTLE
        assertEquals(32 * mb, b.most)
        assertEquals(48 * mb, Buffering(96L * mb).apply { ready = Ready.MUCH }.most)
    }

    @Test
    fun `however many pictures there are, together they leave half of the memory to the app`() {
        for (heap in listOf(192L, 256L, 512L)) for (live in listOf(true, false)) for (much in Ready.entries) for (n in 0..3) {
            val main = Buffering(heap * mb, panes = { n }).apply { this.live = live; ready = much }.most
            val small = Buffering(heap * mb, pane = true, panes = { n }).apply { this.live = false; ready = much }.most
            assertTrue("$heap MB, $much, $n small ones: ${(main + n * small) / mb}", main + n * small <= heap / 2 * mb)
            assertTrue("and each has something", main >= 20 * mb && small >= 10 * mb)
        }
        assertEquals("a small one is no larger for who wants a lot ready", 20 * mb, Buffering(192L * mb, pane = true).apply { ready = Ready.MUCH }.most)
        assertEquals("alone the large one has all of it", 96 * mb, Buffering(192L * mb).apply { live = false; ready = Ready.MUCH }.most)
    }
}
