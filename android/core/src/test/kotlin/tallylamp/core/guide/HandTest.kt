package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Test

class HandTest {
    @Test
    fun `it goes by rows, held for two seconds by pages, and never past an end`() {
        val h = Hand(5, 40, 7)
        assertEquals(6, h.move(1))
        assertEquals(7, h.move(1, held = 1900))
        assertEquals(14, h.move(1, held = 2000))
        assertEquals(0, h.pages(-3))
        assertEquals(39, h.to(99))
        assertEquals("where Back puts it", 5, h.from)
    }

    @Test
    fun `digits send it to a place`() {
        val h = Hand(5, 40, 7)
        assertEquals("the first is the first", 0, h.digit(1))
        assertEquals("the twelfth", 11, h.digit(2))
        assertEquals("12", h.typed)
        assertEquals("a third digit leads past the end, and begins a new number", 2, h.digit(3))
        assertEquals("3", h.typed)
        h.move(1)
        assertEquals("an arrow is no digit", "", h.typed)
        assertEquals("a zero alone is no place", 3, h.digit(0))
    }
}
