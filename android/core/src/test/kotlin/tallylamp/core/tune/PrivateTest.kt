package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Session
import tallylamp.core.wire.Stopped

/** Watching privately: the house writes nothing of it, and neither does the box. What it wrote before stays as it was, and is what holds afterwards. */
class PrivateTest {
    private fun Evening.privately(on: Boolean) {
        tuner.settings = tuner.settings.copy(private = on)
        settle()
    }

    private fun Session.quietly() = copy(private = true)

    /** Everything the box has in its file, as text: a name in it is a name too many, wherever it stands. */
    private val Evening.written get() = memory.now.toString()

    @Test
    fun `nothing of a private evening is written on the box`() = evening {
        watching(1, long = 1.minutes)
        privately(true)
        tuner.play(channel(2))
        settle()
        assertTrue("the house is told", house.last.request.private)
        assertFalse("not even while it is on its way: $written", "Channel 2" in written)
        gives(live(channel(2)).quietly())
        pass(2.minutes)
        assertTrue(state.private)
        assertEquals("the channel before is one press away as always", "c:us:1", state.previous?.key)
        tuner.play(film())
        settle()
        gives(movie().quietly())
        pass(1.minutes)
        tuner.pause()
        house.beating = { _, _ -> nobody }
        house.ending = { _, _ -> nobody }
        pass(30.seconds)
        assertFalse("nor its place while the house does not answer: $written", "lantern" in written)
        tuner.appHidden()
        settle()
        assertFalse(written, "Channel 2" in written || "Lantern" in written)
        assertEquals("the app would come up on what was on before", "c:us:1", memory.now!!.last?.key)
        assertTrue("a place that the house does not keep is not kept for it either", memory.now!!.unheard.isEmpty())
    }

    /** What the box's own home screen is made from, where somebody has no favorites. */
    @Test
    fun `the recent channels that others may see have none of the private ones, also while somebody watches`() = evening {
        watching(1, long = 1.minutes)
        assertEquals(listOf("c:us:1"), tuner.openRecents.map { it.key })
        privately(true)
        tuner.play(channel(2))
        settle()
        gives(live(channel(2)).quietly())
        pass(2.minutes)
        assertTrue("on this TV it is one press back", state.recents.any { it.key == "c:us:2" })
        assertEquals(listOf("c:us:1"), tuner.openRecents.map { it.key })
        privately(false)
        assertEquals("and not once it is turned off, while the same is on", listOf("c:us:1"), tuner.openRecents.map { it.key })
        tuner.play(channel(3))
        settle()
        gives(live(channel(3)))
        pass(2.minutes)
        assertEquals(listOf("c:us:3", "c:us:1"), tuner.openRecents.map { it.key })
    }

    @Test
    fun `afterwards nothing on this TV knows of it`() = evening {
        watching(1, long = 5.seconds) // too short to be one of the recent ones, and the way back leads there all the same
        privately(true)
        tuner.play(channel(2))
        settle()
        gives(live(channel(2)).quietly())
        pass(1.minutes)
        privately(false)
        assertTrue("what is on stays what it was", state.private)
        assertFalse(written, "Channel 2" in written)
        tuner.play(channel(3))
        settle()
        assertFalse("the next one is as open as any", house.last.request.private)
        gives(live(channel(3)))
        assertFalse(state.private)
        assertEquals("the way back leads past it", "c:us:1", state.previous?.key)
        assertFalse(state.recents.any { it.key == "c:us:2" })
        assertEquals("c:us:3", memory.now!!.last?.key)
        assertFalse(written, "Channel 2" in written)
    }

    @Test
    fun `turned on it counts for what is on, and a reconnect after it was turned off does not give it away`() = evening {
        watching(1, long = 1.minutes)
        privately(true)
        assertTrue(state.private)
        privately(false)
        player.breaks(Broken.NOT_READY)
        settle()
        assertTrue("opened anew by itself", house.last.request.again)
        assertTrue("it is the same as before", house.last.request.private)
        house.last.answer.complete(PlayAnswer.Not(tallylamp.core.house.Failed.Refused(500, "internal", "Something went wrong here.")))
        settle()
        tuner.resume()
        settle()
        assertTrue("tried again by hand it is still that", house.last.request.private)
    }

    @Test
    fun `back within a few minutes it goes on, and after the switch was turned off it does not`() = evening {
        watching(1, long = 1.minutes)
        privately(true)
        tuner.play(channel(2))
        settle()
        gives(live(channel(2)).quietly())
        tuner.appHidden()
        pass(1.minutes)
        tuner.appShown()
        settle()
        assertEquals("c:us:2", house.last.request.target.key)
        gives(live(channel(2)).quietly())
        tuner.appHidden()
        privately(false)
        tuner.openLast()
        settle()
        assertEquals("the last one that anybody may know of", "c:us:1", house.last.request.target.key)
    }

    @Test
    fun `the last word about a private movie is said once and forgotten`() = evening {
        privately(true)
        tuner.play(film())
        settle()
        val s = gives(movie().quietly())
        pass(1.minutes)
        house.ending = { _, _ -> nobody }
        tuner.stop()
        settle()
        assertEquals(s.id, house.ended.last().first)
        val said = house.ended.size
        pass(5.minutes)
        assertEquals("nobody insists on a place that is not kept", said, house.ended.size)
        assertNull(memory.now?.left)
    }

    private fun Evening.dropped(s: Session) = tell(HouseEvent.Ended(Stopped(session = s.id, title = "The provider stopped sending", saved = false, resume = state.card, options = emptyList(), lost = true)))

    @Test
    fun `a private channel that fails is not written down, whenever the switch is turned off`() {
        for (before in listOf(true, false)) evening {
            watching(1, long = 1.minutes)
            privately(true)
            tuner.play(channel(2))
            settle()
            val s = gives(live(channel(2)).quietly())
            pass(10.seconds)
            if (before) privately(false)
            dropped(s)
            pass(6.seconds)
            assertEquals(Phase.FAILED, state.phase)
            if (!before) privately(false)
            pass(6.seconds)
            assertFalse("the switch went off ${if (before) "before" else "after"} it: $written", "Channel 2" in written)
            tuner.appHidden()
            settle()
            assertFalse("and left with it: $written", "Channel 2" in written)
            assertEquals("c:us:1", memory.now!!.last?.key)
        }
    }

    @Test
    fun `a question about something private is not written down either`() = evening {
        watching(1, long = 1.minutes)
        privately(true)
        tuner.stop()
        settle()
        tuner.play(film())
        settle()
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption(id = "take", label = "Take it"), ConflictOption(id = "later", label = "Later"))))
        settle()
        privately(false)
        pass(10.seconds)
        assertFalse(written, "antern" in written)
        tuner.choose("take")
        settle()
        assertTrue("and what comes of it is as private as it was asked for", house.last.request.private)
        assertFalse(written, "antern" in written)
    }

    @Test
    fun `nor is what waits for a PIN`() = evening {
        watching(1, long = 1.minutes)
        privately(true)
        tuner.play(channel(3))
        settle()
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, Failed.LOCKED, "This is locked. A grown-up's PIN opens it.", key = "c:us:3")))
        settle()
        privately(false)
        pass(6.seconds)
        assertFalse(written, "Channel 3" in written)
        tuner.dismiss()
        pass(6.seconds)
        assertFalse(written, "Channel 3" in written)
    }
}
