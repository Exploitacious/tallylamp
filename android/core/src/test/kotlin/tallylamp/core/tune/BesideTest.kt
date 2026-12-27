package tallylamp.core.tune

import kotlin.random.Random
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.emptyFlow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target

/** Two pictures on one screen: each has a tuner and a player, and the house one line for both. */
class BesideTest {
    private class Two(val e: Evening) {
        val player = FakePlayer(e.clock)
        val tuner = Tuner(e.scope.backgroundScope, e.house, player, emptyFlow(), MemoryOfNothing(), e.clock, Random(2), second = true) { caps }
        val state get() = tuner.state.value

        init {
            tuner.beside = { e.state.session?.id.orEmpty() }
            e.tuner.beside = { state.session?.id.orEmpty() }
        }

        fun plays(card: tallylamp.core.wire.Card, session: Session): Session {
            tuner.play(card)
            e.settle()
            e.house.last.answer.complete(PlayAnswer.Playing(session))
            e.settle()
            player.show()
            e.settle()
            return session
        }

        fun swap() {
            val a = e.tuner.lifts()!!
            val b = tuner.lifts()!!
            e.tuner.puts(b, instead = a)
            tuner.puts(a)
            e.settle()
            e.player.show()
            player.show()
            e.settle()
        }
    }

    @Test
    fun `a second picture says what it stands beside, and the first one that it is the first`() = evening {
        val main = watching(1, long = 5.seconds)
        assertFalse("alone it says nothing of the kind", house.beats.last().second.front)
        val two = Two(this)
        val small = two.plays(film(), movie())
        assertEquals(main.id to "", house.last.request.let { it.beside to it.replace })
        assertFalse(house.last.request.front)
        pass(6.seconds)
        assertTrue("both are held", house.beats.takeLast(4).map { it.first }.toSet() == setOf(main.id, small.id))
        assertTrue(house.beats.last { it.first == main.id }.second.front)
        assertFalse(house.beats.last { it.first == small.id }.second.front)
        tuner.zap(1)
        settle()
        assertEquals("the large one takes its own place, and gets the line as it always does", main.id to "", house.last.request.let { it.replace to it.beside })
        assertTrue(house.last.request.front)
    }

    @Test
    fun `when the large one is gone it is asked for beside the other, or that one would end`() = evening {
        val main = watching(1, long = 5.seconds)
        val two = Two(this)
        val small = two.plays(film(), movie())
        stops(main.id)
        tuner.play(channel(2))
        settle()
        assertEquals(small.id, house.last.request.beside)
        assertTrue(house.last.request.front)
    }

    @Test
    fun `they change places without a word to anybody, each at its moment`() = evening {
        val main = watching(1, long = 1.minutes)
        val two = Two(this)
        val small = two.plays(film(), movie(start = 600.0))
        pass(1.minutes)
        val asked = house.calls.size
        val ended = house.ended.size
        val beats = house.beats.filter { it.first == small.id }.maxOf { it.second.seq }
        two.swap()
        assertEquals("the large one is the movie", small.id, state.session?.id)
        assertEquals(main.id, two.state.session?.id)
        assertEquals("no question and no end: the sessions are the same", asked to ended, house.calls.size to house.ended.size)
        assertEquals(660.0, player.opened.last().start!!, 1.0)
        assertEquals(Phase.PLAYING to Phase.PLAYING, state.phase to two.state.phase)
        pass(10.seconds)
        val told = house.beats.last { it.first == small.id }.second
        assertTrue("the house hears of the movie from the large one, and counts on", told.seq > beats && told.front)
        assertEquals(670.0, told.pos, 6.0)
        tuner.stop()
        settle()
        assertEquals("c:us:1", tuner.state.value.last?.key)
    }

    @Test
    fun `after they changed places the way back leads to what was large`() = evening {
        watching(1, long = 1.minutes)
        val two = Two(this)
        two.plays(channel(4), live(channel(4)))
        pass(5.seconds)
        two.swap()
        assertEquals("c:us:4", state.card?.key)
        assertEquals("c:us:1", state.previous?.key)
        assertEquals("the app comes up on what was large", "c:us:4", memory.now!!.last?.key)
    }

