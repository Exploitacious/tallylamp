package tallylamp.tv.kit

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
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

    @Test
    fun `news of what a sentence speaks of ends it and its Undo, and news of anything else does not`() = runTest {
        val notices = Notices(backgroundScope)
        var done = 0
        var lost: String? = null
        notices.undo("Removed Lumen from favorites", {}, { done++ }, listOf("favorites/c:lumen"), lost = { lost = it })
        notices.heard("favorites", "c:other")
        notices.heard("watchlist", "c:lumen")
        assertEquals("Removed Lumen from favorites.", notices.now?.say)
        notices.heard("favorites", "c:lumen")
        assertNull(notices.now)
        assertEquals("", lost)
        advanceTimeBy(30_000)
        assertEquals("what waited to be done is not done", 0, done)
    }

    @Test
    fun `a change that is read anew ends it only when the thing is not as it was`() = runTest {
        val notices = Notices(backgroundScope)
        var said: String? = null
        var lost: String? = null
        notices.undo("Canceling the recording of Quiz", {}, {}, listOf("recordings"), moved = { said }, lost = { lost = it })
        notices.heard("recordings") // the echo of one's own press reads the same
        runCurrent()
        assertTrue(notices.now != null)
        said = "Quiz was changed meanwhile, so it was not deleted."
        notices.heard("recordings")
        runCurrent()
        assertNull(notices.now)
        assertEquals(said, lost)
    }
}
