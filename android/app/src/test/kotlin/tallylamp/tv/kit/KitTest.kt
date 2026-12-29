package tallylamp.tv.kit

import org.junit.Assert.assertEquals
import org.junit.Test

class KitTest {
    @Test
    fun `the bars fill while the provider is waited for`() {
        assertEquals("nobody has asked it yet", 0, barsFilled("line", 9000, 0))
        assertEquals(listOf(0, 1, 3, 7, 7), listOf(0L, 600L, 1800L, 4000L, 60_000L).map { barsFilled("opening", it, 0) })
        assertEquals("one that takes its time here", listOf(1, 3, 6, 7), listOf(1800L, 4000L, 8000L, 9000L).map { barsFilled("opening", it, 6000) })
        assertEquals("something came in", 7, barsFilled("bytes", 10, 6000))
    }

    @Test
    fun `a plate without a logo says which channel it is`() {
        assertEquals(listOf("Lumen", "ABC 25", "HBO", "Harbor", "24OL", "TV"), listOf("Lumen TV", "ABC 25 Fairmont", "HBO Signature East", "Harbor Racing", "24 Otter Lane", "TV").map(::shortName))
    }
}
