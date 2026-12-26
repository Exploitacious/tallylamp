package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder

class MarksTest {
    private fun rec(id: Long, from: String, to: String, state: String = "scheduled", channel: String = "c:1") = Recording(id, Card("r:$id", "recording", "x"), channel, start = at(from), stop = at(to), state = state)

    @Test
    fun `a program is marked by the recording that keeps it, and not by its neighbor's`() {
        // It begins two minutes early and goes on for ten after the end.
        val marks = Marks(listOf(rec(1, "19:58", "21:10"), rec(2, "22:00", "23:00", "recording"), rec(3, "12:00", "13:00", "done")), listOf(Reminder("c:1@${at("23:00")}", "c:1", at("23:00"), "x", 5)))
        assertEquals(Marks.RECORD, marks.of("c:1", at("20:00"), at("21:00")))
        assertEquals("the one after it", 0, marks.of("c:1", at("21:00"), at("22:00")))
        assertEquals("the one before", 0, marks.of("c:1", at("19:00"), at("20:00")))
        assertEquals(Marks.RECORD or Marks.RUNNING, marks.of("c:1", at("22:00"), at("23:00")))
        assertEquals(Marks.REMIND, marks.of("c:1", at("23:00"), at("23:30")))
        assertEquals("over and done is no mark", 0, marks.of("c:1", at("12:00"), at("13:00")))
        assertEquals("another channel", 0, marks.of("c:2", at("20:00"), at("21:00")))
        assertTrue(marks.running("c:1"))
        assertEquals(1L, marks.recording("c:1", at("20:00"), at("21:00"))?.id)
        assertNull(marks.recording("c:1", at("21:00"), at("21:30")))
    }
}