    @Test
    fun `nothing changes places while something is on its way`() = evening {
        watching(1, long = 5.seconds)
        tuner.play(channel(2))
        settle()
        assertFalse(tuner.canLift)
        assertNull(tuner.lifts())
    }

    @Test
    fun `one that this box cannot decode is not converted for a corner`() = evening {
        watching(1, long = 5.seconds)
        val two = Two(this)
        two.plays(film(), movie())
        val asked = house.calls.size
        two.player.breaks(Broken.PICTURE)
        settle()
        assertEquals("nothing more is asked of the house", asked, house.calls.size)
        assertEquals("broken", two.state.trouble?.code)
        player.breaks(Broken.PICTURE)
        settle()
        assertTrue("for the large one it is", house.last.request.safe)
    }

    @Test
    fun `what nobody sees stands still, and goes on when it is seen again`() = evening {
        watching(1, long = 5.seconds)
        val two = Two(this)
        two.plays(film(), movie(start = 600.0))
        pass(10.seconds)
        two.tuner.rests()
        settle()
        assertFalse(two.player.playing)
        assertEquals("nobody has pressed Pause", "", house.beats.last().second.act)
        pass(5.minutes)
        two.tuner.wakesUp()
        settle()
        assertTrue(two.player.playing)
        assertEquals("nothing of it was missed", 610.0, two.state.place.at, 1.5)
        two.tuner.pause()
        two.tuner.rests()
        two.tuner.wakesUp()
        settle()
        assertFalse("what somebody paused stays paused", two.player.playing)

        val live = Two(this)
        live.plays(channel(4), live(channel(4)))
        live.tuner.rests()
        pass(3.minutes)
        live.tuner.wakesUp()
        settle()
        assertTrue("a channel is live again", live.state.place.newest && live.player.playing)
    }

    @Test
    fun `another app gets an address, and what was on waits here`() = evening {
        val s = watchingFilm(start = 600.0)
        pass(20.seconds)
        var answer: PlayAnswer? = null
        scope.backgroundScope.launch { answer = tuner.handOut(Target("m:the-lantern-1978", at = 620.0), film()) }
        settle()
        val asked = house.last.request
        assertTrue(asked.external)
        assertEquals("with the last word about what is on", s.id to 620.0, asked.replace to asked.last!!.pos)
        house.last.answer.complete(PlayAnswer.Playing(movie(id = "out").copy(external = true)))
        settle()
        assertNotNull(answer)
        assertEquals(Phase.IDLE, state.phase)
        assertTrue("nothing here ends what the other app plays", house.ended.none { it.first == "out" })
        val beats = house.beats.size
        pass(1.minutes)
        assertEquals("and nobody says where it is", beats, house.beats.size)
        assertEquals("it waits here, standing still", true, memory.now!!.left!!.paused)
    }

    @Test
    fun `an answer that is no leaves what is on alone`() = evening {
        val s = watching(1, long = 5.seconds)
        scope.backgroundScope.launch { tuner.handOut(Target("c:us:1"), channel(1)) }
        settle()
        house.last.answer.complete(PlayAnswer.Asked(sheet()))
        settle()
        assertEquals(s.id to Phase.PLAYING, state.session?.id to state.phase)
        pass(6.seconds)
        assertEquals(s.id, house.beats.last().first)
    }

    @Test
    fun `what was taken out for another picture ends when nothing comes of that, with where it was`() = evening {
        val film = watchingFilm()
        pass(30.seconds)
        val two = Two(this)
        val small = two.plays(channel(1), live(channel(1)))
        val had = tuner.lifts()!!
        tuner.puts(two.tuner.lifts()!!, had)
        settle()
        player.show()
        settle()
        tuner.drops(had)
        tuner.appHidden()
        settle()
        assertEquals("the house hears of both", setOf(film.id, small.id), house.ended.map { it.first }.toSet())
        assertEquals("and of the movie not where the channel is", 30.0, house.ended.first { it.first == film.id }.second!!.pos, 2.0)
    }
}
