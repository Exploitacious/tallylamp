package tallylamp.core.qr

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class QrTest {
    // Drawn by qrencode 4.1 (-8 -l M), an implementation that is not ours. "#" is dark.
    private val tallylamp = """
        #######.#..#..#######
        #.....#.##..#.#.....#
        #.###.#...#...#.###.#
        #.###.#.##.##.#.###.#
        #.###.#..#.#..#.###.#
        #.....#..####.#.....#
        #######.#.#.#.#######
        ........#..##........
        #.##.###...##.#..#.##
        ...##..###.######.#.#
        ####..##.#.#.###...##
        #.......#..#...###.#.
        ...####.###.####...#.
        ........#.##..#.#.##.
        #######.#..###.##....
        #.....#.###....#.###.
        #.###.#..#..#.#####..
        #.###.#.#..#..#..###.
        #.###.#.###.#.#...#..
        #.....#...#..#.#....#
        #######.#.#..#...##..
    """.trimIndent()

    @Test
    fun `it draws what another implementation draws`() =
        assertEquals(tallylamp, checkNotNull(Qr.of("tallylamp")).joinToString("\n") { row -> row.joinToString("") { if (it) "#" else "." } })

    @Test
    fun `a longer address takes a larger code, and what does not fit is none`() {
        assertEquals(33, Qr.of("https://tallylamp.home.arpa/pair?code=KTRXWB")!!.size)
        assertEquals(57, Qr.of("x".repeat(213))!!.size)
        assertNull(Qr.of("x".repeat(214)))
    }

    /** Every size there is, by the hash of what web/src/lib/qr.ts draws. qrencode draws the same, but for three where it takes another of the eight masks. */
    @Test
    fun `every size is drawn as the web app draws it`() {
        val address = "http://192.168.1.5:9292/pair?code=".repeat(9)
        val theirs = mapOf(
            14 to "f750d1b88df6517e", 26 to "e73f83469f34a0e4", 42 to "6806f86340188375", 62 to "08f40859a29f37ab", 84 to "f980272f9ec641ef",
            106 to "9277e86d4aa6a6ee", 122 to "303300a82968e03d", 152 to "ce575e5f38a55593", 180 to "3fcc34124432cc0d", 213 to "85a08c764889e248",
        )
        for ((i, e) in theirs.entries.withIndex()) {
            val m = checkNotNull(Qr.of(address.take(e.key)))
            assertEquals("${e.key} bytes", i * 4 + 21, m.size)
            val text = m.joinToString("\n") { row -> row.joinToString("") { if (it) "#" else "." } }
            assertEquals("${e.key} bytes", e.value, java.security.MessageDigest.getInstance("SHA-256").digest(text.encodeToByteArray()).joinToString("") { "%02x".format(it) }.take(16))
        }
    }
}
