package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.PromptOption
import tallylamp.core.wire.Target

/** Several people and one TV: what the box remembers of one is not for the next, and no place goes from one to the other. */
class PersonTest {
    private fun sam(memory: MemoryOfNothing = MemoryOfNothing(), test: suspend Evening.() -> Unit) = evening(memory, "sam", test)

    /** Somebody picks a person, and the house says yes after [thinks]. */
    private fun Evening.picks(who: String?, thinks: Int = 100) {
        scope.backgroundScope.launch {
            tuner.change {
                delay(thinks.toLong())
                house.log += "chosen $who"
                who
            }
        }
        settle()
    }

    @Test
    fun `the channels of one are not shown to the next, and are there again when they are back`() = sam {
        watching(1, long = 40.seconds)
        watching(2, long = 40.seconds)
        picks("mila")
        pass(1.seconds)
        assertEquals(Phase.IDLE, state.phase)
        assertNull("no key leads there", state.previous)
        assertEquals(emptyList<Any>(), state.recents)
        tuner.previousChannel()
        tuner.zap(1)
        settle()
        assertEquals("and no arrow", 2, house.calls.size)
        tuner.openLast()
        settle()
        assertEquals("nor does the app come up on it", 2, house.calls.size)
        watching(4, long = 40.seconds)
        tuner.zap(1)
        settle()
        assertEquals("the arrows do not go through the other one's list", "c:us:4", asked.last())
        picks("sam")
        pass(1.seconds)
        assertEquals(channel(1), state.previous)
        assertEquals(listOf(channel(2), channel(1)), state.recents)
        tuner.openLast()
        settle()
        assertEquals("c:us:2", asked.last())
    }

    @Test
    fun `the next start of the app is that of whoever is there`() {
        val memory = MemoryOfNothing()
        sam(memory) { watching(3, long = 40.seconds) }
        evening(memory, "mila") {
            tuner.openLast()
            settle()
            assertEquals(0, house.calls.size)
            assertEquals(emptyList<Any>(), state.recents)
        }
        sam(memory) {
            tuner.openLast()
            settle()
            assertEquals("c:us:3", asked.last())
        }
    }

    @Test
    fun `nothing that was on the screen stays for the next`() = sam {
        watching(1, long = 40.seconds)
        tell(HouseEvent.Asks(Prompt("p1", "Still there?", options = listOf(PromptOption("keep", "Keep it")), deadline = now() + 60, default = "keep")))
        tuner.play(channel(2))
        settle()
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption("switch", "Switch now"))))
        settle()
        tuner.digit(4)
        assertEquals(Phase.ASKED, state.phase)
        picks("mila")
        pass(1.seconds)
        assertEquals(TunerState(), state)
        assertEquals("and no picture", false, player.closed)
    }

    @Test
    fun `the last word is told while it is still theirs`() = sam {
        watchingFilm(start = 1200.0)
        pass(3.seconds)
        house.log.clear()
        picks("mila")
        pass(1.seconds)
        assertEquals(listOf("beat s1", "chosen mila"), house.log)
        assertEquals(1203.0, house.beats.last().second.pos, 0.1)
        assertEquals("nothing is told about it as Mila's", emptyList<Any>(), house.ended)
        pass(60.seconds)
        assertEquals(listOf("beat s1", "chosen mila"), house.log)
    }

    @Test
    fun `what nobody heard waits until they are back`() = sam {
        watchingFilm(start = 1200.0)
        house.beating = { _, _ -> nobody }
        house.ending = { _, _ -> nobody }
        pass(100.seconds)
        tuner.pause()
        settle()
        house.log.clear()
        picks("mila")
        pass(20.seconds)
        house.beating = { _, _ -> Good(tallylamp.core.wire.BeatReply(ok = true)) }
        house.ending = { _, _ -> Good(Unit) }
        val before = house.log.size
        watching(2, long = 60.seconds)
        tell(HouseEvent.Greeting(tallylamp.core.wire.Hello("test", now()), again = true))
        pass(5.minutes)
        assertTrue("${house.log}", house.log.drop(before).none { "s1" in it })
        house.ended.clear()
        picks("sam")
        pass(1.seconds)
        val (id, word) = house.ended.single()
        assertEquals(listOf("s1", "pause"), listOf(id, word!!.act))
        assertEquals(1300.0, word.pos, 0.5)
        assertEquals("since they went", 379.0, word.late, 3.0)
    }

    @Test
    fun `while it is not sure who is there nothing is told, and after a wrong PIN all goes on`() = sam {
        watchingFilm(start = 100.0)
        picks(null, thinks = 20_000)
        pass(1.seconds)
        house.log.clear()
        tuner.pause()
        pass(18.seconds)
        assertEquals(emptyList<Any>(), house.log)
        pass(2.seconds)
        assertEquals(Phase.PAUSED, state.phase)
        pass(5.seconds)
        assertEquals("the pause is told, with when it was", "pause", house.beats[house.beats.size - 2].second.act)
        assertEquals("s1", state.session!!.id)
        tuner.resume()
        settle()
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `whoever leaves the picker while the house is thinking does not leave it open who is there`() = sam {
        watchingFilm(start = 100.0)
        val picking = scope.backgroundScope.launch {
            tuner.change {
                delay(5000)
                "mila"
            }
        }
        pass(1.seconds)
        picking.cancel()
        pass(10.seconds)
        assertEquals(TunerState(), state)
        house.log.clear()
        pass(60.seconds)
        assertEquals(emptyList<Any>(), house.log)
    }

    @Test
    fun `a house that comes back while somebody is chosen hears nothing that could be taken for theirs`() = sam {
        watchingFilm(start = 1200.0)
        house.ending = { _, _ -> nobody }
        pass(60.seconds)
        tuner.appHidden()
        settle()
        tuner.appShown()
        house.last.answer.complete(PlayAnswer.Not(nobody))
        picks("mila", thinks = 20_000)
        pass(4.seconds)
        house.ending = { _, _ -> Good(Unit) }
        house.log.clear()
        tell(HouseEvent.Greeting(tallylamp.core.wire.Hello("test", now()), again = true))
        tuner.networkBack()
        pass(14.seconds)
        assertEquals(emptyList<Any>(), house.log)
        pass(60.seconds)
        assertEquals("nor afterwards", listOf("chosen mila"), house.log)
        assertEquals(1, memory.people["sam"]!!.unheard.size)
    }

    @Test
    fun `a beat that is held up does not arrive as somebody else's`() = sam {
        watchingFilm(start = 100.0)
        house.beating = { _, _ -> try { awaitCancellation() } finally { house.log += "taken back" } }
        house.log.clear()
        tuner.pause()
        settle()
        picks("mila")
        pass(10.seconds)
        assertEquals(listOf("beat s1", "taken back", "chosen mila"), house.log)
        assertEquals(1, memory.people["sam"]!!.unheard.size)
        assertFalse("mila" in memory.people && memory.people["mila"]!!.unheard.isNotEmpty())
    }

    @Test
    fun `somebody else is picked while a film waits for a word`() = sam {
        watchingFilm(start = 100.0)
        pass(60.seconds)
        tuner.appHidden()
        pass(5.minutes)
        picks("mila")
        pass(1.seconds)
        assertNull(state.left)
        picks("sam")
        pass(1.seconds)
        tuner.appShown()
        settle()
        assertEquals("it comes back", 2, house.calls.size)
        assertEquals(Target("m:the-lantern-1978"), house.last.request.target)
    }
}
