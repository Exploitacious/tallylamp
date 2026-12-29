package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.Target

/** Moving around: inside what the player has, and to where only the server can take it. */
class SeekTest {
    private val at = EVENING.toDouble()

    @Test
    fun `going somewhere is an act, and the place is told on arrival`() = evening {
        watchingFilm(start = 100.0)
        tuner.skip(30.0)
        tuner.skip(30.0)
        assertEquals("from where they are going", 160.0, state.place.at, 0.1)
        settle()
        assertEquals("told once", listOf("seek"), house.beats.map { it.second.act }.filter { it.isNotEmpty() })
        assertEquals(160.0, house.beats.last().second.pos, 0.1)
        tuner.seek(99_999.0)
        assertEquals("not over the end", 6899.5, state.place.at, 0.0)
        tuner.seek(-5.0)
        assertEquals(0.0, state.place.at, 0.0)
    }

    @Test
    fun `a far jump says where it goes for as long as that takes`() = evening {
        watchingFilm(start = 100.0)
        player.arrives = false
        tuner.seek(4980.0)
        player.starve()
        pass(1.seconds)
        assertEquals(4980.0, state.place.at, 0.0)
        assertEquals("Going to 1:23:00", state.waiting)
    }

    @Test
    fun `without an archive the reel is all there is`() = evening {
        watching(1, long = 5.seconds)
        tuner.seek(at - 9000)
        assertEquals("the first moment there is", at - 599, player.seeks.last(), 0.0)
        tuner.seek(at + 9000)
        assertTrue("the newest there is", player.seeks.last() < at + 5)
        assertEquals("the server is not asked", 1, house.calls.size)
    }

    @Test
    fun `a moment that is not in the list is the server's to find, once the pressing stops`() = evening {
        watching(1, long = 5.seconds, catchup = 3)
        player.listed = at - 600..at + 100
        repeat(3) {
            tuner.skip(-900.0)
            pass(200)
        }
        assertEquals("where they are going is shown", at - 2700, state.place.going!!, 10.0)
        assertTrue("and what is on goes on", player.playing)
        assertEquals(1, house.calls.size)
        pass(250)
        val seek = house.last
        assertEquals("s1", seek.session)
        assertEquals(at - 2700, seek.seek!!.start.toDouble(), 10.0)
        assertEquals("seek", seek.seek.last!!.act)
        assertEquals(Phase.TUNING, state.phase)
        gives(live(channel(1), start = 2705.0, ends = EVENING))
        assertEquals("the moment, and not the start of the list", at + 5 - 2705, player.opened.last().start!!, 1.0)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals("the same channel", null, state.previous)
    }

