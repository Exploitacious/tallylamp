package tallylamp.core.browse

import org.junit.Assert.assertEquals
import org.junit.Test

class ShelvesTest {
    @Test
    fun `none is said only of a count that is known and zero`() {
        assertEquals("nobody has said yet how many there are", NoShelves.WAIT, noShelves(null))
        assertEquals("there are titles, only no shelf of them", NoShelves.RECOMMENDED, noShelves(6))
        assertEquals(NoShelves.NONE, noShelves(0))
    }
}
