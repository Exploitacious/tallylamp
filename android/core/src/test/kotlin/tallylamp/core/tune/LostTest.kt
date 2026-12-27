package tallylamp.core.tune

import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.FilmStatus
import tallylamp.core.wire.Hello
import tallylamp.core.wire.Line
import tallylamp.core.wire.Stopped

/** The network goes and comes back, the server starts anew, the provider is slow: it is said, and what was on comes back by itself. */
class LostTest {
    private val away = PlayAnswer.Not(nobody)

    @Test
    fun `a house that does not answer is asked again, less and less often, and says so`() = evening {
        house.plays = { away }
        tuner.play(channel(1))
        settle()
        assertEquals(Phase.LOST, state.phase)
        assertEquals("Can't reach your server. Trying again.", state.waiting)
        assertEquals(channel(1), state.card)
        pass(60.seconds)
        assertTrue("${house.calls.size}", house.calls.size in 7..9)
        pass(60.seconds)
        assertTrue("every 15 s or so: ${house.calls.size}", house.calls.size in 11..14)
        house.plays = { null }
        pass(20.seconds)
        val r = house.last.request
        assertTrue(r.again)
        assertEquals("since the press", clock.now / 1000.0, r.ago, 20.0)
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.waiting)
        assertFalse(state.away)
    }

    @Test
    fun `a broken network brings a channel back live, however long that took`() = evening {
        watching(1, long = 60.seconds)
        house.plays = { away }
        house.beating = { _, _ -> nobody }
        player.starve()
        pass(20.seconds)
        player.breaks(Broken.NETWORK)
        settle()
        assertEquals("the last picture does not stand there without a word", Phase.LOST, state.phase)
        pass(5.minutes)
        house.plays = { null }
        pass(16.seconds)
        val target = house.last.request.target
        assertEquals("c:us:1", target.key)
        assertEquals("not at the moment where it broke", 0L, target.start)
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `who was watching from before comes back to where they were`() = evening {
        val s = watching(1, long = 60.seconds)
        tuner.seek(EVENING - 300.0)
        settle()
        pass(10.seconds)
        player.breaks(Broken.NETWORK)
        pass(2.seconds)
        assertEquals(EVENING - 290.0, house.last.request.target.start.toDouble(), 1.0)
        assertEquals(s.id, house.last.request.replace)
    }

    @Test
    fun `a film comes back at its second`() = evening {
        watchingFilm(start = 1200.0)
        pass(30.seconds)
        player.breaks(Broken.NETWORK)
        pass(2.seconds)
        assertEquals(1230.0, house.last.request.target.at!!, 0.5)
        assertTrue(house.last.request.again)
        assertEquals("since the press that started it", 31.0, house.last.request.ago, 1.0)
    }

    @Test
    fun `the network is back, and so is the picture, without waiting for the next try`() = evening {
        house.plays = { away }
        watchingNothing()
        pass(100.seconds)
        val before = house.calls.size
        tuner.networkBack()
        settle()
        assertEquals(before + 1, house.calls.size)
        // The event stream may notice it first.
        tell(HouseEvent.Greeting(Hello("test", now()), again = true))
        assertEquals(before + 2, house.calls.size)
    }

    private fun Evening.watchingNothing() {
        tuner.play(channel(1))
        settle()
    }

    @Test
    fun `another press ends the trying`() = evening {
        house.plays = { away }
        watchingNothing()
        house.plays = { null }
        tuner.zap(1)
        settle()
        assertEquals("c:us:2", asked.last())
        assertFalse(house.last.request.again)
        gives(live(channel(2)))
        pass(120.seconds)
        assertEquals("c:us:2", asked.last())
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `stopped, nothing is tried any more`() = evening {
        house.plays = { away }
        watchingNothing()
        tuner.stop()
        val before = house.calls.size
        pass(100.seconds)
        assertEquals(before, house.calls.size)
        assertEquals(Phase.IDLE, state.phase)
    }

    @Test
    fun `a server that is starting is asked when it says`() = evening {
        house.plays = { PlayAnswer.Not(Failed.Refused(503, "restarting", "Tallylamp is restarting.", 7.seconds)) }
        watchingNothing()
        pass(6.seconds)
        assertEquals(1, house.calls.size)
        assertEquals(Phase.LOST, state.phase)
        pass(1.seconds)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a session that the server has forgotten is opened again, once`() = evening {
        watching(1, long = 12.seconds)
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(3.seconds)
        assertEquals(2, house.calls.size)
        assertTrue(house.last.request.again)
        gives(live(channel(1)))
        assertEquals(Phase.PLAYING, state.phase)
        pass(5.seconds)
        assertEquals("twice within a minute is no accident", "gone", state.trouble!!.code)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `media that is over is first asked about, because somebody may have ended it`() = evening {
        watching(1)
        house.beating = { id, _ -> Good(BeatReply(ok = false, stopped = Stopped(id, "Sam turned it off", saved = true))) }
        player.breaks(Broken.GONE)
        settle()
        assertEquals("stopped", state.trouble!!.code)
        assertEquals(1, house.calls.size)
        // Nobody did: it comes back.
        watching(2)
        house.beating = { _, _ -> Good(BeatReply(ok = true)) }
        player.breaks(Broken.GONE)
        settle()
        assertEquals("c:us:2", asked.last())
        assertTrue(house.last.request.again)
        gives(live(channel(2)))
        // And when nobody can say, it is the network.
        house.beating = { _, _ -> nobody }
        player.breaks(Broken.GONE)
        settle()
        assertEquals(Phase.LOST, state.phase)
    }

    @Test
    fun `paused for so long that the server let go, it is asked for when somebody comes back`() = evening {
        watchingFilm(start = 500.0)
        tuner.pause()
        settle()
        house.beating = { _, _ -> Failed.Refused(410, "gone", "This is no longer playing.") }
        pass(60.seconds)
        assertEquals(1, house.calls.size)
        assertEquals(Phase.PAUSED, state.phase)
        tuner.resume()
        settle()
        assertEquals(500.0, house.last.request.target.at!!, 0.1)
        assertFalse(house.last.request.again)
    }

    @Test
    fun `a picture that stands still says why after a moment`() = evening {
        watching(1)
        player.starve()
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        pass(700)
        assertEquals(Phase.WAITING, state.phase)
        assertEquals("Catching up", state.waiting)
        player.play()
        player.reports.tryEmit(PlayerReport.Moves(player.media))
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.waiting)
    }

    @Test
    fun `standing still for half a minute, it is opened again`() = evening {
        watching(1)
        player.starve()
        pass(29.seconds)
        assertEquals(1, house.calls.size)
        pass(3.seconds)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a film that waits for the line waits`() = evening {
        watchingFilm(start = 500.0)
        house.beating = { _, _ -> Good(BeatReply(ok = true, fetch = FilmStatus("movie:1", 1, 2, complete = false, fetching = false, bytesSec = 0, eta = "", waiting = "line"))) }
        player.starve()
        pass(120.seconds)
        assertEquals(1, house.calls.size)
        assertEquals("The rest is waiting for the provider connection.", state.waiting)
    }

    @Test
    fun `beats that nobody hears are no reason to disturb a picture that runs`() = evening {
        watching(1)
        house.beating = { _, _ -> nobody }
        pass(11.seconds)
        assertEquals(Phase.PLAYING, state.phase)
        assertTrue(state.away)
        player.starve()
        pass(1.seconds)
        assertEquals("Can't reach your server. Trying again.", state.waiting)
    }

    @Test
    fun `the player gave up on what was on while something else came to nothing`() = evening {
        watching(1)
        tuner.play(channel(2))
        settle()
        player.breaks(Broken.NETWORK)
        settle()
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "Ask a grown-up to put this on.")))
        settle()
        assertEquals("no picture stands there without a word", Phase.LOST, state.phase)
        pass(2.seconds)
        assertEquals("c:us:1", asked.last())
    }

    // ---- no wait without an end ----

    @Test
    fun `a picture that does not come is asked about, and the provider is blamed only when the house says so`() = evening {
        tuner.play(channel(1))
        settle()
        gives(live(channel(1)), picture = false)
        pass(33.seconds)
        assertEquals(Phase.TUNING, state.phase)
        pass(1.seconds)
        assertEquals("The provider isn't answering.", state.trouble!!.say)
        assertEquals("the line is let go", 1, house.ended.size)

        // The house has the picture: this screen gets more time.
        val s = live(channel(2))
        house.beating = { _, _ -> Good(BeatReply(ok = true, live = s.live)) }
        tuner.play(channel(2))
        settle()
        gives(s, picture = false)
        pass(79.seconds)
        assertEquals("picture", state.tuning!!.stage)
        pass(1.seconds)
        assertEquals("no_picture", state.trouble!!.code)

        // Nobody answers: then it is the network.
        house.beating = { _, _ -> nobody }
        tuner.play(channel(3))
        settle()
        gives(live(channel(3)), picture = false)
        pass(34.seconds)
        assertEquals(Phase.LOST, state.phase)
    }

    @Test
    fun `what this screen cannot decode is asked for in another form, and only then given up`() = evening {
        watchingFilm(start = 100.0)
        pass(5.seconds)
        player.breaks(Broken.PICTURE)
        settle()
        assertTrue(house.last.request.safe)
        assertEquals(105.0, house.last.request.target.at!!, 0.5)
        gives(movie(start = 105.0))
        player.breaks(Broken.PICTURE)
        settle()
        assertEquals("broken", state.trouble!!.code)
        assertEquals(2, house.calls.size)
        // Another copy is a new chance.
        tuner.useSource("movie:2")
        settle()
        assertEquals("there is nothing on to change", 2, house.calls.size)
    }

    // ---- nobody there ----

    @Test
    fun `after a long time without the house, a line that somebody has stays theirs`() = evening {
        watching(1)
        house.plays = { away }
        player.breaks(Broken.NETWORK)
        house.line = nobody
        pass(11.minutes)
        house.line = Good(Line(state = "busy", say = "Kitchen: Otter Lane", card = channel(5)))
        house.plays = { null }
        val before = house.calls.size
        pass(20.seconds)
        assertEquals("nothing is asked for", before, house.calls.size)
        assertEquals(listOf("busy", "Kitchen: Otter Lane"), state.trouble!!.let { listOf(it.code, it.say) })
        tuner.resume()
        settle()
        assertEquals("somebody is there now", "c:us:1", house.last.request.target.key)
        assertFalse(house.last.request.again)
    }

    // ---- somebody does something meanwhile ----

    @Test
    fun `paused while the house cannot be reached, it comes back paused`() = evening {
        watchingFilm(start = 1200.0)
        house.plays = { away }
        player.breaks(Broken.NETWORK)
        settle()
        assertEquals(Phase.LOST, state.phase)
        tuner.pause()
        pass(60.seconds)
        house.plays = { null }
        pass(16.seconds)
        assertEquals("when they paused, and not when it began", 70.0, house.last.request.ago, 10.0)
        gives(movie(start = 1200.0))
        assertEquals("nobody is there to watch it", Phase.PAUSED, state.phase)
        assertFalse(player.playing)
        assertFalse(player.opened.last().play)
    }

    @Test
    fun `the pause between tries grows also when something had been on`() {
        for (before in listOf(5.seconds, 60.seconds)) evening {
            watching(1, long = before)
            house.plays = { away }
            house.beating = { _, _ -> nobody }
            player.breaks(Broken.NETWORK)
            pass(5.minutes)
            assertTrue("on for $before: ${house.calls.size - 1} tries", house.calls.size - 1 in 15..30)
        }
    }

    @Test
    fun `a picture that runs again by itself ends the loss`() = evening {
        watching(1)
        player.starve()
        pass(30.seconds)
        assertEquals(Phase.LOST, state.phase)
        player.play()
        player.stuck = false
        player.reports.tryEmit(PlayerReport.Moves(player.media))
        settle()
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.waiting)
        pass(30.seconds)
        assertEquals("and it is not opened anew", 1, house.calls.size)
    }

    @Test
    fun `play and pause by one key, also while the house cannot be reached`() = evening {
        watchingFilm(start = 1200.0)
        house.plays = { away }
        player.breaks(Broken.NETWORK)
        settle()
        assertFalse(state.paused)
        tuner.toggle()
        assertTrue("and it shows", state.paused)
        assertEquals(Phase.LOST, state.phase)
        val before = house.calls.size
        tuner.toggle()
        settle()
        assertFalse(state.paused)
        assertEquals("somebody wants it to go on, so it is asked for at once", before + 1, house.calls.size)
    }

    @Test
    fun `paused while a try is on its way that comes to nothing`() = evening {
        watchingFilm(start = 1200.0)
        player.breaks(Broken.NETWORK)
        pass(2.seconds)
        assertEquals(2, house.calls.size)
        tuner.pause()
        house.last.answer.complete(away)
        pass(3.seconds)
        assertEquals(3, house.calls.size)
        gives(movie(start = 1200.0))
        assertEquals(Phase.PAUSED, state.phase)
    }

    @Test
    fun `paused while a channel was on its way that is refused, the film does not play to an empty room`() = evening {
        watchingFilm(start = 1200.0)
        tuner.play(channel(2))
        settle()
        tuner.pause()
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "Ask a grown-up to put this on.")))
        settle()
        assertEquals(Phase.PAUSED, state.phase)
        assertEquals(film(), state.card)
        assertEquals("pause", house.beats.last().second.act)
    }

    @Test
    fun `where they go while the house cannot be reached is where it comes back`() = evening {
        watchingFilm(start = 1200.0)
        house.plays = { away }
        house.beating = { _, _ -> nobody }
        player.breaks(Broken.NETWORK)
        settle()
        tuner.skip(600.0)
        tuner.skip(600.0)
        assertEquals("the bar is there already", 2400.0, state.place.at, 0.1)
        house.plays = { null }
        pass(5.seconds)
        assertEquals(2400.0, house.last.request.target.at!!, 0.1)
        gives(movie(start = 2400.0))
        assertEquals(2400.0, player.opened.last().start!!, 0.1)
    }

    @Test
    fun `a film that plays on from memory is opened where it is by then`() = evening {
        watchingFilm(start = 1200.0)
        house.plays = { away }
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(20.seconds)
        assertEquals("a house that starts and stops again is no reason to disturb it", Phase.PLAYING, state.phase)
        house.beating = { _, _ -> nobody }
        pass(2.minutes)
        house.plays = { null }
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(5.seconds)
        val at = house.last.request.target.at!!
        assertEquals(1345.0, at, 0.5)
        pass(8.seconds) // the answer takes its time, and the picture goes on
        val here = player.place()!!.at
        gives(movie(start = at))
        assertEquals("nothing is seen twice", here, player.opened.last().start!!, 0.1)
    }

    @Test
    fun `a page of a proxy is a house that is starting`() = evening {
        watchingFilm(start = 1200.0)
        house.plays = { PlayAnswer.Not(Failed.Garbled(502, "not_json", "Something between here and Tallylamp answered instead of it.")) }
        player.breaks(Broken.NETWORK)
        pass(20.seconds)
        assertEquals(Phase.LOST, state.phase)
        house.plays = { null }
        pass(15.seconds)
        gives(movie(start = 1200.0))
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `what somebody asked for is not taken over by what becomes of the old one`() = evening {
        watching(1, long = 5.seconds)
        house.plays = { away }
        tuner.play(channel(2))
        settle()
        house.beating = { _, _ -> Good(BeatReply(ok = false)) }
        pass(20.seconds)
        house.plays = { null }
        pass(20.seconds)
        assertEquals("c:us:2", asked.last())
        // It is not to be had after all: then the old one is worth getting back.
        house.last.answer.complete(PlayAnswer.Not(Failed.Refused(403, "not_allowed", "That program is for grown-ups.")))
        settle()
        assertEquals("That program is for grown-ups.", state.said!!.say)
        assertEquals("c:us:1", asked.last())
    }

    @Test
    fun `a beat that comes back with bad news does not end a press`() = evening {
        watching(1)
        val slow = CompletableDeferred<Unit>()
        house.beating = { _, _ -> slow.await(); Failed.Refused(410, "gone", "This is no longer playing.") }
        pass(5.seconds)
        tuner.zap(1)
        settle()
        slow.complete(Unit)
        settle()
        assertFalse(house.last.takenBack)
        assertEquals("c:us:2", asked.last())
    }
}
