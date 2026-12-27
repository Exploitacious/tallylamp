package tallylamp.core.remind

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Then
import tallylamp.core.wire.Card
import tallylamp.core.wire.Line
import tallylamp.core.wire.Viewer

class RemindersTest {
    private val start = 1_000_000L
    private fun kept(key: String = "a", start: Long = this.start, before: Int = 5) = Remembered.Kept("c:x@$key", "c:x", start, "Harbor Derby", before)
    private val quiet = Settings().with(All.Recordings.seconds, 30)
    private val acts = quiet.with(All.Recordings.then, Then.SWITCH)

    @Test
    fun `a card comes so many minutes before, and goes`() {
        val has = Remembered("sam", listOf(kept()))
        assertNull(Reminding(quiet, has).due(start - 301))
        assertEquals("the alarm is set for it", start - 300, Reminding(quiet, has).next(start - 5000))
        val d = Reminding(quiet, has).due(start - 300)!!
        assertEquals(start - 270, d.until)
        assertFalse(d.switches)
        val after = Reminding(quiet, has.did(d.of.key, d.then))
        assertNull(after.due(start - 200))
        assertNull(after.due(start))
        assertNull(after.next(start - 200))
    }

    @Test
    fun `the channel changes as the program begins, and not minutes before`() {
        val has = Remembered("sam", listOf(kept()))
        val first = Reminding(acts, has).due(start - 300)!!
        assertFalse("five minutes early nobody wants to be taken from what they watch", first.switches)
        val then = Reminding(acts, has.did(first.of.key, first.then))
        assertEquals("another card for the last seconds", start - 30, then.next(start - 200))
        val last = then.due(start - 30)!!
        assertEquals(start to true, last.until to last.switches)
        assertNull("once", Reminding(acts, has.did(last.of.key, last.then)).due(start + 1))
        val at = Reminding(acts, Remembered("sam", listOf(kept(before = 0)))).due(start)!!
        assertEquals("told as it begins, there is time to say no", start + 30 to true, at.until to at.switches)
    }

    @Test
    fun `whoever wants to be told again as it begins is`() {
        val has = Remembered("sam", listOf(kept())).did(kept().key, Did.AGAIN)
        assertEquals(start, Reminding(quiet, has).next(start - 100))
        assertEquals(Did.DONE, Reminding(quiet, has).due(start)!!.then)
        assertNull("not now is not now", Reminding(acts, has.did(kept().key, Did.DONE)).next(start - 200))
    }

    @Test
    fun `a box that was asleep tells it when it is back, but not when the program is long under way`() {
        val r = Reminding(quiet, Remembered("sam", listOf(kept())))
        assertEquals(start + 150, r.due(start + 120)!!.until)
        assertNull(r.due(start + LATE))
        val late = Reminding(acts, Remembered("sam", listOf(kept())).did(kept().key, Did.SHOWN)).due(start - 4)!!
        assertEquals("woken with four seconds left, nobody could say no in time", start + 26, late.until)
    }

    @Test
    fun `of two that are due the sooner one goes first, and the other one after it`() {
        val a = kept("a", start + 60)
        val b = kept("b", start)
        val has = Remembered("sam", listOf(a, b))
        assertEquals(b.key, Reminding(quiet, has).due(start - 200)!!.of.key)
        assertEquals(a.key, Reminding(quiet, has.did(b.key, Did.DONE)).due(start - 200)!!.of.key)
    }

    @Test
    fun `the list of the house holds, but what begins this minute is not lost with it`() {
        val a = kept("a", start)
        val b = kept("b", start + 5000)
        val had = Remembered("sam", listOf(a, b)).did(a.key, Did.AGAIN)
        val at = had.with("sam", start + 1, listOf(b))
        assertEquals(listOf(a, b), at.list)
        assertEquals("and neither is what they said", Did.AGAIN, at.did[a.key])
        assertEquals("taken off on a phone", listOf(b), had.with("sam", start - 400, listOf(b)).list)
        assertEquals("over", listOf(b), had.with("sam", start + LATE, listOf(b)).list)
        assertEquals("somebody else has reminders of their own", emptyList<Any>(), had.with("ada", start + 1, emptyList()).list)
    }

    @Test
    fun `it never changes the channel when that would stop somebody else`() {
        val busy = Line(state = "busy", say = "", card = Card("c:b", "channel", "B"), use = "live")
        fun on(vararg screens: String, mine: Boolean = true) = busy.copy(mine = mine, viewers = screens.map { Viewer(it, it, it, it, true) })
        assertTrue(mayChange(Line(state = "free", say = ""), "tv", "c:x"))
        assertTrue("only this TV is on it", mayChange(on("tv"), "tv", "c:x"))
        assertFalse("the kitchen watches along", mayChange(on("tv", "kitchen"), "tv", "c:x"))
        assertFalse("a recording", mayChange(busy.copy(use = "record"), "tv", "c:x"))
        assertFalse(mayChange(on("kitchen", mine = false), "tv", "c:x"))
        assertTrue("it is on already, and one more takes nothing from anybody", mayChange(on("kitchen", mine = false), "tv", "c:b"))
        assertFalse("nobody knows", mayChange(null, "tv", "c:x"))
    }

    @Test
    fun `it says when`() {
        assertEquals("Harbor Derby starts in 5 minutes", says("Harbor Derby", start, start - 300))
        assertEquals("Harbor Derby starts now", says("Harbor Derby", start, start - 10))
        assertEquals("Harbor Derby has started", says("Harbor Derby", start, start + 90))
    }
}

class AlertSaysTest {
    private val says = tallylamp.core.words.Say(zone = java.time.ZoneId.of("GMT"))
    private val now = java.time.LocalDateTime.parse("2026-12-26T12:00:00").toEpochSecond(java.time.ZoneOffset.UTC)

    @org.junit.Test
    fun `a reminder is promised for the moment it really alerts`() {
        org.junit.Assert.assertEquals("You'll be reminded at 12:55 PM, 5 minutes before The Harbor Game.", alertSays("The Harbor Game", now + 3600, 5, now, says))
        org.junit.Assert.assertEquals("You'll be reminded at 1:00 PM, when The Harbor Game starts.", alertSays("The Harbor Game", now + 3600, 0, now, says))
        org.junit.Assert.assertEquals("The Harbor Game starts in 3 minutes, so you're reminded right away.", alertSays("The Harbor Game", now + 180, 5, now, says))
        org.junit.Assert.assertEquals("The Harbor Game is starting now.", alertSays("The Harbor Game", now, 5, now, says))
    }
}
