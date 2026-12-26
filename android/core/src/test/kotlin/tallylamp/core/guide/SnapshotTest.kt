@file:OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)

package tallylamp.core.guide

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class SnapshotTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val now = at("20:10")
    private val clock = FakeClock(now)

    private fun TestScope.store(source: FakeSource, scope: String = "mine") =
        GuideStore(scope, source, backgroundScope, clock, WallClock(UTC))

    private fun TestScope.saved(): GuideSnapshot {
        val store = store(FakeSource(900))
        store.look(0, 8, now, now + 3 * HOUR)
        runCurrent()
        // Far ahead in time: kept in memory, not in the file.
        store.look(0, 8, now + 2 * DAY, now + 2 * DAY + HOUR)
        runCurrent()
        return store.snapshot()
    }

    @Test
    fun `the guide of the moment is written, read and on screen before the network`() = runTest {
        val file = folder.root.resolve("guide.json")
        val saved = saved()
        assertTrue(saved.pages.isNotEmpty())
        assertTrue(saved.pages.all { it.block * PAGE_SECONDS <= now + 2 * PAGE_SECONDS })
        GuideFile.write(file, saved)
        assertNull("nothing left beside it", folder.root.listFiles()!!.firstOrNull { it.name.endsWith(".part") })

        val read = GuideFile.read(file)
        assertNull(read.problem)
        val source = FakeSource(900)
        source.gate = CompletableDeferred()
        source.title = { n, start -> "fresh c$n at $start" }
        val store = store(source)
        store.restore(read.snapshot!!)
        assertTrue(store.ready)
        assertEquals(900, store.total)
        assertEquals("c:0", store.channel(0)?.key)
        assertTrue(store.titleAt(0, now).startsWith("c0 at "))

        store.look(0, 8, now, now + 3 * HOUR)
        runCurrent()
        assertTrue("what was saved is asked for again", source.asked.isNotEmpty())
        assertTrue(store.titleAt(0, now).startsWith("c0 at "))
        source.gate!!.complete(Unit)
        runCurrent()
        assertTrue(store.titleAt(0, now).startsWith("fresh c0"))
    }

    @Test
    fun `a saved guide of another list, or older than what is here, is left alone`() = runTest {
        val saved = saved()
        val other = store(FakeSource(900), scope = "fav")
        other.restore(saved)
        assertNull(other.channel(0))

        val source = FakeSource(900)
        source.title = { n, _ -> "live c$n" }
        val store = store(source)
        store.look(0, 8, now, now + 3 * HOUR)
        runCurrent()
        store.restore(saved)
        assertEquals("live c0", store.titleAt(0, now))

        clock.time = now + 3 * DAY
        val later = store(FakeSource(900))
        later.restore(saved)
        assertNull("days old", later.channel(0))
    }

    @Test
    fun `a file that cannot be used says why and is not an error`() = runTest {
        val good = folder.root.resolve("good.json")
        GuideFile.write(good, saved())
        val text = good.readText()
        data class Case(val name: String, val content: String?, val problem: String?)
        listOf(
            Case("missing", null, null),
            Case("empty", "", "damaged"),
            Case("cut off", text.substring(0, text.length / 2), "damaged"),
            Case("not a guide", "[1,2,3]", "damaged"),
            Case("garbage", "\u0000\u0001 not json", "damaged"),
            Case("another version", text.replace("\"format\":1", "\"format\":2"), "version"),
            Case("no version", """{"scope":"mine","savedAt":1,"total":1}""", "version"),
            Case("rows without channels", """{"format":1,"scope":"mine","savedAt":1,"total":1,"pages":[{"rows":0,"block":1,"channels":[],"programs":[[]]}]}""", "damaged"),
        ).forEach { case ->
            val file = folder.root.resolve("${case.name}.json")
            if (case.content != null) file.writeText(case.content)
            val read = GuideFile.read(file)
            assertNull(case.name, read.snapshot)
            if (case.problem == null) assertNull(case.name, read.problem)
            else assertTrue("${case.name}: ${read.problem}", read.problem!!.contains(case.problem))
        }
        val unknown = folder.root.resolve("newer field.json")
        unknown.writeText(text.replaceFirst("{", "{\"somethingNew\":true,"))
        assertNotNull("a field it does not know is nothing to it", GuideFile.read(unknown).snapshot)
    }

    @Test
    fun `writing over an old file replaces it`() = runTest {
        val file = folder.root.resolve("guide.json")
        file.writeText("old")
        GuideFile.write(file, saved())
        assertNotNull(GuideFile.read(file).snapshot)
    }
}
