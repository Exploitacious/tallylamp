package tallylamp.core.tune

import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Good
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target

/** Running through the channels: the first press tunes, the ones after it wait, and only one thing is ever asked for. */
class ZapTest {
    @Test
    fun `the first press tunes at once, and what was on plays on until the server has the new one`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        assertEquals("in the same moment as the press", channel(2), state.card)
        assertEquals(Phase.TUNING, state.phase)
        settle()
        assertEquals(listOf("c:us:1", "c:us:2"), asked)
        val r = house.last.request
        assertEquals("s1", r.replace)
        assertEquals("c:us:1", r.last!!.key)
        assertFalse(r.again)
        assertTrue("the old picture still moves", player.playing)
        assertEquals(1, player.opened.size)
        gives(live(channel(2)), picture = false)
        assertEquals(2, player.opened.size)
        assertEquals(Phase.TUNING, state.phase)
        player.show()
        settle()
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `a run of presses asks for the first and the last`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        pass(100)
        tuner.zap(1)
        assertEquals(channel(3), state.passing)
        settle()
        assertTrue("taken back at the next press, not when that one tunes", house.calls[1].takenBack)
        pass(200)
        tuner.zap(1)
        pass(349)
        assertEquals(channel(4), state.passing)
        assertEquals(listOf("c:us:1", "c:us:2"), asked)
        pass(1)
        assertEquals(listOf("c:us:1", "c:us:2", "c:us:4"), asked)
        assertNull(state.passing)
        assertEquals("what is on is still what the server knows", "s1", house.last.request.replace)
    }

    @Test
    fun `presses that are no run tune one after the other, and a newer one takes the older back`() = evening {
        watching(1)
        tuner.zap(1)
        pass(400)
        tuner.zap(1)
        settle()
        assertEquals(listOf("c:us:1", "c:us:2", "c:us:3"), asked)
        assertTrue(house.calls[1].takenBack)
        assertEquals("numbers go on", house.calls[1].request.last!!.seq + 1, house.calls[2].request.last!!.seq)
    }

    @Test
    fun `a key that is held down names the channels and tunes when it is let go`() = evening {
        watching(1, long = 5.seconds)
        tuner.zap(1, repeat = true) // the press itself was used for something else
        repeat(2) {
            pass(50)
            tuner.zap(1, repeat = true)
        }
        assertEquals(channel(4), state.passing)
        assertEquals(1, house.calls.size)
        pass(350)
        assertEquals("c:us:4", asked.last())
    }

    @Test
    fun `all the way round is no way at all`() = evening {
        watching(1, long = 5.seconds)
        repeat(5) { tuner.zap(1, repeat = true) }
        pass(1000)
        assertEquals(1, house.calls.size)
        assertNull(state.passing)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `back on the channel they came from is asked for again when the line may have moved`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        tuner.zap(-1)
        pass(350)
        assertEquals(listOf("c:us:1", "c:us:2", "c:us:1"), asked)
    }

    @Test
    fun `an answer that crossed with a newer press changes nothing`() = evening {
        watching(1)
        house.deaf = true
        tuner.zap(1)
        settle()
        val crossed = house.last
        pass(400)
        tuner.zap(1)
        settle()
        crossed.answer.complete(PlayAnswer.Playing(live(channel(2), id = "late")))
        settle()
        assertEquals(channel(3), state.card)
        assertEquals(1, player.opened.size)
        gives(live(channel(3)))
        assertEquals("c:us:3", state.session!!.key)
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `a channel that was given and has no picture yet is replaced like any other`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        gives(live(channel(2), id = "two"), picture = false)
        pass(1000)
        tuner.zap(1)
        settle()
        assertEquals("two", house.last.request.replace)
        assertEquals("buffering", house.last.request.last!!.state)
        gives(live(channel(3)))
        assertEquals(Phase.PLAYING, state.phase)
        player.show(id = 2) // a late word about the one before
        settle()
        assertEquals("c:us:3", state.session!!.key)
    }

    @Test
    fun `the same press twice is one`() = evening {
        tuner.play(channel(2))
        settle()
        tuner.play(channel(2))
        settle()
        assertEquals(1, house.calls.size)
        gives(live(channel(2)))
        tuner.play(channel(2))
        settle()
        assertEquals(1, house.calls.size)
    }

    @Test
    fun `what becomes of the old channel in the middle of a run does not end the run`() = evening {
        // The first press took the line from it, so the house ends it, or the player gives up on it.
        for (end in listOf<Evening.(String) -> Unit>({ stops(it) }, { player.breaks(Broken.NETWORK) }, { player.breaks(Broken.NOT_READY) })) {
            val id = watching(1).id
            tuner.zap(1)
            settle()
            pass(100)
            tuner.zap(1)
            end(id)
            settle()
            assertEquals(channel(3), state.passing)
            pass(100)
            tuner.zap(1)
            assertEquals(channel(4), state.passing)
            pass(350)
            assertEquals("c:us:4", asked.last())
            gives(live(channel(4)))
            pass(1000)
            assertEquals(Phase.PLAYING, state.phase)
        }
    }

    // ---- the channel before, and the ones that count ----

    @Test
    fun `one press leads back to what was watched, not to what was passed`() = evening {
        watching(1, long = 60.seconds)
        for (n in 2..4) {
            tuner.zap(1)
            settle()
            gives(live(channel(n)))
            pass(3000)
        }
        assertEquals(channel(1), state.previous)
        tuner.previousChannel()
        settle()
        assertEquals("c:us:1", asked.last())
        gives(live(channel(1)))
        assertEquals("and back again", channel(4), state.previous)
        tuner.previousChannel()
        settle()
        gives(live(channel(4)))
        assertEquals(channel(1), state.previous)
    }

    @Test
    fun `a channel that was picked is worth going back to at once`() = evening {
        watching(1, long = 60.seconds)
        watching(3)
        pass(2000)
        watching(5)
        assertEquals(channel(3), state.previous)
    }

    @Test
    fun `a look at the next channel and back does not take the way back`() = evening {
        watching(1, long = 40.seconds)
        tuner.play(channel(3))
        settle()
        gives(live(channel(3)))
        assertEquals(channel(1), state.previous)
        tuner.zap(1)
        settle()
        assertEquals("while it comes, back is where they still are", channel(3), state.previous)
        gives(live(channel(4)))
        pass(5.seconds)
        assertEquals(channel(3), state.previous)
        tuner.zap(-1)
        settle()
        gives(live(channel(3)))
        assertEquals("not to where they are already", channel(1), state.previous)
        tuner.previousChannel()
        assertEquals("c:us:1", state.card!!.key)
        settle()
        gives(live(channel(1)))
        assertEquals("and from there back again", channel(3), state.previous)
    }

    @Test
    fun `up, down and up again still leads back to the one that was picked`() = evening {
        watching(1)
        for ((by, n) in listOf(1 to 2, -1 to 1, 1 to 2)) {
            tuner.zap(by)
            settle()
            gives(live(channel(n)))
            pass(3000)
        }
        assertEquals(channel(1), state.previous)
    }

    @Test
    fun `from a game the arrows go on from the last channel`() = evening {
        watching(3, long = 40.seconds)
        val game = Card(key = "e:20291231:ashford-harbor-city", kind = "event", title = "Ashford at Harbor City")
        tuner.play(game)
        settle()
        gives(live(game))
        assertEquals("where a list opens meanwhile", channel(3), state.last)
        tuner.zap(1)
        assertEquals(channel(4), state.card)
        settle()
        gives(live(channel(4)))
        assertEquals("and one press leads back to the game", game.key, state.previous!!.key)
    }

    @Test
    fun `pressed while the next one is on its way, it leads to what is still on`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        settle()
        tuner.previousChannel()
        settle()
        assertTrue(house.calls[1].takenBack)
        assertEquals("c:us:1", asked.last())
    }

    @Test
    fun `a channel counts after half a minute`() = evening {
        watching(1, long = 29.seconds)
        assertEquals(emptyList<Any>(), state.recents)
        pass(1000)
        assertEquals(listOf(channel(1)), state.recents)
        watching(2, long = 10.seconds)
        watching(3, long = 31.seconds)
        watching(1, long = 31.seconds)
        assertEquals(listOf(channel(1), channel(3)), state.recents)
        assertEquals("and is remembered", listOf(channel(1), channel(3)), memory.now!!.recents)
        tuner.forgetRecent("c:us:3")
        assertEquals(listOf(channel(1)), memory.now!!.recents)
    }

    @Test
    fun `a channel that comes back after a hiccup goes on counting`() = evening {
        watching(1, long = 20.seconds)
        player.breaks(Broken.NETWORK)
        pass(2000)
        gives(live(channel(1)))
        pass(10_000)
        assertEquals(listOf(channel(1)), state.recents)
    }

    // ---- numbers ----

    @Test
    fun `digits show what they can become and tune after a moment`() = evening {
        house.numbers = { Good(if (it == "4") listOf(channel(4), channel(40)) else listOf(channel(41))) }
        tuner.digit(0)
        assertNull("no channel begins with it", state.typed)
        tuner.digit(4)
        settle()
        assertEquals(Typed("4", listOf(channel(4), channel(40))), state.typed)
        pass(1300)
        tuner.digit(1)
        pass(1399)
        assertEquals("41", state.typed!!.digits)
        assertEquals(0, house.calls.size)
        pass(1)
        assertEquals(listOf("c:us:41"), asked)
        assertNull(state.typed)
    }

    @Test
    fun `OK takes a number at once, and waits for the house when it has to`() = evening {
        val slow = kotlinx.coroutines.CompletableDeferred<Unit>()
        house.numbers = { slow.await(); Good(listOf(channel(4))) }
        tuner.digit(4)
        settle()
        tuner.take()
        pass(3000)
        assertEquals(0, house.calls.size)
        slow.complete(Unit)
        settle()
        assertEquals(listOf("c:us:4"), asked)
    }

    @Test
    fun `a number that no channel has says so and goes`() = evening {
        tuner.digit(9)
        pass(1400)
        assertTrue(state.typed!!.none)
        tuner.digit(8) // begins anew
        assertEquals("8", state.typed!!.digits)
        pass(2800)
        assertNull(state.typed)
        assertEquals(0, house.calls.size)
    }

    @Test
    fun `an arrow with no list to go through goes by what the server names beside it`() = evening {
        tuner.ring = Ring { _, _ -> null }
        tuner.play(channel(1))
        settle()
        gives(live(channel(1)).copy(next = channel(7).copy(play = Target("c:us:7"))))
        tuner.zap(1)
        settle()
        assertEquals("c:us:7", asked.last())
        tuner.zap(-1)
        assertEquals("there is nothing on that side", 2, house.calls.size)
        watchingFilm(next = film("s:harbor-lights-2020/1/2"))
        tuner.zap(1)
        settle()
        assertEquals("the next episode is no channel", 3, house.calls.size)
    }

    @Test
    fun `no channel has more digits than five, so nobody waits for a sixth`() = evening {
        house.numbers = { Good(listOf(channel(5))) }
        repeat(5) { tuner.digit(1) }
        assertEquals("11111", state.typed!!.digits)
        settle()
        assertEquals(listOf("c:us:5"), asked)
        assertNull(state.typed)
    }

    @Test
    fun `whoever goes on to something else forgets the number`() = evening {
        house.numbers = { Good(listOf(channel(4))) }
        tuner.digit(4)
        settle()
        tuner.dropDigits()
        assertNull(state.typed)
        pass(3000)
        assertEquals("and nothing comes of it later", 0, house.calls.size)
    }

    @Test
    fun `in the guide a number leads to its row and not to the channel`() = evening {
        house.numbers = { Good(listOf(channel(4))) }
        val rows = mutableListOf<String>()
        tuner.toNumber = { rows += it.key }
        tuner.digit(4)
        pass(1400)
        assertEquals(listOf("c:us:4"), rows)
        assertEquals("nothing is tuned to", 0, house.calls.size)
        tuner.toNumber = null
        tuner.digit(4)
        pass(1400)
        assertEquals(listOf("c:us:4"), asked)
    }

    @Test
    fun `a channel is one whatever word a newer house has for it, and the arrows go on from it`() = evening {
        tuner.play(channel(1).copy(kind = "something new"))
        settle()
        gives(live(channel(1).copy(kind = "something new")))
        assertEquals("channel", state.card!!.kind)
        pass(5.seconds)
        tuner.zap(1)
        settle()
        assertEquals(channel(2).key, house.last.request.target.key)
        gives(live(channel(2)))
        tuner.previousChannel()
        settle()
        assertEquals("and back to it", channel(1).key, house.last.request.target.key)
    }
}
