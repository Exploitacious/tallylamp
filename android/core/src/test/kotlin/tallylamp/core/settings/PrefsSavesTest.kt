package tallylamp.core.settings

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals
import org.junit.Test
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.WireJson
import tallylamp.core.wire.Prefs

@OptIn(ExperimentalCoroutinesApi::class)
class PrefsSavesTest {
    private val start = WireJson.decodeFromString(
        Prefs.serializer(),
        """{"theme":"dark","density":"cozy","follow":"both","subtitles":"en","subtitlesWhen":"foreign","picture":"fit","sound":"stereo","subtitleSize":100,"subtitleBack":"none","autoNext":true,"skipBack":10,"skipAhead":30,"resumeLive":true,"spoilers":false,"clock24":false,"stillHours":4}""",
    )

    private class House(var saved: Prefs) {
        val bodies = mutableListOf<String>()
        var next = CompletableDeferred<Failed?>()
        suspend fun take(body: JsonObject): Answer<Prefs> {
            bodies += body.toString()
            val no = next.await()
            next = CompletableDeferred()
            if (no != null) return no
            saved = saved.with(body - "press")
            return Good(saved)
        }
    }

    private val no = Failed.Refused(409, "no", "No.")

    @Test
    fun `only what was chosen is sent, with a number that grows, also a choice back to the default`() = runTest {
        val house = House(start)
        val saves = PrefsSaves(this, { 1000L }, house::take) { _, _ -> }
        saves.change(start, start.copy(clock24 = true))
        advanceUntilIdle()
        house.next.complete(null)
        advanceUntilIdle()
        val on = start.copy(clock24 = true)
        saves.change(on, on.copy(clock24 = false, favsFirst = false, watchedFrom = 0))
        advanceUntilIdle()
        house.next.complete(null)
        advanceUntilIdle()
        assertEquals(listOf("""{"clock24":true,"press":1000}""", """{"clock24":false,"press":1001}"""), house.bodies)
    }

    @Test
    fun `a refused save takes its own fields back and not what was chosen since`() = runTest {
        val house = House(start)
        var here = start
        var yes = 0
        val saves = PrefsSaves(this, { 5L }, house::take) { _, back -> here = here.with(back) }
        fun choose(how: (Prefs) -> Prefs) {
            val was = here
            here = how(here)
            saves.change(was, here) { yes++ }
        }
        choose { it.copy(clock24 = true) }
        advanceUntilIdle()
        choose { it.copy(skipAhead = 60) } // while the first is on its way
        assertEquals("what is on its way stands over an answer", 60 to true, saves.over(start).let { it.skipAhead to it.clock24 })
        house.next.complete(no)
        advanceUntilIdle()
        assertEquals("only the refused one is back", false to 60, here.clock24 to here.skipAhead)
        house.next.complete(null)
        advanceUntilIdle()
        assertEquals("""{"skipAhead":60,"press":6}""", house.bodies.last())
        assertEquals("only what the house took is said to be done", 1, yes)
    }
}
