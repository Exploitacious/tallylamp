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
        // Its hours begin two minutes early and end four after, which is what a guide is off by.
        val marks = Marks(listOf(rec(1, "19:58", "21:04"), rec(2, "22:00", "23:00", "recording"), rec(3, "12:00", "13:00", "done")), listOf(Reminder("c:1@${at("23:00")}", "c:1", at("23:00"), "x", 5)))
        assertEquals(Marks.RECORD, marks.of("c:1", at("20:00"), at("21:00"), "x"))
        assertEquals("the one after it", 0, marks.of("c:1", at("21:00"), at("22:00"), "x"))
        assertEquals("the one before", 0, marks.of("c:1", at("19:00"), at("20:00"), "x"))
        assertEquals(Marks.RECORD or Marks.RUNNING, marks.of("c:1", at("22:00"), at("23:00"), "x"))
        assertEquals(Marks.REMIND, marks.of("c:1", at("23:00"), at("23:30"), "x"))
        assertEquals("over and done is no mark", 0, marks.of("c:1", at("12:00"), at("13:00"), "x"))
        assertEquals("another channel", 0, marks.of("c:2", at("20:00"), at("21:00"), "x"))
        assertTrue(marks.running("c:1"))
        assertEquals(1L, marks.recording("c:1", at("20:00"), at("21:00"), "x")?.id)
        assertNull(marks.recording("c:1", at("21:00"), at("21:30"), "x"))
    }

    @Test
    fun `the words beside the ring promise nothing that will not happen`() {
        val lost = rec(4, "20:00", "21:00").copy(clash = "Conflicts with another recording")
        fun word(r: Recording, now: String) = Marks(listOf(r)).word("c:1", at("20:00"), at("21:00"), "x", at(now))
        assertEquals("Will be recorded", word(rec(1, "19:58", "21:10"), "18:00"))
        assertEquals("Will be saved", word(rec(1, "19:58", "21:10"), "22:00"))
        assertEquals("Recording", word(rec(2, "20:00", "21:00", "recording").copy(clash = "Conflicts with another recording"), "20:30"))
        assertEquals("Waiting to record", word(rec(3, "20:00", "21:00", "waiting"), "20:30"))
        assertEquals("it runs, and there is no picture yet", "Waiting to record", word(rec(3, "20:00", "21:00", "recording").copy(since = 0), "20:01"))
        assertEquals("Recording conflict", word(lost, "18:00"))
        assertEquals("", word(rec(5, "22:00", "23:00"), "18:00"))
        assertEquals("and its mark is another one", Marks.RECORD or Marks.LOST, Marks(listOf(lost)).of("c:1", at("20:00"), at("21:00"), "x"))
    }

    @Test
    fun `hours that reach further into the next program than a guide is off by are a part of that one`() {
        val marks = Marks(listOf(rec(1, "19:58", "21:10")))
        assertEquals(Marks.RECORD, marks.of("c:1", at("20:00"), at("21:00"), "x"))
        assertEquals(Marks.RECORD or Marks.PART, marks.of("c:1", at("21:00"), at("22:00"), "x"))
    }

    @Test
    fun `a short stretch booked by hand is a part, and its mark never the full one`() {
        val stretch = rec(6, "20:45", "21:00")
        val marks = Marks(listOf(stretch))
        fun of(m: Marks) = m.of("c:1", at("20:00"), at("21:00"), "x")
        assertEquals(Marks.RECORD or Marks.PART, of(marks))
        assertNull("it does not keep the program", marks.recording("c:1", at("20:00"), at("21:00"), "x"))
        assertEquals(listOf(6L), marks.parts("c:1", at("20:00"), at("21:00"), "x").map { it.id })
        assertEquals("Part will be recorded", marks.word("c:1", at("20:00"), at("21:00"), "x", at("18:00")))
        val says = tallylamp.core.words.Say()
        assertEquals("and which part, by which booking", listOf("“x” will record ${says.range(at("20:45"), at("21:00"))} of this."), marks.said("c:1", at("20:00"), at("21:00"), "x", says))
        assertEquals("nothing to add to a full mark of its own", emptyList<String>(), Marks(listOf(rec(7, "20:00", "21:00"))).said("c:1", at("20:00"), at("21:00"), "x", says))
        val runs = Marks(listOf(rec(6, "20:45", "21:00", "recording")))
        assertEquals("not filled also while it runs", Marks.RECORD or Marks.PART, of(runs))
        assertEquals("Part is being recorded", runs.word("c:1", at("20:00"), at("21:00"), "x", at("20:50")))
        val both = Marks(listOf(stretch, rec(7, "20:00", "21:00")))
        assertEquals("with the whole booked beside it the program has its full mark", Marks.RECORD, of(both))
        assertEquals(emptyList<Recording>(), both.parts("c:1", at("20:00"), at("21:00"), "x"))
    }
}
