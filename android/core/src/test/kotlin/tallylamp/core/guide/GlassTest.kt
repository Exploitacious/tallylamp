package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test

class GlassTest {
    private fun logo(vararg parts: Pair<Long, Int>) = parts.flatMap { (color, n) -> List(n) { color.toInt() } }.toIntArray()

    @Test
    fun `a logo that nobody has looked at yet stands on the glass it can be read on`() {
        assertEquals("dark letters and nothing around them", Glass.LIGHT, Glass.of(logo(0xFF14202EL to 30, 0x00000000L to 70)))
        assertEquals("white ones", Glass.DARK, Glass.of(logo(0xFFFFFFFFL to 30, 0x00000000L to 70)))
        assertEquals("a bright sign with its name in black", Glass.LIGHT, Glass.of(logo(0xFFFFC020L to 60, 0xFF000000L to 20, 0x00000000L to 20)))
        assertEquals("what is seen through is no color", Glass.DARK, Glass.of(logo(0xFFE8E8E8L to 10, 0x10000000L to 90)))
        assertEquals("nothing to see at all", Glass.DARK, Glass.of(logo(0x00000000L to 100)))
    }
}
