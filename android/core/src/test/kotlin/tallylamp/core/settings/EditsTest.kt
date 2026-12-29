package tallylamp.core.settings

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

@OptIn(ExperimentalCoroutinesApi::class)
class EditsTest {
    private data class Pads(val before: Int = 1, val after: Int = 5)

    @Test
    fun `what cannot be had says why, and is asked again`() = runTest {
        var down = true
        val edits = Edits<Pads>({ if (down) Failed.Unreachable("gone", "Your server isn't answering.") else Good(Pads()) }, { _, it -> Good(it) })
        edits.asks()
        assertEquals(Known<Pads>(null, "Your server isn't answering.", "gone"), edits.state.value)
        assertNull("nothing is changed that nobody has seen", edits.change { it.copy(before = 2) })
        down = false
        edits.asks()
        assertEquals(Known(Pads()), edits.state.value)
    }

    @Test
    fun `what waits for a PIN says so, and leaving the pad changes nothing`() = runTest {
        val edits = Edits<Pads>({ Failed.Refused(403, Failed.SETTINGS_LOCKED, "Enter an adult PIN on this device to do this.") }, { _, it -> Good(it) })
        edits.asks()
        val locked = edits.state.value
        assertEquals(true, locked.locked)
        edits.asks { Failed.Refused(403, Failed.LEFT, "") }
        assertEquals("as it was, and not without a word about it", locked, edits.state.value)
        edits.asks { Good(Pads()) }
        assertEquals(Known(Pads()), edits.state.value)
    }

    @Test
    fun `two changes on their way are both seen, saved one after the other, and a refused one is taken back alone`() = runTest {
        val sent = mutableListOf<Pads>()
        val answers = List(2) { CompletableDeferred<Answer<Pads>>() }
        val edits = Edits<Pads>({ Good(Pads()) }, { _, it -> sent += it; answers[sent.size - 1].await() })
        edits.asks()
        val first = async { edits.change { it.copy(before = 2) } }
        val second = async { edits.change { it.copy(after = 10) } }
        runCurrent()
        assertEquals("both are seen at once", Pads(2, 10), edits.state.value.value)
        assertEquals("one at a time", listOf(Pads(2, 5)), sent)
        val no = Failed.Unreachable("gone", "No.")
        answers[0].complete(no)
        runCurrent()
        assertEquals(no, first.await())
        assertEquals("the second stands, without the first", Pads(1, 10), edits.state.value.value)
        assertEquals(Pads(1, 10), sent.last())
        answers[1].complete(Good(Pads(1, 10)))
        runCurrent()
        assertNull(second.await())
        assertEquals(Pads(1, 10), edits.state.value.value)
    }

    @Test
    fun `what is chosen already is not written, and a change is told with what it was made from`() = runTest {
        val sent = mutableListOf<Pair<Pads, Pads>>()
        val edits = Edits<Pads>({ Good(Pads()) }, { was, next -> sent += was to next; Good(next) })
        edits.asks()
        assertNull(edits.change { it.copy(before = 1) })
        assertEquals(emptyList<Pair<Pads, Pads>>(), sent)
        assertNull(edits.change { it.copy(after = 10) })
        assertEquals(listOf(Pads(1, 5) to Pads(1, 10)), sent)
    }
}
