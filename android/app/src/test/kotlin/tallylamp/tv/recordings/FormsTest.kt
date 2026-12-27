package tallylamp.tv.recordings

import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.keep.OwnTime

/** What the recording form says about "Default", held against what the server does (internal/keep). */
class FormsTest {
    private val once = OwnTime(day = LocalDate.of(2031, 3, 14), from = 23 * 60)

    @Test
    fun `only a repeating recording is promised the ten minutes of the late evening`() {
        assertEquals("one recording ends as the household has it, also at 11 PM", "Shared setting: none", afterSays(null, 0, once))
        assertEquals("Shared setting: 5 minutes", afterSays(null, 5, once.copy(recording = 7)))
        assertEquals("Shared setting: none. $LATE_TOO", afterSays(null, 0, once.copy(nights = emptySet())))
        assertEquals("Shared setting: 1 minute. $LATE_TOO", afterSays(null, 1, once.copy(nights = setOf(1), rule = 3)))
        assertEquals("only Default says what the household has", "", afterSays(10, 0, once.copy(nights = emptySet())))
        assertEquals("and nothing is said before that is known", "", afterSays(null, null, once.copy(nights = emptySet())))
    }
}
