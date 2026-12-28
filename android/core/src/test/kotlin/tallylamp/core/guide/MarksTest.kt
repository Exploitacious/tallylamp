package tallylamp.core.guide

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder

class MarksTest {
    private fun rec(id: Long, from: String, to: String, state: String = "scheduled", channel: String = "c:1") = Recording(id, Card("r:$id", "recording", "x"), channel, start = at(from), stop = at(to), state = state, since = if (state == "recording") at(from) else 0)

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

    @Test
    fun `the words beside the ring promise nothing that will not happen`() {
        val lost = rec(4, "20:00", "21:00").copy(clash = "Conflicts with another recording")
        fun word(r: Recording, now: String) = Marks(listOf(r)).word("c:1", at("20:00"), at("21:00"), at(now))
        assertEquals("Will be recorded", word(rec(1, "19:58", "21:10"), "18:00"))
        assertEquals("Will be saved", word(rec(1, "19:58", "21:10"), "22:00"))
        assertEquals("Recording", word(rec(2, "20:00", "21:00", "recording").copy(clash = "Conflicts with another recording"), "20:30"))
        assertEquals("Waiting to record", word(rec(3, "20:00", "21:00", "waiting"), "20:30"))
        assertEquals("it runs, and there is no picture yet", "Waiting to record", word(rec(3, "20:00", "21:00", "recording").copy(since = 0), "20:01"))
        assertEquals("Recording conflict", word(lost, "18:00"))
        assertEquals("", word(rec(5, "22:00", "23:00"), "18:00"))
        assertEquals("and its mark is another one", Marks.RECORD or Marks.LOST, Marks(listOf(lost)).of("c:1", at("20:00"), at("21:00")))
    }
}
