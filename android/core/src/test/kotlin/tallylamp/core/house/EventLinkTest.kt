package tallylamp.core.house

import java.io.IOException
import kotlin.random.Random
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Hello

@OptIn(ExperimentalCoroutinesApi::class)
class EventLinkTest {
    /** Connections that a test feeds line by line. */
    private class Wire(private val scope: TestScope) : EventWire {
        class Connection(val last: String?, val at: Long) {
            val lines = Channel<String>(Channel.UNLIMITED)
            var open = true
            fun says(vararg text: String) = text.forEach { lines.trySend(it) }
            fun event(name: String, data: String, id: String? = null) {
                if (id != null) says("id: $id")
                says("event: $name", "data: $data", "")
            }
            fun hello() = event("hello", """{"build":"test","now":1931130000}""")
        }

        val all = mutableListOf<Connection>()
        var refuses: IOException? = null
        override fun lines(last: String?): Flow<String> = flow {
            val c = Connection(last, scope.currentTime)
            all += c
            refuses?.let { throw it }
            try {
                for (line in c.lines) emit(line)
            } finally {
                c.open = false
            }
        }
    }

    private class World(val scope: TestScope) {
        val wire = Wire(scope)
        val link = EventLink(wire, Random(3))
        val heard = mutableListOf<HouseEvent>()
        var job: Job = run()
        fun run(): Job = scope.backgroundScope.launch { link.run() }

        init {
            scope.backgroundScope.launch { link.events.collect { heard += it } }
            scope.runCurrent()
        }

        fun pass(ms: Long) {
            scope.advanceTimeBy(ms.milliseconds)
            scope.runCurrent()
        }
    }

    private fun link(test: World.() -> Unit) = runTest { World(this).test() }

    @Test
    fun `every kind of event the server sends is read`() = link {
        val c = wire.all.single()
        val files = java.io.File(checkNotNull(javaClass.getResource("/golden")).toURI()).listFiles { f -> f.name.startsWith("event-") }!!
        for (f in files) {
            val e = Json.parseToJsonElement(f.readText()).jsonObject
            c.event(e.getValue("event").toString().trim('"'), e.getValue("data").toString())
        }
        pass(0)
        assertEquals(files.size, heard.size)
        assertEquals("nothing goes by unread", emptyList<HouseEvent>(), heard.filterIsInstance<HouseEvent.Unknown>())
        assertEquals("one type for each", files.size, heard.map { it::class }.toSet().size)
    }

    @Test
    fun `what nobody knows yet breaks nothing`() = link {
        val c = wire.all.single()
        c.says("retry: 2000", "", ": a comment", "")
        c.event("aurora", """{"color":"green"}""")
        c.event("changed", "not JSON")
        c.event("notice", """{"say":"hello\nthere","kind":"fireworks","sparks":7}""")
        c.says("id: b-7", "") // a number of its own
        c.says("event: title", """data: {"key":""", """data: "m:a"}""", "")
        pass(0)
        assertEquals(HouseEvent.Unknown("aurora"), heard[0])
        assertEquals("changed", (heard[1] as HouseEvent.Unknown).name)
        assertEquals("fireworks", (heard[2] as HouseEvent.Says).notice.kind)
        assertEquals(HouseEvent.TitleCame("m:a"), heard[3])
        assertEquals(4, heard.size)
    }

    @Test
    fun `after a break it asks for what it missed and says that it was away`() = link {
        val c = wire.all.single()
        c.hello()
        c.event("changed", """{"what":"favorites"}""", id = "b-41")
        pass(0)
        assertEquals(HouseEvent.Greeting(Hello("test", 1931130000), again = false), heard[0])
        assertTrue(link.link.value.up)
        c.lines.close(IOException("reset"))
        pass(0)
        assertFalse(link.link.value.up)
        pass(700)
        assertEquals("b-41", wire.all.last().last)
        assertEquals(2, wire.all.size)
        wire.all.last().hello()
        pass(0)
        assertTrue((heard.last() as HouseEvent.Greeting).again)
        assertEquals(Link(up = true), link.link.value)
    }

    @Test
    fun `it waits longer and longer, and never long`() = link {
        wire.refuses = IOException("no route")
        wire.all.single().lines.close(IOException("reset"))
        pass(120_000)
        val waits = wire.all.map { it.at }.zipWithNext { a, b -> b - a }
        assertTrue("$waits", waits.first() in 350..650)
        assertTrue("$waits", waits[2] in 1400..2600)
        assertTrue("$waits", waits.takeLast(3).all { it in 10_500..19_500 })
        assertTrue("not all at the same beat: $waits", waits.takeLast(3).toSet().size > 1)
        assertTrue(link.link.value.tries > 5)
    }

