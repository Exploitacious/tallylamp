package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Pages of teletext as a channel sends them. The two in teletext.txt are what cmd/fakepanel makes of one line and of its end: page 150 in German and page 888 in English. ffmpeg reads the same out of
 * them with a reader of its own (cmd/fakepanel/media, said_test.go).
 */
class TeletextTest {
    private val sent = checkNotNull(javaClass.classLoader!!.getResource("teletext.txt")).readText().trim().lines().map { l -> l.chunked(2).map { it.toInt(16).toByte() }.toByteArray() }

    private fun Written.reads(data: ByteArray, from: Int = 0) = TeletextReader.eachPacket(data, from, data.size - from) { take(it) }
    private val Written.says get() = lines.map { it.words }

    @Test
    fun aPageIsReadAndLeavesAgain() {
        val german = Written(150)
        val english = Written(888)
        for (w in listOf(german, english)) w.reads(sent[0])
        assertEquals(listOf("Der Wärter grüßt vom Turm.", "Es ist 01:02:08."), german.says)
        assertEquals(listOf(20, 22), german.lines.map { it.row })
        assertEquals("It is 01:02:08.", english.says[1])
        for (w in listOf(german, english)) w.reads(sent[1])
        assertTrue("${german.says}, ${english.says}", german.says.isEmpty() && english.says.isEmpty())
    }

    @Test
    fun oneBitThatIsWrongIsPutRight() {
        val flipped = sent[0].copyOf()
        // The first packet begins behind one byte, and behind four of its own is its address.
        flipped[1 + 4] = (flipped[1 + 4].toInt() xor 0x20).toByte()
        val w = Written(150)
        w.reads(flipped)
        assertEquals(2, w.says.size)
    }

    @Test
    fun aLetterThatWasDamagedIsAGapAndNoOtherLetter() {
        val damaged = sent[0].copyOf()
        // The fourth letter of the first row: the row is the second packet, and its words begin behind two bytes of address and three signs.
        val at = 1 + 46 + 4 + 2 + 3 + 3
        damaged[at] = (damaged[at].toInt() xor 1).toByte()
        val w = Written(150)
        w.reads(damaged)
        assertEquals("Der Wärter grüßt vom Turm.".replaceRange(3, 4, " "), w.says[0])
    }

    @Test
    fun speakersHaveTheirColors() {
        fun odd(c: Int) = (if (Integer.bitCount(c) % 2 == 0) c or 0x80 else c).toByte()
        val four = intArrayOf(0x15, 0x02, 0x49, 0x5E, 0x64, 0x73, 0x38, 0x2F, 0xD0, 0xC7, 0x8C, 0x9B, 0xA1, 0xB6, 0xFD, 0xEA).map { it.toByte() }
        val w = Written(150)
        w.take(byteArrayOf(four[1], four[0], four[0], four[5], four[0], four[8], four[0], four[8], four[3], four[0]) + ByteArray(32) { odd(0x20) })
        val row = "\u000B\u000B\u0003Who is there?\u0006Nobody.\u000A\u000Anot this"
        w.take(byteArrayOf(four[1 or (20 and 1 shl 3)], four[20 shr 1]) + row.padEnd(40).map { odd(it.code) }.toByteArray())
        assertEquals(listOf(Written.Run("Who is there?", 3), Written.Run(" Nobody.", 6)), w.lines.single().runs)
    }

    @Test
    fun theTableNamesThePages() {
        val d = byteArrayOf(0x0A, 4, 'd'.code.toByte(), 'e'.code.toByte(), 'u'.code.toByte(), 0, 0x56, 15) +
            "ger".encodeToByteArray() + byteArrayOf(17, 0x50) + "ger".encodeToByteArray() + byteArrayOf(9, 0) + "eng".encodeToByteArray() + byteArrayOf(40, 0x88.toByte())
        assertEquals(listOf(TextPage(150, "ger", false), TextPage(888, "eng", true)), TextPage.of(d))
        assertEquals(emptyList<TextPage>(), TextPage.of(null))
        assertEquals("one that was cut off", 1, TextPage.of(d.copyOf(d.size - 3).also { it[7] = 5 }).size)
    }
}
