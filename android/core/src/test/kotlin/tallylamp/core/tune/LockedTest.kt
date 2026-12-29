package tallylamp.core.tune

import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Failed
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Card

/** Channels the house has locked: what the arrows, a press and a number come to, and what the PIN does. */
class LockedTest {
    private val no = Failed.Refused(403, Failed.LOCKED, "This is locked. A grown-up's PIN opens it.", key = "c:us:2")

    private fun Evening.locks(n: Int = 2) {
        house.last.answer.complete(PlayAnswer.Not(no.copy(key = "c:us:$n")))
        settle()
    }

    @Test
    fun `in passing it is a stop like any other, and the last channel does not play on behind it`() = evening {
        watching(1, long = 60.seconds)
        tuner.zap(1)
        settle()
        locks()
        assertEquals(Phase.FAILED, state.phase)
        assertEquals(Failed.LOCKED, state.trouble!!.code)
        assertEquals("which one it is", channel(2), state.card)
        assertEquals("c:us:2", state.trouble!!.key)
        assertNull("nobody is asked for a PIN by an arrow", state.shut)
        assertEquals(true, player.closed)
        assertEquals("the line is free meanwhile", listOf("s1"), house.ended.map { it.first })
        pass(2.minutes)
        assertEquals("and it is not tried again by itself", 2, house.calls.size)
        tuner.zap(1)
        assertEquals("the arrows go on from it", channel(3), state.card)
        settle()
        gives(live(channel(3)))
        assertEquals("one press leads back to what was on, and not to the lock", channel(1), state.previous)
    }

    @Test
    fun `OK there leads to its picture with one PIN`() = evening {
        watching(1)
        tuner.zap(1)
        settle()
        locks()
        tuner.unlocked()
        settle()
        assertEquals("the same channel", "c:us:2", house.last.request.target.key)
        gives(live(channel(2)))
        assertEquals(Phase.PLAYING, state.phase)
        assertNull(state.trouble)
    }

    @Test
    fun `whoever picks one is asked at once, and what was on goes on under that`() = evening {
        watching(1)
        tuner.play(channel(2))
        settle()
        locks()
        assertEquals("c:us:2", state.shut!!.key)
        assertEquals(channel(2), state.shut!!.card)
        assertEquals("the last one is still on", channel(1), state.card)
        assertEquals(Phase.PLAYING, state.phase)
        assertTrue(player.playing)
        assertTrue(house.ended.isEmpty())
        tuner.unlocked()
        settle()
        assertNull(state.shut)
        assertEquals("one press, one PIN", listOf("c:us:1", "c:us:2", "c:us:2"), asked)
        assertEquals("s1", house.last.request.replace)
        gives(live(channel(2)))
        assertEquals(channel(2), state.card)
    }

    @Test
    fun `whoever leaves the PIN be has lost nothing`() = evening {
        watching(1)
        tuner.play(channel(2))
        settle()
        locks()
        tuner.dismiss()
        assertNull(state.shut)
        assertNull(state.trouble)
        assertEquals(Phase.PLAYING, state.phase)
        assertEquals(channel(1), state.card)
        pass(1.minutes)
        assertEquals(2, house.calls.size)
    }

    @Test
    fun `a number that was typed asks at once, also with nothing on`() = evening {
        house.numbers = { tallylamp.core.house.Good(listOf(channel(2))) }
        tuner.digit(2)
        settle()
        pass(5.seconds)
        locks()
        assertEquals("c:us:2", state.shut!!.key)
        assertEquals("and stays a locked channel when they leave it", Failed.LOCKED, state.trouble!!.code)
        tuner.dismiss()
        assertNull(state.shut)
        assertEquals(Failed.LOCKED, state.trouble!!.code)
        tuner.dismiss()
        assertEquals(Phase.IDLE, state.phase)
    }

    @Test
    fun `what comes back by itself says that it is locked, and asks nobody`() = evening {
        watching(2, long = 60.seconds)
        tuner.appHidden()
        settle()
        pass(1.minutes)
        tuner.appShown()
        settle()
        locks()
        assertEquals(Failed.LOCKED, state.trouble!!.code)
        assertNull(state.shut)
    }

    @Test
    fun `opened anew under somebody's eyes it asks, because they were watching`() = evening {
        watching(2, long = 60.seconds)
        player.breaks(Broken.PICTURE)
        settle()
        locks()
        assertEquals("c:us:2", state.shut!!.key)
        tuner.unlocked()
        settle()
        gives(live(channel(2)))
        assertEquals(Phase.PLAYING, state.phase)
    }

    @Test
    fun `leaving the app takes the question with it`() = evening {
        watching(1)
        tuner.play(channel(2))
        settle()
        locks()
        tuner.appHidden()
        assertNull(state.shut)
        assertEquals("what comes back is what was on", Card("c:us:1", "channel", "Channel 1", number = 1), memory.now!!.left!!.card)
        pass(500.milliseconds)
    }

    @Test
    fun `what was on a channel that a PIN has opened is not written down`() = evening {
        val open = channel(2).copy(lock = "open", on = tallylamp.core.wire.OnAir("Secret Evening", start = 1, stop = 9_999_999_999))
        tuner.play(open)
        settle()
        gives(live(open))
        pass(1.minutes)
        assertEquals("here it is known", "Secret Evening", state.card?.on?.title)
        assertEquals("c:us:2", memory.now!!.last?.key)
        assertFalse(memory.now.toString(), "Secret" in memory.now.toString())
    }

    /** A channel as a PIN has opened it: it says what is on. */
    private fun opened(n: Int) = channel(n).copy(lock = "open", on = tallylamp.core.wire.OnAir("Secret Evening", start = 1, stop = 9_999_999_999))

    @Test
    fun `once it has shut nothing that is remembered says what was on it`() = evening {
        tuner.play(opened(2))
        settle()
        gives(live(opened(2)))
        pass(1.minutes)
        tuner.play(channel(3))
        settle()
        gives(live(channel(3)))
        assertEquals("until the house or the clock shuts it", "Secret Evening", state.previous?.on?.title)
        tuner.shuts()
        settle()
        for (kept in listOfNotNull(state.previous, state.last, state.card) + state.recents) assertFalse(kept.toString(), "Secret" in kept.toString())
        assertEquals("the channel is still there", "c:us:2" to "shut", state.previous?.let { it.key to it.lock })
    }

    @Test
    fun `what still plays is still named`() = evening {
        tuner.play(opened(2))
        settle()
        gives(live(opened(2)))
        tuner.shuts()
        settle()
        assertEquals("Secret Evening", state.card?.on?.title)
    }

    @Test
    fun `asked for again with what an old list said of it, the pad stands over no name of it`() = evening {
        watching(1)
        tuner.play(opened(2))
        settle()
        locks()
        assertFalse(state.shut.toString(), "Secret" in state.shut.toString())
        tuner.dismiss()
        tuner.zap(1)
        settle()
        tuner.zap(1)
        tuner.play(opened(2))
        settle()
        locks()
        assertFalse("${state.card} ${state.shut} ${state.trouble}", "Secret" in "${state.card} ${state.shut} ${state.trouble}")
    }
}
