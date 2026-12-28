package tallylamp.tv.settings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Where the ring goes when a line that could not be had has given way to what was asked for. */
class CameForTest {
    private fun line(id: String) = Line.Does(id, id) {}
    private val locked = lacking("guide/missing", "Program guides", "", locked = true) {}
    private val had = listOf(line("house/line"), line("house/lists"), Line.Head("Program guides"), locked, line("service/subtitles"))

    @Test
    fun `to what stands in its place, and not to the line above, which does something at once`() {
        val now = listOf(line("house/line"), line("house/ends"), line("house/lists"), Line.Head("Program guides"), line("guide/own"), line("guide/add"), line("service/subtitles"))
        assertEquals("guide/own", cameFor(had, now, "guide/missing"))
    }

    @Test
    fun `nowhere while it is still there, or when the ring was on another line`() {
        assertNull(cameFor(had, had, "guide/missing"))
        assertNull(cameFor(had, had.filter { it.id != "guide/missing" }, "house/lists"))
        assertNull("a line that went for another reason", cameFor(had, listOf(line("house/line")), "service/subtitles"))
    }
}
