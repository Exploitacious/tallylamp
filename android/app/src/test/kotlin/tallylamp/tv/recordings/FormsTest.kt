package tallylamp.tv.recordings

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.keep.OwnTime

/** What the recording form says about "Default", held against what the server does (internal/keep). */
class FormsTest {
    private val once = OwnTime(day = LocalDate.of(2031, 3, 14), from = 23 * 60)
    private val utc = ZoneId.of("UTC")
    private val east = ZoneId.of("America/New_York")
    private val now = LocalDateTime.of(2031, 3, 14, 12, 0).atZone(utc).toEpochSecond()

    @Test
    fun `only a repeating recording is promised the ten minutes of the late evening`() {
        assertFalse("one recording ends as the household has it, also at 11 PM", lateRepeat(once, utc, utc, now))
        assertFalse(lateRepeat(once.copy(recording = 7), utc, utc, now))
        assertTrue("every day, from 11 PM", lateRepeat(once.copy(nights = emptySet()), utc, utc, now))
        assertTrue("and in the early hours", lateRepeat(once.copy(from = 60, nights = setOf(1), rule = 3), utc, utc, now))
        assertFalse("a repeat at noon is no late evening", lateRepeat(once.copy(from = 12 * 60, nights = emptySet()), utc, utc, now))
    }

    @Test
    fun `late is what the household's clock says is late`() {
        // 11 PM on a TV that reads UTC is 7 PM where the household is, and the other way round 7 PM there is 11 PM here.
        assertFalse(lateRepeat(once.copy(nights = emptySet()), utc, east, now))
        assertTrue(lateRepeat(once.copy(from = 3 * 60, nights = emptySet()), utc, east, now))
    }

    @Test
    fun `the list says what Default comes to, and the ten minutes where they apply`() {
        assertEquals("Shared setting: none", afterSays(null, 0, late = false))
        assertEquals("Shared setting: 5 minutes", afterSays(null, 5, late = false))
        assertEquals("Shared setting: none. $LATE_ABOUT", afterSays(null, 0, late = true))
        assertEquals("Shared setting: 1 minute. $LATE_ABOUT", afterSays(null, 1, late = true))
        assertEquals("only Default says what the household has", "", afterSays(10, 0, late = true))
        assertEquals("and nothing is said before that is known", "", afterSays(null, null, late = true))
    }
}
