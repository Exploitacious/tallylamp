package tallylamp.tv.kit

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class NoticesTest {
    private fun TestScope.held() = Notices(backgroundScope).also {
        it.undo("Marked as watched", {}, {})
        assertTrue("the first press down goes to Undo", it.offers())
    }

    /** The button goes with its notice. Were it still held, the page would count as covered, with nothing to have the ring, and the next sentence would never leave. */
    @Test
    fun `whatever takes the place of an Undo lets go of its button`() = runTest {
        for (kind in Notices.Kind.entries) {
            val notices = held()
            notices.say("Your server did not take that", kind)
            assertFalse("$kind", notices.held)
            advanceTimeBy(30_000)
            runCurrent()
            assertNull("$kind leaves by itself", notices.now)
        }
    }

    @Test
    fun `another Undo is offered anew and not held from the one before`() = runTest {
        val notices = held()
        notices.undo("Deleted Friday", {}, {})
        assertFalse(notices.held)
        assertTrue(notices.offers())
    }
}
