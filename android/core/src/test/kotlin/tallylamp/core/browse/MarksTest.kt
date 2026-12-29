package tallylamp.core.browse

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good

@OptIn(ExperimentalCoroutinesApi::class)
class MarksTest {
    private val said = mutableListOf<String>()
    private val no = Failed.Unreachable("unreachable", "Nobody answers")
    private fun TestScope.marks() = Marks(backgroundScope, { said += it.say }, { said += "told ${it.what}" })

    @Test
    fun aMarkIsThereInTheFrameOfThePressAndGoesWhenTheHouseSaysNo() = runTest {
        val m = marks()
        val answer = CompletableDeferred<Answer<Unit>>()
        m.set(Of.LISTED, "m:a", Marked.YES) { answer.await() }
        assertEquals(Marked.YES, m.all.value[Of.LISTED, "m:a"])
        answer.complete(no)
        runCurrent()
        assertEquals(null, m.all.value[Of.LISTED, "m:a"])
        assertEquals(listOf("Nobody answers"), said)
    }

    @Test
    fun twoPressesAreToldOneAfterTheOtherAndTheLastOneHolds() = runTest {
        val m = marks()
        val order = mutableListOf<String>()
        val first = CompletableDeferred<Answer<Unit>>()
        m.set(Of.STAR, "c:a", Marked.YES) { order += "on"; first.await() }
        m.set(Of.STAR, "c:a", Marked.NO) { order += "off"; Good(Unit) }
        runCurrent()
        assertEquals("the second waits", listOf("on"), order)
        first.complete(no)
        runCurrent()
        assertEquals(listOf("on", "off"), order)
        assertEquals("the no to the first says nothing about the second", Marked.NO, m.all.value[Of.STAR, "c:a"])
    }

    @Test
    fun anotherScreenKnowsBetterOnceNothingIsOnItsWay() = runTest {
        val m = marks()
        val answer = CompletableDeferred<Answer<Unit>>()
        m.set(Of.SEEN, "m:a", Marked.YES) { answer.await() }
        runCurrent()
        m.yields(Of.SEEN)
        assertEquals("not while it is being told", Marked.YES, m.all.value[Of.SEEN, "m:a"])
        answer.complete(Good(Unit))
        runCurrent()
        m.yields(Of.SEEN)
        assertEquals(null, m.all.value[Of.SEEN, "m:a"])
        assertEquals(listOf("told seen"), said)
    }

    @Test
    fun aListThatWaitsToBeDeletedIsLeftWhenItWasChangedMeanwhile() {
        val was = tallylamp.core.wire.Scope("list:7", "Mornings", "personal", 2, keys = listOf("c:a", "c:b"), stamp = "4e03")
        org.junit.Assert.assertNull(listMoved("4e03", was, "Mornings"))
        org.junit.Assert.assertEquals("", listMoved("4e03", null, "Mornings"))
        org.junit.Assert.assertEquals("Mornings was changed meanwhile, so it was not deleted.", listMoved("4e03", was.copy(name = "Early", stamp = "51aa"), "Mornings"))
    }

    @Test
    fun `a list read anew keeps in its place what was turned here`() {
        fun anew(now: List<String>, turned: Set<String> = emptySet()) = readAnew(listOf("a", "b", "c"), now, turned) { it }
        assertEquals("gone elsewhere, and new ones behind", listOf("a", "c", "d"), anew(listOf("d", "a", "c")))
        assertEquals("turned here, and so it can be turned back", listOf("a", "b", "c"), anew(listOf("a", "c"), setOf("b")))
        assertEquals(listOf("b"), anew(emptyList(), setOf("b")))
    }
}
