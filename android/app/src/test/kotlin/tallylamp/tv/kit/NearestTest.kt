package tallylamp.tv.kit

import androidx.compose.ui.geometry.Rect
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class NearestTest {
    private fun row(n: Int) = Rect(0f, n * 50f, 300f, n * 50f + 40f)

    @Test
    fun `the thing that moved into its place has the ring, then whatever is closest`() {
        val from = row(2)
        assertEquals("the next one moved up", "fourth", nearestTo(from, listOf("first" to row(0), "second" to row(1), "fourth" to row(2), "fifth" to row(3))))
        assertEquals("the last went: the one before", "second", nearestTo(from, listOf("first" to row(0), "second" to row(1))))
        assertEquals("what is not laid out is nowhere", "first", nearestTo(from, listOf("first" to row(0), "gone" to null)))
        assertNull(nearestTo(from, listOf("gone" to null)))
    }
}
