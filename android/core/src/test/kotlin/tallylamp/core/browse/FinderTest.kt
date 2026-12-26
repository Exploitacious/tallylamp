package tallylamp.core.browse

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.wire.Card
import tallylamp.core.wire.Results

@OptIn(ExperimentalCoroutinesApi::class)
class FinderTest {
    /** A house that answers when the test says so. */
    private class Slow : FinderHouse {
        val asked = LinkedHashMap<String, CompletableDeferred<Answer<Results>>>()
        override suspend fun search(words: String, all: Boolean) = asked.getOrPut(if (all) "$words, all" else words) { CompletableDeferred() }.await()
        override suspend fun numbers(digits: String): Answer<List<Card>> = Good(listOf(Card("c:19", "channel", "Nineteen", number = 19)))
        fun answers(words: String) = asked.getValue(words).complete(Good(Results(words, Card("m:$words", "film", words), emptyList(), 0, hidden = 3)))
    }

    private val house = Slow()
    private fun TestScope.finder() = Finder(backgroundScope, house)
    private val Finder.top get() = state.value.answers?.top?.title

    @Test
    fun whatWasFoundStaysUntilSomethingNewerIsHere() = runTest {
        val f = finder()
        f.type("h")
        runCurrent()
        house.answers("h")
        runCurrent()
        assertEquals("h", f.top)
        f.type("ha")
        runCurrent()
        assertEquals("the last answer stays", "h", f.top)
        assertFalse(f.state.value.settled)
        house.answers("ha")
        runCurrent()
        assertEquals("ha", f.top)
        assertTrue(f.state.value.settled)
    }

    @Test
    fun anAnswerThatComesLateDoesNotCoverANewerOne() = runTest {
        val f = finder()
        f.type("h")
        runCurrent()
        f.type("ha")
        runCurrent()
        house.answers("ha")
        runCurrent()
        house.answers("h")
        runCurrent()
        assertEquals("ha", f.top)
    }

    @Test
    fun onASlowNetworkTheLettersInBetweenAreSkipped() = runTest {
        val f = finder()
        for (w in listOf("h", "ha", "har", "harb", "harbo", "harbor")) f.type(w).also { runCurrent() }
        assertEquals(listOf("h", "ha"), house.asked.keys.toList())
        house.answers("h")
        runCurrent()
        assertEquals("and the newest is asked next", listOf("h", "ha", "harbor"), house.asked.keys.toList())
    }

    @Test
    fun itSaysSoOnlyWhenItTakesLong() = runTest {
        val f = finder()
        f.type("h")
        advanceTimeBy(300)
        assertFalse(f.state.value.slow)
        advanceTimeBy(200)
        assertTrue(f.state.value.slow)
        house.answers("h")
        runCurrent()
        assertFalse(f.state.value.slow)
    }

    @Test
    fun digitsAreAlsoANumber() = runTest {
        val f = finder()
        f.type("19")
        runCurrent()
        house.answers("19")
        runCurrent()
        assertEquals("Nineteen", f.top)
    }

    @Test
    fun whatWasHeldBackIsAskedForAndForgottenWithTheNextWord() = runTest {
        val f = finder()
        f.type("port")
        runCurrent()
        house.answers("port")
        runCurrent()
        assertEquals(3, f.state.value.hidden)
        f.everything()
        runCurrent()
        assertTrue("port, all" in house.asked)
        f.type("porto")
        assertFalse(f.state.value.all)
        f.type("")
        assertEquals("nothing is looked for", null, f.state.value.answers)
    }

    @Test
    fun aFailureIsSaidAndWhatIsThereStays() = runTest {
        val f = finder()
        f.type("h")
        runCurrent()
        house.answers("h")
        runCurrent()
        f.type("ha")
        runCurrent()
        house.asked.getValue("ha").complete(Failed.Unreachable("unreachable", "Nobody answers"))
        runCurrent()
        assertEquals("Nobody answers", f.state.value.no?.say)
        assertEquals("h", f.top)
    }
}
