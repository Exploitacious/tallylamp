package tallylamp.tv.guide

import org.junit.Assert.assertEquals
import org.junit.Test

/** A cell of the guide that has room for a few letters only. Each is ten wide here. */
class WholeLettersTest {
    private fun cut(edge: Float, near: Int) = wholeLetters(edge, near) { it * 10f }

    @Test
    fun `a letter that does not fit whole is left out`() {
        assertEquals("the edge runs through the fifth letter", 40f, cut(46f, near = 5), 0f)
        assertEquals("it ends where a letter ends", 40f, cut(40f, near = 4), 0f)
    }

    @Test
    fun `where not one letter fits there is none`() {
        assertEquals(0f, cut(6f, near = 1), 0f)
    }
}
