package tallylamp.tv.kit

import androidx.compose.ui.geometry.Rect
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Numbers as on a screen of 960 by 540, with 32 and 22 kept free at its sides and ends. */
class RoomBesideTest {
    private fun room(over: Rect?) = roomBeside(960f, 540f, over, 32f, 22f, 12f, 220f, 64f)

    @Test
    fun `a sentence lies beside a sheet, under or over a question, and never on either`() {
        assertEquals("with nothing there it has the screen", Rect(32f, 22f, 928f, 518f), room(null))
        val sheet = Rect(632f, 0f, 960f, 540f)
        assertEquals("left of a sheet", Rect(32f, 22f, 620f, 518f), room(sheet))
        val question = Rect(250f, 120f, 710f, 420f)
        assertEquals("under a question", Rect(32f, 432f, 928f, 518f), room(question))
        val low = Rect(250f, 200f, 710f, 520f)
        assertEquals("over one that reaches the foot", Rect(32f, 22f, 928f, 188f), room(low))
        val tall = Rect(250f, 30f, 710f, 510f)
        assertEquals("and in the strip beside one that leaves neither", Rect(32f, 22f, 238f, 518f), room(tall))
        for (over in listOf(sheet, question, low, tall)) assertFalse("$over", room(over).overlaps(over))
        assertTrue(room(sheet).width >= 220f)
    }
}
