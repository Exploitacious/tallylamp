package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Onward
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target

/** On through the archive: what follows a stretch of the past is there when that is over. */
class OnwardTest {
    private val from = EVENING - 7200
    private val to = from + 1800
    private val next = Target("c:us:1", start = to, stop = to + 1800)

    /** Something from two hours ago, half an hour long, with [left] seconds of it left. */
    private fun Evening.past(left: Int = 60, live: Boolean = false): Session {
        tuner.play(Target("c:us:1", start = from, stop = to), channel(1))
        settle()
        val s = live(channel(1), windowStart = from, ends = to, here = to).let { s ->
            s.copy(start = left.toDouble(), live = s.live!!.copy(now = 0, after = if (live) Onward(Target("c:us:1"), now(), live = true) else Onward(next, to)))
        }
        gives(s)
        house.beating = { id, _ -> Good(BeatReply(ok = true, live = if (id == s.id) s.live else null)) }
        assertEquals((to - left).toDouble(), state.place.at, 1.0)
        return s
    }

    private fun Evening.stretch() = live(channel(1), windowStart = to, ends = to + 1800, here = to + 60).let { it.copy(start = 60.0, live = it.live!!.copy(now = 0)) }

    @Test
    fun `it is opened beside this one a little before, and taken at the end`() = evening {
        val s = past()
        assertEquals("not a minute before", 1, house.calls.size)
        pass(42.seconds)
        assertEquals("beside, so that this one plays on", next to s.id, house.last.request.let { it.target to it.beside })
        assertTrue("nobody has pressed anything", house.last.request.again && house.last.request.replace.isEmpty())
        val ready = stretch()
        house.last.answer.complete(PlayAnswer.Playing(ready))
        settle()
        assertEquals("what is on is on until it is over", s.id, state.session?.id)
        assertEquals(1, player.opened.size)
        pass(12.seconds)
        assertTrue("it is held meanwhile", house.beats.any { it.first == ready.id && it.second.state == "buffering" })
        pass(7.seconds)
        assertEquals("and there it is, without a word and without a wait", ready.id, state.session?.id)
        assertEquals("from the very border", to.toDouble(), player.opened.last().start!!, 1.0)
        assertEquals("the old one is told that it is over", s.id, house.ended.last().first)
        assertEquals("nothing else was asked", 2, house.calls.size)
        player.show()
        settle()
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `what comes next is live`() = evening {
        past(left = 15, live = true)
        pass(1.seconds)
        assertEquals(Target("c:us:1"), house.last.request.target)
        val ready = live(channel(1))
        house.last.answer.complete(PlayAnswer.Playing(ready))
        settle()
        pass(16.seconds)
        assertEquals(ready.id, state.session?.id)
        player.show()
        settle()
        assertTrue(state.place.newest)
    }

    @Test
    fun `whoever stands still or goes back does not want it any more`() = evening {
        past(left = 15)
        pass(1.seconds)
        val first = stretch()
        house.last.answer.complete(PlayAnswer.Playing(first))
        settle()
        tuner.pause()
        pass(1.seconds)
        assertEquals("nothing comes in for somebody who stands still", first.id, house.ended.last().first)
        tuner.resume()
        pass(1.seconds)
        assertEquals("it is asked for again as it goes on", 3, house.calls.size)
        tuner.seek(from + 60.0)
        pass(1.seconds)
        val late = stretch()
        house.last.answer.complete(PlayAnswer.Playing(late))
        settle()
        assertEquals("an answer that nobody waits for is ended", late.id, house.ended.last().first)
    }

    @Test
    fun `where it could not be opened ahead it is asked for at the end`() = evening {
        val s = past(left = 15)
        pass(1.seconds)
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(422, "needs_line", "Only one thing can come in at a time, and this isn't in the house yet.")))
        settle()
        assertEquals("nobody has to read that", null, state.said)
        pass(13.seconds)
        assertEquals("nor is it asked again and again", 2, house.calls.size)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        assertEquals(Phase.ENDED, state.phase)
        tuner.onward()
        settle()
        assertEquals(next to s.id, house.last.request.let { it.target to it.replace })
        assertTrue(house.last.request.beside.isEmpty())
    }

    @Test
    fun `at the end of a night's program nothing follows for somebody who sleeps`() = evening {
        past(left = 15)
        tuner.goesOn = false
        pass(14.seconds)
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `a stretch that is let go of while it waits is asked for anew`() = evening {
        val s = past(left = 18)
        pass(1.seconds)
        val ready = stretch()
        house.last.answer.complete(PlayAnswer.Playing(ready))
        settle()
        house.beating = { id, _ -> Good(BeatReply(ok = id == s.id, live = if (id == s.id) s.live else null)) }
        pass(16.seconds)
        assertEquals(s.id, state.session?.id)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        tuner.onward()
        settle()
        assertEquals(3, house.calls.size)
        assertFalse(house.last.request.replace.isEmpty())
    }

    @Test
    fun `some seconds back over the border lead over it`() = evening {
        val s = past()
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = s.live!!.copy(catchup = 2, before = Onward(Target("c:us:1", start = from - 600, stop = from), from)))) }
        pass(6.seconds)
        player.listed = from.toDouble()..to.toDouble()
        tuner.seek(from + 8.0)
        pass(1.seconds)
        tuner.skip(-10.0)
        pass(1.seconds)
        assertEquals("the house gives this very stretch again for a moment two seconds before it", from - 12, house.last.seek!!.start)
        gives(live(channel(1), start = 12.0, windowStart = from - 12, ends = from, here = from, catchup = 2).let { it.copy(live = it.live!!.copy(now = 0)) })
        tuner.seek(from - 300.0)
        pass(1.seconds)
        assertEquals("any other moment is that moment", from - 300, house.last.seek!!.start)
    }

    @Test
    fun `without a word about what follows it goes on as before`() = evening {
        tuner.play(Target("c:us:1", start = from, stop = to), channel(1))
        settle()
        gives(live(channel(1), start = 5.0, windowStart = from, ends = to, here = to).let { it.copy(live = it.live!!.copy(now = 0)) })
        pass(1.minutes)
        player.reports.tryEmit(PlayerReport.Finished(player.media))
        settle()
        tuner.onward()
        settle()
        assertEquals("to what is on now", Target("c:us:1"), house.last.request.target)
    }
}
