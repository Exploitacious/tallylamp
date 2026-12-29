package tallylamp.tv.look

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.toArgb
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.Accent
import tallylamp.core.settings.Glass
import tallylamp.core.settings.SeeThrough
import tallylamp.core.settings.Theme

class TonesTest {
    private fun light(c: Color): Double {
        fun part(v: Float) = v.toDouble().let { if (it <= 0.04045) it / 12.92 else Math.pow((it + 0.055) / 1.055, 2.4) }
        return 0.2126 * part(c.red) + 0.7152 * part(c.green) + 0.0722 * part(c.blue)
    }
    private fun contrast(a: Color, b: Color) = listOf(light(a), light(b)).sorted().let { (it[1] + 0.05) / (it[0] + 0.05) }

    @Test
    fun `a color is the one the web app shows`() {
        fun hex(l: Double, c: Double, h: Double) = "%06x".format(oklch(l, c, h).toArgb() and 0xFFFFFF)
        // As browsers have them (CSS Color 4): white, black, and the primaries by their published coordinates.
        assertEquals(listOf("ffffff", "000000"), listOf(hex(1.0, 0.0, 0.0), hex(0.0, 0.0, 0.0)))
        assertEquals(listOf("ff0000", "00ff00", "0000ff"), listOf(hex(0.62796, 0.25768, 29.234), hex(0.86644, 0.29483, 142.495), hex(0.45201, 0.31321, 264.052)))
        assertTrue("one that no screen can show keeps its lightness", contrast(oklch(0.8, 0.4, 150.0), oklch(0.8, 0.0, 0.0)) < 1.25)
    }

    @Test
    fun `everything can be read in every room`() {
        for (theme in Theme.entries) for (glass in Glass.entries) {
            val t = Tones.of(theme, glass)
            fun atLeast(n: Double, ink: Color, on: Color, what: String) = contrast(ink, on).let { assertTrue("$theme $glass: $what has ${"%.1f".format(it)}", it >= n) }
            for (g in listOf(t.glass0, t.glass1, t.glass2, t.glass3)) atLeast(7.0, t.ink1, g, "ink on glass")
            for (b in t.allBars) {
                atLeast(7.0, t.ink1, b.wash, "ink on a wash")
                atLeast(4.5, b.mark, t.glass0, "a mark")
            }
            atLeast(7.0, t.ink2, t.glass0, "quiet ink")
            atLeast(4.5, t.ink3, t.glass0, "the quietest")
            atLeast(3.0, t.lamp, t.glass0, "the lamp")
            atLeast(7.0, t.overInk, t.over.copy(alpha = 1f), "ink over the picture")
        }
    }

    @Test
    fun `whatever color focus has, it is seen and can be read`() {
        for (accent in Accent.entries) for (theme in Theme.entries) {
            val t = Tones.of(theme, accent = accent)
            assertTrue("$accent: the ring", contrast(t.focus, t.glass3) >= 4.5)
            assertTrue("$accent: words on the button", contrast(t.onFocus, t.focus) >= 7)
        }
    }

    @Test
    fun `words over the picture are read on a white one, at every transparency`() {
        for (over in SeeThrough.entries) for (theme in Theme.entries) for (glass in Glass.entries) for (accent in Accent.entries) {
            val t = Tones.of(theme, glass, accent, over)
            // The glass with its dark under the words, over white: the brightest a picture gets, and anything darker is easier.
            val behind = t.over.compositeOver(t.under().compositeOver(Color.White))
            fun atLeast(n: Double, ink: Color, what: String) = contrast(ink, behind).let { assertTrue("$over $theme $glass $accent: $what has ${"%.2f".format(it)}", it >= n) }
            for ((ink, what) in listOf(t.overInk to "words", t.overInk2 to "quiet words", t.ink1 to "words of a sheet", t.ink2 to "quiet words of a sheet")) atLeast(4.5, ink, what)
            atLeast(3.0, t.focus, "the ring and the lit row")
            for (b in t.allBars) atLeast(3.0, b.mark, "a mark")
            // The clock has a transparency of its own, down to none at all.
            for (solid in listOf(1f, 0.8f, 0.45f, 0f)) {
                val clock = t.over.copy(alpha = solid)
                val there = clock.compositeOver(t.under(clock).compositeOver(Color.White))
                assertTrue("$over: the clock at $solid has ${"%.2f".format(contrast(t.overInk2, there))}", contrast(t.overInk2, there) >= 4.5)
            }
        }
    }

    @Test
    fun `between the lines the picture is seen as much as was chosen`() {
        for (over in SeeThrough.entries) {
            val t = Tones.of(over = over)
            val dark = t.under().alpha
            assertTrue("$over: no dark is added where the glass is dark enough", dark == 0f || over == SeeThrough.HALF || over == SeeThrough.MOST)
        }
        assertTrue(Tones.of(over = SeeThrough.MOST).let { it.over.alpha < 0.6f && it.under().alpha > 0.4f })
    }
}
