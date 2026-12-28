package tallylamp.core.locks

import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockOpen
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.OnAir

class ShutTest {
    @Test
    fun `a channel keeps its name and of anything else of it nothing is said`() {
        val channel = Card("c:a", "channel", "Harbor News", number = 7, lock = LockOpen, on = OnAir("Secret", 1, 2))
        assertEquals(channel.copy(on = null, lock = LockShut), channel.shut())
        val program = Card("c:a", "program", "Secret", sub = "Harbor News", lock = LockOpen, poster = "p")
        assertEquals(Card("c:a", "program", "Locked", lock = LockShut), program.shut())
        val unlocked = channel.copy(lock = "")
        assertEquals(unlocked, unlocked.shut())
    }
}
