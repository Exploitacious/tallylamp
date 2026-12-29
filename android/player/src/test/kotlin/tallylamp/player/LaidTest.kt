package tallylamp.player

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Which words stand at a moment. */
class LaidTest {
    @Test
    fun whatStandsAtAMoment() {
        val all = listOf(Stands(10, 20, "one"), Stands(20, 30, "two"), Stands(50, 60, "three"))
        assertNull(all.at(9))
        assertEquals("one", all.at(10))
        assertEquals("two", all.at(20))
        assertEquals("two", all.at(29))
        assertNull("between two of them there is nothing", all.at(30))
        assertEquals("three", all.at(59))
        assertNull(all.at(60))
        assertNull(emptyList<Stands<String>>().at(5))
    }
}
