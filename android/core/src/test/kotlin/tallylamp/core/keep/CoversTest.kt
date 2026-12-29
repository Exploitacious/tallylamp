package tallylamp.core.keep

import java.time.ZoneOffset
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.Line
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say

/** The same rule as internal/model/covers.go and web/src/lib/guide/covers.ts, by the same cases. */
class CoversTest {
    private val says = Say(zone = ZoneOffset.UTC)

    /** Seconds after midnight of a day. */
    private fun at(h: Int, m: Int) = 86_400L + h * 3600L + m * 60L
    private val cellar = Span(at(3, 30), at(5, 0), "A Cellar")

    private fun rec(from: Long, to: Long, title: String = "Last fifteen minutes", state: String = "scheduled", ofProgram: Boolean = false, since: Long = if (state == "recording") from else 0) =
        Recording(1, Card("r:1", "recording", title), "c:a", "A", from, to, state, ofProgram = ofProgram, since = since)

    @Test
    fun `all of it is all of it but what a guide is off by`() {
        assertEquals(Cover.OWN, covers(rec(at(3, 30), at(5, 0), "A Cellar"), cellar))
        assertEquals("five minutes late and five over", Cover.OWN, covers(rec(at(3, 35), at(5, 5), "A Cellar"), cellar))
        assertEquals("longer on both sides", Cover.ALL, covers(rec(at(1, 0), at(7, 0)), cellar))
        assertEquals("six minutes are missing", Cover.PART, covers(rec(at(3, 36), at(5, 0)), cellar))
        assertEquals("of a short program a tenth", Cover.PART, covers(rec(at(3, 34), at(4, 0)), Span(at(3, 30), at(4, 0), "x")))
        assertEquals(Cover.PART, covers(rec(at(4, 45), at(5, 0)), cellar))
        assertEquals("as much over one end as a guide is off by is its neighbor", null, covers(rec(at(4, 55), at(6, 0)), cellar))
        assertNull(covers(rec(at(5, 0), at(6, 0)), cellar))
    }

    @Test
    fun `of the same hours it is the program's own only by its name or when it was made of it`() {
        assertEquals("the same hours under another name", Cover.ALL, covers(rec(at(3, 30), at(5, 0)), cellar))
        assertEquals("five minutes missing", Cover.ALL, covers(rec(at(3, 35), at(5, 0)), cellar))
        assertEquals("a minute more at each end", Cover.ALL, covers(rec(at(3, 29), at(5, 1)), cellar))
        assertEquals("made of the program", Cover.OWN, covers(rec(at(3, 30), at(5, 0), ofProgram = true), cellar))
        val locked = rec(at(3, 30), at(5, 0)).let { it.copy(card = it.card.copy(lock = LockShut)) }
        assertEquals("a locked one has no name to say", Cover.OWN, covers(locked, cellar))
        assertEquals("its name in small letters", Cover.OWN, covers(rec(at(3, 30), at(5, 0), "a cellar"), cellar))
    }

    /** Somebody's own booking is named with its hours wherever it is said or taken away. */
    @Test
    fun `the same hours under another name are said and canceled by that name`() {
        val mine = rec(at(3, 30), at(5, 0), "Movie night")
        assertEquals("“Movie night” will record 3:30 to 5:00 AM.", otherSaid(mine, cellar, says))
        assertEquals(Cancel("Cancel “Movie night”", "3:30 to 5:00 AM"), cancelOf(mine, cellar, says))
        assertEquals("Canceled “Movie night”, 3:30 to 5:00 AM.", canceledSaid(mine, cellar, says))
    }

    /** The house says when a running one ends: its extra minutes give way to another recording, so it is not always the end and the padding added up. */
    @Test
    fun `one that runs goes on to where the recorder lets go`() {
        val part = rec(at(4, 30), at(4, 45), state = "recording").copy(padStop = 10, until = at(4, 50))
        assertEquals("“Last fifteen minutes” is recording 4:30 to 4:50 AM of this.", partSaid(part, cellar, says))
        assertEquals(Cancel("Stop and delete “Last fifteen minutes”", "4:30 to 4:50 AM"), cancelOf(part, cellar, says))
        assertEquals(at(4, 50), part.ends)
        assertEquals("before the house has said it", at(4, 55), part.copy(until = 0).ends)
    }

