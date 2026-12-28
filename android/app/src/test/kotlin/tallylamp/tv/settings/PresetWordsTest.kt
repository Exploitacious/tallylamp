package tallylamp.tv.settings

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.keys.KeyMap
import tallylamp.core.keys.KeyPreset
import tallylamp.core.keys.Press

/** What the sheet of a preset says a button did before. */
class PresetWordsTest {
    @Test
    fun `a long press with nothing of its own did what a short one does, and not nothing`() {
        val free = KeyPreset.TIVIMATE.changes(KeyMap.DEFAULT).filter { it.press == Press.HOLD && it.was == null }
        assertEquals(listOf("Before: same as short press"), free.map(::before).distinct())
        // The way back gives them up again, which is not "nothing" either.
        val had = KeyPreset.TIVIMATE.keys
        assertEquals(listOf("Before: history"), KeyPreset.OURS.changes(had).filter { it.place == free.first().place && it.key.label == "Up" }.map(::before))
    }
}