    @Test
    fun `a moment nobody has leaves what was on`() = evening {
        watching(1, long = 5.seconds, catchup = 3)
        player.listed = at - 600..at + 100
        tuner.seek(at - 9000)
        pass(450)
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(404, "part_gone", "That part isn't here any more.")))
        settle()
        assertEquals("That part isn't here any more.", state.said!!.say)
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.place.going)
        assertEquals("s1", state.session!!.id)
    }

    @Test
    fun `the past needs the line too, and somebody may have it`() = evening {
        watching(1, long = 5.seconds, catchup = 3)
        player.listed = at - 600..at + 100
        tuner.seek(at - 9000)
        pass(450)
        house.last.answer.complete(PlayAnswer.Asked(sheet(ConflictOption("switch", "Switch now"))))
        settle()
        tuner.choose("switch")
        settle()
        assertEquals(Target("c:us:1", start = EVENING - 9000), house.last.request.target)
    }

    @Test
    fun `a film whose list is still being written holds the picture and gets there`() = evening {
        watchingFilm(start = 10.0)
        player.listed = 0.0..60.0
        tuner.seek(900.0)
        settle()
        assertEquals(Phase.WAITING, state.phase)
        assertEquals("Jumping there as soon as it has loaded", state.waiting)
        assertEquals(900.0, state.place.going!!, 0.0)
        assertEquals("told at once, for nobody knows whether they see it", listOf("seek", 900.0), house.beats.last().second.let { listOf(it.act, it.pos) })
        pass(5.seconds)
        assertEquals(listOf("buffering", 900.0), house.beats.last().second.let { listOf(it.state, it.pos) })
        player.listed = 0.0..6900.0
        player.reports.tryEmit(PlayerReport.Grew(player.media))
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(900.0, player.seeks.last(), 0.0)
        assertTrue(player.playing)
    }

    @Test
    fun `from the start of the program, a short way or a long one`() = evening {
        watching(1, long = 5.seconds)
        // The reel goes back ten minutes, and the program half an hour.
        tuner.startOver()
        settle()
        assertEquals(Target("c:us:1", start = EVENING - 1800, stop = EVENING + 1800), house.last.request.target)
        gives(live(channel(1), start = 1805.0, windowStart = EVENING - 1800, ends = EVENING + 1800))
        pass(10.seconds)
        val before = house.calls.size
        tuner.startOver()
        settle()
        assertEquals("it is here already", before, house.calls.size)
        assertEquals(state.place.live!!.programs[1].s.toDouble(), player.seeks.last(), 0.0)
        tuner.toLive()
        settle()
        assertEquals(Target("c:us:1"), house.last.request.target)
    }

    @Test
    fun `a film from the start is only a way back`() = evening {
        watchingFilm(start = 3000.0)
        tuner.startOver()
        settle()
        assertEquals(listOf(0.0), player.seeks)
        assertEquals("seek", house.beats.last().second.act)
    }

    @Test
    fun `a program from the past is a target of its own`() = evening {
        tuner.play(Target("c:us:1", start = EVENING - 5400, stop = EVENING - 1800), channel(1))
        settle()
        gives(live(channel(1), start = 5400.0, windowStart = EVENING - 5400, ends = EVENING - 1800))
        assertEquals(at - 5400, player.opened.last().start!!, 1.0)
        pass(60.seconds)
        player.breaks(Broken.NETWORK)
        pass(2.seconds)
        assertEquals("it comes back at its moment, and with its end", Target("c:us:1", start = EVENING - 5400 + 60, stop = EVENING - 1800), house.last.request.target)
    }

    @Test
    fun `paused for longer than the reel is long, it goes on at the first moment there is`() = evening {
        val s = watching(1, long = 5.seconds)
        tuner.pause()
        settle()
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = s.live!!.copy(windowStart = now() - 600, edge = now()))) }
        pass(20.minutes)
        assertEquals(Phase.PAUSED, state.phase)
        tuner.resume()
        settle()
        assertEquals(now() - 598.0, player.seeks.last(), 3.0)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `pausing before there is a picture waits with the first one`() = evening {
        tuner.play(channel(1))
        settle()
        tuner.toggle()
        gives(live(channel(1)))
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals(false, player.opened.last().play)
        tuner.toggle()
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `behind the reel the player is sent to its first moment`() = evening {
        watching(1, long = 5.seconds)
        player.breaks(Broken.LEFT_BEHIND)
        settle()
        assertEquals(at - 598, player.seeks.last(), 0.0)
        assertEquals(1, house.calls.size)
        assertEquals("nobody did that", "", house.beats.last().second.act)
    }

    @Test
    fun `back to now is an act and stays live`() = evening {
        watching(1, long = 5.seconds)
        tuner.seek(at - 300)
        settle()
        assertTrue(!state.place.atEdge)
        tuner.toLive()
        settle()
        assertTrue(state.place.atEdge)
        assertEquals("seek", house.beats.last().second.act)
    }

    @Test
    fun `ten seconds back there is something newer to go to, and at now there is not`() = evening {
        watching(1, long = 5.seconds)
        assertTrue(state.place.newest)
        tuner.skip(-10.0)
        settle()
        assertTrue("it says so with the first press", !state.place.newest)
        tuner.toLive()
        settle()
        assertTrue(state.place.newest)
        tuner.pause()
        pass(8000)
        assertTrue("a picture that stands falls behind", !state.place.newest)
    }

    // ---- a trip that another press took back ----

    /** Two hours back, which only the server can do, and something else before it was asked. */
    private fun Evening.backAndAway(answer: PlayAnswer) {
        watching(1, long = 5.seconds, catchup = 3)
        player.listed = at - 600..at + 1000
        tuner.skip(-7200.0)
        pass(100)
        assertEquals(at - 7207, state.place.going!!, 2.0)
        tuner.play(channel(2))
        settle()
        house.last.answer.complete(answer)
        settle()
        tuner.dismiss()
        pass(60.seconds)
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.place.going)
        val told = house.beats.last().second
        assertEquals("the bar stands where the picture is", player.place()!!.at, state.place.at, 1.1)
        assertEquals("and so does what the house hears", player.place()!!.at, told.pos, 5.1)
        assertEquals("nothing goes there after all", 2, house.calls.size)
    }

    @Test
    fun `a trip that a refused channel took back is over`() = evening { backAndAway(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "That program is for grown-ups."))) }

    @Test
    fun `a trip that a closed sheet took back is over`() = evening { backAndAway(PlayAnswer.Asked(sheet(ConflictOption("switch", "Switch now")))) }

    @Test
    fun `pressed again while the server is still looking, the last moment counts`() = evening {
        watching(1, long = 5.seconds, catchup = 3)
        player.listed = at - 600..at + 100
        tuner.skip(-3600.0)
        pass(450)
        assertEquals(2, house.calls.size)
        tuner.skip(-3600.0)
        pass(450)
        assertTrue(house.calls[1].takenBack)
        assertEquals(at - 7200, house.last.seek!!.start.toDouble(), 10.0)
    }

    @Test
    fun `going somewhere in what was paused for so long that the server let it go`() {
        val past = Target("c:us:1", start = EVENING - 5400, stop = EVENING - 1800)
        for (live in listOf(false, true)) evening {
            if (live) {
                tuner.play(past, channel(1))
                settle()
                gives(live(channel(1), start = 5400.0, windowStart = EVENING - 5400, ends = EVENING - 1800))
            } else {
                watchingFilm(start = 500.0)
            }
            tuner.pause()
            settle()
            house.beating = { _, _ -> Good(BeatReply(ok = false)) }
            pass(60.seconds)
            assertEquals(1, house.calls.size)
            val from = state.place.at
            repeat(2) {
                tuner.skip(30.0)
                settle()
            }
            val t = house.last.request.target
            assertEquals("both presses count", from + 60, t.at ?: t.start.toDouble(), 1.0)
            assertTrue(house.calls[1].takenBack)
            if (!live) assertEquals("told, although no session is there to tell it", listOf("seek", from + 60), house.ended.last().second!!.let { listOf(it.act, it.pos) })
            gives(if (live) live(channel(1), start = 5400.0, windowStart = EVENING - 5400, ends = EVENING - 1800) else movie(start = from + 60))
            assertEquals("it was paused", Phase.PAUSED, state.phase)
            assertEquals(from + 60, state.place.at, 1.0)
        }
    }
}