    @Test
    fun `the connection says until when it records, on this screen's clock`() {
        val line = Line(state = "busy", use = "recording", say = "Recording part: Movie night", recording = rec(at(4, 30), at(4, 45), "Movie night", "recording").copy(until = at(4, 50)))
        assertEquals("Recording part: Movie night until 4:50 AM", line.words(says, at(4, 35)))
        assertEquals("over midnight with its day", "Recording part: Movie night until 4:50 AM ${says.weekday(at(4, 50)).take(3)}", line.words(says, at(4, 35) - 86_400))
        assertEquals("one that nobody here may hear of", "Recording something", line.copy(say = "Recording something", recording = null).words(says, at(4, 35)))
    }

    @Test
    fun `what was made of the program or of the game is its own, also when it began late`() {
        val late = rec(at(4, 30), at(5, 0), "A Cellar", ofProgram = true)
        assertEquals(Cover.OWN, covers(late, cellar))
        assertEquals("hours somebody chose and called after it are not", Cover.PART, covers(late.copy(ofProgram = false), cellar))
        assertEquals(Cover.PART, covers(late, cellar.copy(title = "Another")))
        val game = Span(at(3, 0), at(6, 0), "Comets at Vipers", "e:1")
        assertEquals(Cover.OWN, covers(rec(at(5, 30), at(6, 30)).copy(event = "e:1"), game))
        assertEquals("also without an hour", Cover.OWN, covers(rec(at(5, 30), at(6, 30)).copy(event = "e:1"), Span(0, 10_800, "x", "e:1")))
    }

    @Test
    fun `a part is said with the booking and the hours of it`() {
        val part = rec(at(4, 45), at(5, 0))
        assertEquals("“Last fifteen minutes” will record 4:45 to 5:00 AM of this.", partSaid(part, cellar, says))
        assertEquals("“Last fifteen minutes” is recording 4:45 to 5:00 AM of this.", partSaid(part.copy(state = "recording", since = at(4, 45)), cellar, says))
        assertEquals("“Last fifteen minutes” is waiting to record 4:45 to 5:00 AM of this.", partSaid(part.copy(state = "recording"), cellar, says))
        assertEquals("“Last fifteen minutes” has a recording conflict for 4:45 to 5:00 AM of this.", partSaid(part.copy(clash = "x"), cellar, says))
        assertEquals("Another recording will record 4:45 to 5:00 AM of this.", partSaid(part.copy(card = part.card.copy(lock = LockShut)), cellar, says))
        assertEquals("only what is of this program", "“All night” will record 4:00 to 5:00 AM of this.", partSaid(rec(at(4, 0), at(7, 0), "All night"), cellar, says))
        assertEquals("“All night” will record 1:00 to 7:00 AM.", otherSaid(rec(at(1, 0), at(7, 0), "All night"), cellar, says))
        assertNull(otherSaid(rec(at(3, 30), at(5, 0), "A Cellar"), cellar, says))
    }

    @Test
    fun `what a press takes away is named by what goes`() {
        val part = rec(at(4, 45), at(5, 0))
        assertEquals(Cancel("Cancel “Last fifteen minutes”", "4:45 to 5:00 AM"), cancelOf(part, cellar, says))
        assertEquals("Canceled “Last fifteen minutes”, 4:45 to 5:00 AM.", canceledSaid(part, cellar, says))
        val running = part.copy(state = "recording", since = at(4, 45))
        assertEquals("Stop and delete “Last fifteen minutes”", cancelOf(running, cellar, says).label)
        assertEquals("Deleted “Last fifteen minutes”, 4:45 to 5:00 AM.", canceledSaid(running, cellar, says))
        assertEquals("nothing of it has come yet", "Cancel “Last fifteen minutes”", cancelOf(part.copy(state = "recording"), cellar, says).label)
        assertEquals("Cancel recording", cancelOf(part.copy(card = part.card.copy(lock = LockShut)), cellar, says).label)
        assertEquals("Canceled another recording, 4:45 to 5:00 AM.", canceledSaid(part.copy(card = part.card.copy(lock = LockShut)), cellar, says))
        val own = rec(at(3, 30), at(5, 0), "A Cellar")
        assertEquals(Cancel("Cancel recording", ""), cancelOf(own, cellar, says))
        assertNull(canceledSaid(own, cellar, says))
    }

    @Test
    fun `the whole of a program is its own booking before another, and parts stand apart`() {
        val all = listOf(rec(at(1, 0), at(7, 0), "All night").copy(id = 2), rec(at(4, 45), at(5, 0)).copy(id = 3), rec(at(3, 30), at(5, 0), "A Cellar").copy(id = 4), rec(at(3, 30), at(5, 0), state = "done").copy(id = 5))
        assertEquals(4L, all.keepingAll("c:a", cellar)?.id)
        assertEquals(listOf(3L), all.partsOf("c:a", cellar).map { it.id })
        assertNull(all.keepingAll("c:b", cellar))
    }
}