    @Test
    fun `the network is back, and so is the connection`() = link {
        wire.refuses = IOException("no route")
        wire.all.single().lines.close(IOException("reset"))
        pass(60_000)
        wire.refuses = null
        val before = wire.all.size
        link.networkBack()
        pass(0)
        assertEquals(before + 1, wire.all.size)
        wire.all.last().hello()
        pass(0)
        assertTrue(link.link.value.up)
    }

    @Test
    fun `silence means that it is dead, and a ping that it is not`() = link {
        val c = wire.all.single()
        c.hello()
        repeat(5) {
            pass(20_000)
            c.event("ping", "{}")
        }
        pass(44_000)
        assertEquals(1, wire.all.size)
        pass(1_700)
        assertEquals(2, wire.all.size)
        assertFalse("the dead one is hung up", c.open)
        assertEquals("a ping is told to nobody", 1, heard.size)
    }

    @Test
    fun `after a change of networks a connection has to say something soon`() = link {
        wire.all.single().hello()
        pass(1000)
        link.networkBack()
        pass(21_000)
        assertEquals(1, wire.all.size)
        pass(2_000)
        assertEquals(2, wire.all.size)
    }

    @Test
    fun `a house that does not let this screen in says why`() = link {
        val no = Failed.Refused(401, "signed_out", "Sign in again.")
        wire.refuses = NotLetIn(no)
        wire.all.single().lines.close(IOException("reset"))
        pass(1000)
        assertEquals(no, link.link.value.refused)
        assertTrue(no.signedOut)
    }

    @Test
    fun `while the app is away nothing is open, and then it asks for what it missed`() = link {
        val c = wire.all.single()
        c.hello()
        c.event("changed", """{"what":"favorites"}""", id = "b-41")
        pass(0)
        job.cancel()
        pass(600_000)
        assertFalse(c.open)
        assertEquals(1, wire.all.size)
        job = run()
        pass(0)
        assertEquals("b-41", wire.all.last().last)
        wire.all.last().hello()
        pass(0)
        assertTrue((heard.last() as HouseEvent.Greeting).again)
    }
}

/** Letting a screen in with a code. */
class PairingTest {
    private class House : PairHouse {
        val starts = ArrayDeque<Answer<tallylamp.core.wire.PairStart>>()
        val states = ArrayDeque<Answer<tallylamp.core.wire.PairState>>()
        var boots = ArrayDeque<Answer<tallylamp.core.wire.Boot>>()
        val asked = mutableListOf<String>()
        override suspend fun pair(screen: String, kind: String) = starts.removeFirst().also { asked += "$screen $kind" }
        override suspend fun paired(secret: String) = states.removeFirst().also { asked += secret }
        override suspend fun boot(home: Boolean, start: Boolean) = boots.removeFirst()
        override fun approveAt(code: String) = okhttp3.HttpUrl.Builder().scheme("http").host("tallylamp.local").addPathSegment("pair").addQueryParameter("code", code).build()
    }

    private fun state(word: String) = Good(tallylamp.core.wire.PairState(word))
    private val boot = WireJson.decodeFromString(tallylamp.core.wire.Boot.serializer(), checkNotNull(javaClass.getResource("/golden/boot-pick-profile.json")).readText())
    private val nobody = Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp.")

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun `a code is shown until somebody approves it, and followed by another when it has expired`() = runTest {
        val h = House()
        h.starts += listOf(nobody, Good(tallylamp.core.wire.PairStart("AAAAAA", "one", 100)), Good(tallylamp.core.wire.PairStart("BBBBBB", "two", 200)))
        h.states += listOf(state("waiting"), nobody, nobody, state("waiting"), state("expired"), state("waiting"), state("approved"))
        h.boots += listOf(nobody, Good(boot))
        val steps = mutableListOf<PairStep>()
        h.pairing("Living room TV").collect { steps += it }
        assertEquals(
            listOf(
                PairStep.Trouble(nobody),
                PairStep.Code("AAAAAA", h.approveAt("AAAAAA"), 100),
                PairStep.Trouble(nobody), // once, not at every try
                PairStep.Code("AAAAAA", h.approveAt("AAAAAA"), 100), // it is still good
                PairStep.Code("BBBBBB", h.approveAt("BBBBBB"), 200),
                PairStep.Trouble(nobody),
                PairStep.In(boot),
            ),
            steps,
        )
        assertEquals("Living room TV tv", h.asked.first())
        assertEquals("every two seconds", 5_000L + 7 * 2_000 + 2_000, currentTime)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun `too many codes are waited out`() = runTest {
        val h = House()
        h.starts += listOf(Failed.Refused(429, "too_many_codes", "Too many codes.", 40.seconds), Good(tallylamp.core.wire.PairStart("AAAAAA", "one", 100)))
        h.states += listOf(state("approved"))
        h.boots += Good(boot)
        h.pairing("TV").collect { }
        assertEquals(42_000L, currentTime)
    }
}
