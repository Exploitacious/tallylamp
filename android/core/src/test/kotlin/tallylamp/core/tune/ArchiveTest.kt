package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Target

/** A program that is still on, from the provider's archive. That has a moment a minute or two after it was on air, and says nothing about what is on now. */
class ArchiveTest {
    private val at = EVENING.toDouble()

    /** From its beginning, half an hour ago. [here]: so many seconds of it have come in, and [every] beat brings as many more. */
    private suspend fun Evening.startedOver(ago: Int = 1800, here: Int = 8, every: Int = 0) {
        watching(1, long = 5.seconds, catchup = 3)
        val from = EVENING + 5 - ago
        var edge = from + here
        tuner.play(Target("c:us:1", start = from, stop = EVENING + 1800))
        settle()
        house.beating = { _, _ ->
            edge = minOf(edge + every, now() - 45)
            Good(BeatReply(ok = true, live = live(channel(1), windowStart = from, catchup = 3, here = edge).live))
        }
        gives(live(channel(1), start = here.toDouble(), windowStart = from, catchup = 3, here = edge))
        assertEquals(from.toDouble(), state.place.at, 1.0)
    }

    @Test
    fun `half an hour ago is not live, however little has come in`() = evening {
        startedOver()
        assertFalse("called live", state.place.newest)
        assertFalse(state.place.atEdge)
        assertEquals("counted from now", 1800.0, state.place.behind, 2.0)
        pass(20.seconds)
        assertEquals("and it stays that much, whatever has come in by then", 1800.0, state.place.behind, 2.0)
        assertFalse(state.place.newest)
    }

    @Test
    fun `the way to live leads to live`() = evening {
        startedOver(every = 60)
        pass(20.seconds)
        tuner.toLive()
        settle()
        assertEquals("the channel itself", Target("c:us:1"), house.last.request.target)
        gives(live(channel(1), catchup = 3))
        assertTrue(state.place.newest)
        assertEquals(0.0, state.place.behind, 13.0)
    }

    @Test
    fun `what comes after the app was away is that moment and not now`() = evening {
        startedOver(every = 60)
        pass(20.seconds)
        tuner.appHidden()
        pass(1.minutes)
        tuner.appShown()
        settle()
        assertEquals(at + 5 - 1800 + 20, house.last.request.target.start.toDouble(), 2.0)
    }

    @Test
    fun `where the archive ends it goes on live, before the picture stands`() = evening {
        startedOver(ago = 100, here = 55)
        player.ahead = 0.5
        pass(45.seconds)
        assertEquals("there are ten seconds left", 2, house.calls.size)
        pass(6.seconds)
        assertEquals("with a few seconds left it asks for the channel", Target("c:us:1"), house.last.request.target)
        assertTrue("nobody pressed anything", house.last.request.again)
        assertTrue("and what is here plays on", player.playing)
        assertTrue(state.said!!.say, "archive" in state.said!!.say)
        gives(live(channel(1), catchup = 3))
        assertEquals(Phase.PLAYING, state.phase)
        assertTrue(state.place.newest)
    }

    @Test
    fun `what has only begun to come in is not at its end`() = evening {
        player.ahead = 0.5
        startedOver(ago = 100, here = 3, every = 30)
        pass(4.seconds)
        assertEquals("three seconds were here, and the rest is on its way", 2, house.calls.size)
        player.starve()
        settle()
        pass(1.seconds)
        assertEquals("also when it has to be waited for", 2, house.calls.size)
        player.stuck = false
        player.play()
        pass(20.seconds)
        assertEquals(2, house.calls.size)
        assertFalse(state.place.newest)
    }

    @Test
    fun `it goes on live also when the picture stands already`() = evening {
        startedOver(ago = 100, here = 55)
        pass(50.seconds)
        player.starve()
        settle()
        assertEquals(Target("c:us:1"), house.last.request.target)
    }

    @Test
    fun `half an hour behind, what is late is waited for`() = evening {
        startedOver(here = 8)
        player.ahead = 0.5
        pass(8.seconds)
        player.starve()
        pass(5.seconds)
        assertEquals("nothing else is asked for", 2, house.calls.size)
        assertEquals(Phase.WAITING, state.phase)
        assertEquals("The archive is still sending this part.", state.waiting)
    }

    @Test
    fun `an archive that ends early leads on to live`() = evening {
        startedOver(here = 8)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        assertEquals(Target("c:us:1"), house.last.request.target)
    }

    @Test
    fun `it tries that once, and what somebody else has stays theirs`() = evening {
        startedOver(ago = 100, here = 55)
        player.ahead = 0.5
        pass(52.seconds)
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption("switch", "Switch now"))))
        settle()
        assertNotNull(state.question)
        val asked = house.calls.size
        tuner.dismiss()
        player.starve()
        pass(10.seconds)
        assertEquals("nobody is asked the same again and again", asked, house.calls.size)
    }

    @Test
    fun `forward from the end of the archive is live`() = evening {
        startedOver(ago = 100, here = 55)
        player.listed = at - 95..at - 40
        pass(30.seconds)
        tuner.skip(30.0)
        settle()
        assertEquals("live, and not a moment nobody has", Target("c:us:1"), house.last.request.target)
    }

    @Test
    fun `back in the first seconds of a channel ends where the reel begins`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1), windowStart = EVENING - 8, catchup = 3))
        player.listed = at - 8..at + 1000
        pass(4.seconds)
        repeat(4) {
            tuner.skip(-10.0)
            pass(300)
        }
        assertEquals("40 s ago is in no archive yet", at - 7, player.seeks.last(), 0.1)
        assertTrue("which is said", state.place.short)
        pass(3.seconds)
        assertEquals("and nobody was asked", 1, house.calls.size)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `whoever goes on pressing comes into the archive`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1), windowStart = EVENING - 8, catchup = 3))
        player.listed = at - 8..at + 1000
        repeat(15) {
            tuner.skip(-10.0)
            pass(200)
        }
        pass(1.seconds)
        assertEquals("the place all those presses lead to", at - 150 - 12, house.last.seek!!.start.toDouble(), 6.0)
        assertFalse(state.place.short)
    }
}
