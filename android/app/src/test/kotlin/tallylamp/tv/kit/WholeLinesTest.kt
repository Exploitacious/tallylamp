package tallylamp.tv.kit

import org.junit.Assert.assertEquals
import org.junit.Test

/** Lines of 40 with 2 between them, and 5 kept free at the head of what is seen. */
class WholeLinesTest {
    @Test
    fun `a list goes on to where the next line begins, and only where there is room`() {
        assertEquals("a line cut at the head goes out whole", 7f, toWholeLine(listOf(-30f, 12f, 54f), 5f, 500f), 0f)
        assertEquals("at rest already", 0f, toWholeLine(listOf(-37f, 5f, 47f), 5f, 500f), 0f)
        assertEquals("the list has not been moved: nothing is above", 0f, toWholeLine(listOf(5f, 47f, 89f), 5f, 500f), 0f)
        assertEquals("at its end there is no room to go on", 0f, toWholeLine(listOf(-30f, 12f, 54f), 5f, 6f), 0f)
        assertEquals("a line that is gone past the head leaves no dot of itself", 0f, toWholeLine(listOf(-60f, 2f), 5f, 500f), 0f)
        assertEquals("nothing is below the head", 0f, toWholeLine(listOf(-60f), 5f, 500f), 0f)
    }
}
