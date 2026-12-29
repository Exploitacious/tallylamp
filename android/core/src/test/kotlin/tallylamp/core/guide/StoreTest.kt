@file:OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)

package tallylamp.core.guide

import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class StoreTest {
    private val now = at("20:10")
    private val clock = FakeClock(now)
    private val block = now.floorDiv(PAGE_SECONDS)

    private fun TestScope.store(source: FakeSource, keep: Int = 120, atOnce: Int = 3) =
        GuideStore("mine", source, backgroundScope, clock, WallClock(UTC), keep = keep, atOnce = atOnce)

    /** Eight rows and three hours from [row], as on the screen. */
    private fun GuideStore.screen(row: Int = 0, t: Long = now, dx: Int = 0, dy: Int = 0) =
        look(row, row + 8, t, t + 3 * HOUR, dx, dy)

    /** (row page, block) of each request. */
    private fun FakeSource.pages() = asked.map { it.offset / PAGE_ROWS to it.from.floorDiv(PAGE_SECONDS) }

    @Test
    fun `the first question is only what is on screen`() = runTest {
        val source = FakeSource(9286)
        source.gate = CompletableDeferred()
        val store = store(source)
        store.screen(t = at("22:10"))
        runCurrent()
        // 22:10 to 01:10 lies in two blocks of four hours, and nothing is known of the list yet.
        assertEquals(listOf(0 to block, 0 to block + 1), source.pages())
        assertEquals(PageRequest("mine", 0, 30, block * PAGE_SECONDS, (block + 1) * PAGE_SECONDS), source.asked[0])
        assertEquals(0, store.total)
        assertEquals("LOADING", store.titleAt(0, at("22:10")))
        source.gate!!.complete(Unit)
        runCurrent()
        assertEquals(9286, store.total)
        assertEquals("c:0", store.channel(0)?.key)
        assertTrue(store.titleAt(0, at("22:10")).startsWith("c0 at "))
    }

    @Test
    fun `it asks ahead of the movement, one request a page`() = runTest {
        data class Case(val name: String, val row: Int, val dx: Int, val dy: Int, val ahead: Pair<Int, Long>)
        listOf(
            Case("down", 56, 0, 1, 2 to block),
            Case("up", 62, 0, -1, 1 to block),
            Case("right", 0, 1, 0, 0 to block + 1),
            Case("left", 0, -1, 0, 0 to block - 1),
        ).forEach { case ->
            val source = FakeSource(900)
            val store = store(source)
            store.screen(case.row, dx = case.dx, dy = case.dy)
            runCurrent()
            store.screen(case.row, dx = case.dx, dy = case.dy)
            runCurrent()
            assertTrue("${case.name}: ${source.pages()}", case.ahead in source.pages())
            assertEquals("${case.name}: no page twice", source.pages().size, source.pages().toSet().size)
            assertTrue(source.asked.all { it.limit == PAGE_ROWS && it.to - it.from == PAGE_SECONDS })
        }
    }

    @Test
    fun `what is ahead waits its turn, what is on screen does not`() = runTest {
        val source = FakeSource(900)
        val store = store(source, atOnce = 1)
        store.screen()
        runCurrent()
        source.asked.clear()
        source.gate = CompletableDeferred()
        store.screen(row = 300, t = at("22:10"), dy = 1)
        runCurrent()
        assertEquals("both blocks of the screen at once, nothing else yet", listOf(10 to block, 10 to block + 1), source.pages())
        assertEquals(2, store.asking)
    }

    @Test
    fun `what was read of an opened channel is gone from the guide the moment it shuts`() = runTest {
        val inner = FakeSource(90)
        val source = GuideSource { inner.page(it).let { p -> p.copy(channels = p.channels.map { c -> if (c.key == "c:1") c.copy(lock = "open") else c }) } }
        val store = GuideStore("all", source, backgroundScope, { at("20:00") }, WallClock(java.util.TimeZone.getTimeZone("UTC")))
        store.look(0, 5, at("20:00"), at("22:00"))
        runCurrent()
        val cell = Cell()
        store.cellAt(1, at("20:00"), cell)
        assertTrue(cell.program != null)
        store.shut()
        store.cellAt(1, at("20:00"), cell)
        assertEquals(null, cell.program)
        assertEquals("shut", store.channel(1)?.lock)
        store.cellAt(0, at("20:00"), cell)
        assertTrue("another channel keeps what it had", cell.program != null)
    }

    @Test
    fun `a request left behind is cancelled and a page is not asked twice while it is coming`() = runTest {
        val source = FakeSource(9286)
        val store = store(source)
        store.screen()
        runCurrent()
        source.gate = CompletableDeferred()
        store.screen(row = 3000, dy = 1)
        runCurrent()
        val coming = source.asked.filter { it.offset == 3000 }
        assertTrue(coming.isNotEmpty())
        source.asked.clear()
        store.screen(row = 3001, dy = 1)
        runCurrent()
        assertTrue("still wanted: not asked again", source.asked.none { it.offset == 3000 })
        store.screen(row = 6000, dy = 1)
        runCurrent()
        assertTrue(source.cancelled.containsAll(coming))
        source.gate!!.complete(Unit)
        runCurrent()
        assertNull("a cancelled page does not arrive", store.channel(3000))
        assertNotNull(store.channel(6000))
        assertNull(store.problem)
    }

    @Test
    fun `the pages used longest ago go first`() = runTest {
        val source = FakeSource(9286)
        val store = store(source, keep = 12)
        for (row in 0..3000 step 300) {
            store.screen(row)
            runCurrent()
            assertTrue("${store.pageCount} pages at row $row", store.pageCount <= 12)
        }
        assertNotNull("here", store.channel(3000))
        assertNull("long ago", store.channel(0))
        // Coming back asks again.
        source.asked.clear()
        store.screen(0)
        runCurrent()
        assertTrue((0 to block) in source.pages())
    }

    @Test
    fun `a page that comes late moves no cursor`() = runTest {
        val source = FakeSource(9286)
        val store = store(source)
        store.screen()
        runCurrent()
        val cursor = GuideCursor(store, WallClock(UTC), clock)
        cursor.open(0)
        source.gate = CompletableDeferred()
        cursor.rows(500)
        cursor.right()
        cursor.right()
        store.screen(row = 500, t = cursor.moment)
        runCurrent()
        val before = cursor.channel to cursor.moment
        assertEquals("LOADING", cursor.on())
        source.gate!!.complete(Unit)
        runCurrent()
        assertEquals(0, cursor.settle())
        assertEquals(before, cursor.channel to cursor.moment)
        assertTrue(cursor.on().startsWith("c500 at "))
    }

    @Test
    fun `after a change the old pages stay on screen until the new ones are here`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen()
        runCurrent()
        source.title = { n, start -> "new c$n at $start" }
        source.version = 2
        source.gate = CompletableDeferred()
        source.asked.clear()
        store.expire()
        runCurrent()
        assertTrue((0 to block) in source.pages())
        assertTrue("the old one is still shown", store.titleAt(0, now).startsWith("c0 at "))
        source.gate!!.complete(Unit)
        runCurrent()
        assertTrue(store.titleAt(0, now).startsWith("new c0"))
    }

    @Test
    fun `an answer from a newer guide has the other pages asked again`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen()
        runCurrent()
        source.version = 2
        source.asked.clear()
        store.screen(row = 90, dy = 1)
        runCurrent()
        source.asked.clear()
        store.screen(row = 0)
        runCurrent()
        assertTrue("page 0 is from before: ${source.pages()}", (0 to block) in source.pages())
    }

    @Test
    fun `a list that changed order is followed by the cursor`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen()
        runCurrent()
        val cursor = GuideCursor(store, WallClock(UTC), clock)
        cursor.open(3)
        // A channel is put in front of the list: everything is one down.
        source.channelAt = { if (it == 0) 5000 else it - 1 }
        source.total = 901
        source.version = 2
        store.expire()
        runCurrent()
        assertEquals(901, store.total)
        assertEquals(1, cursor.settle())
        assertEquals("c:3", store.channel(cursor.channel)?.key)
    }

    @Test
    fun `a shorter list drops what is beyond its end`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen(row = 600)
        runCurrent()
        source.total = 40
        source.version = 2
        store.expire()
        runCurrent()
        assertEquals(40, store.total)
        assertNull(store.channel(600))
        source.asked.clear()
        store.screen()
        runCurrent()
        assertTrue("nothing past the end is asked for", source.asked.none { it.offset > 30 })
    }

    @Test
    fun `rows past the end of a shortened list are not read, also from a page that still holds them`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen(row = 30)
        runCurrent()
        assertNotNull(store.channel(55))
        // The list ends inside that page now, and only another page has said so.
        source.total = 40
        source.version = 2
        store.screen(row = 0, dy = -1)
        store.expire()
        source.gate = CompletableDeferred()
        runCurrent()
        source.gate!!.complete(Unit)
        source.gate = null
        runCurrent()
        assertEquals(40, store.total)
        assertNull(store.channel(55))
        assertEquals(-1, store.indexOfKey("c:55", 0))
        assertEquals(-1, store.indexOfNumber(56))
    }

    @Test
    fun `an answer for other rows is a failure, not asked again at once`() = runTest {
        val answers = FakeSource(900)
        var calls = 0
        val source = GuideSource { request ->
            if (++calls > 200) throw AssertionError("asked again and again")
            answers.page(if (request.offset == 300) request.copy(offset = 0) else request)
        }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        store.screen(row = 300)
        runCurrent()
        assertNotNull(store.problem)
        assertNull(store.channel(300))
        assertTrue("$calls requests", calls < 30)
    }

    @Test
    fun `an empty page inside the list is not asked again and again`() = runTest {
        val answers = FakeSource(900)
        var calls = 0
        val source = GuideSource { request ->
            if (++calls > 200) throw AssertionError("asked again and again")
            val page = answers.page(request)
            if (request.offset == 0) page else page.copy(channels = emptyList(), rows = emptyList())
        }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        store.screen(row = 300)
        runCurrent()
        assertTrue("$calls requests", calls < 30)
        assertEquals(0, store.asking)
        assertNull(store.channel(300))
    }

    @Test
    fun `an empty list asks no more`() = runTest {
        val source = FakeSource(0)
        val store = store(source)
        store.screen()
        runCurrent()
        assertTrue(store.ready)
        assertEquals(0, store.total)
        val asked = source.asked.size
        store.screen(dy = 1)
        runCurrent()
        assertEquals(asked, source.asked.size)
    }

    @Test
    fun `a failed request says why, rests, and is made again`() = runTest {
        val source = FakeSource(900)
        source.failure = IOException("no road to the house")
        val store = store(source)
        var changes = 0
        store.onChange = { changes++ }
        store.screen()
        runCurrent()
        assertEquals("no road to the house", store.problem?.message)
        assertTrue(changes > 0)
        val asked = source.asked.size
        store.screen(dx = 1)
        runCurrent()
        assertEquals("resting", asked, source.asked.size)
        source.failure = null
        advanceTimeBy(4_100)
        runCurrent()
        assertNull(store.problem)
        assertNotNull(store.channel(0))

        source.failure = IOException("again")
        store.screen(row = 300)
        runCurrent()
        source.failure = null
        store.retry()
        runCurrent()
        assertNotNull("retry does not wait", store.channel(300))
    }

    @Test
    fun `a source that gives up by its own clock is a failure, not a lost page`() = runTest {
        val never = CompletableDeferred<Unit>()
        var calls = 0
        val answers = FakeSource(900)
        val source = GuideSource { request ->
            calls++
            if (calls == 1) withTimeout(1_000) { never.await() }
            answers.page(request)
        }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        advanceTimeBy(1_100)
        runCurrent()
        assertNotNull(store.problem)
        advanceTimeBy(5_000)
        runCurrent()
        assertNotNull(store.channel(0))
        assertEquals(0, store.asking)
    }

    @Test
    fun `closing calls everything back and keeps what is here`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen()
        runCurrent()
        source.gate = CompletableDeferred()
        store.screen(row = 300)
        runCurrent()
        store.close()
        runCurrent()
        assertEquals(0, store.asking)
        assertTrue(source.cancelled.isNotEmpty())
        assertNotNull(store.channel(0))
        source.asked.clear()
        source.gate = null
        store.screen(row = 300)
        runCurrent()
        assertNotNull(store.channel(300))
    }

    @Test
    fun `a number is found among the rows here or asked of the source`() = runTest {
        val answers = FakeSource(900)
        val source = object : GuideSource {
            override suspend fun page(request: PageRequest) = answers.page(request)
            override suspend fun indexOf(scope: String, number: Int): Int? = if (number == 700) 699 else null
        }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        assertEquals(4, store.locate(5))
        assertEquals(699, store.locate(700))
        assertNull(store.locate(5000))
    }

    @Test
    fun `left in memory, it goes on when the clock passes what the guide reached`() = runTest {
        data class Case(val name: String, val last: Long, val later: Long)
        listOf(
            Case("half a day of listings, a day later", now + 12 * HOUR, now + DAY),
            Case("four days of listings, five days later", 0, now + 5 * DAY),
        ).forEach { case ->
            clock.time = now
            val source = FakeSource(900)
            source.last = case.last
            val store = store(source)
            store.screen()
            runCurrent()
            val cursor = GuideCursor(store, WallClock(UTC), clock)

            clock.time = case.later
            source.last = if (case.last > 0) case.later + 12 * HOUR else 0
            source.asked.clear()
            cursor.open(0)
            store.screen(t = case.later)
            runCurrent()
            assertTrue("${case.name}: nothing asked", source.asked.isNotEmpty())
            assertTrue("${case.name}: ${store.titleAt(0, case.later)}", store.titleAt(0, case.later).startsWith("c0 at "))
            assertEquals(case.name, Move.MOVED, cursor.right())
            assertTrue("${case.name}: reaches ${store.extent}", store.extent.to >= case.later + 12 * HOUR)
        }
    }

    @Test
    fun `the start of a grid somebody has seen stays where it is past midnight`() = runTest {
        val store = store(FakeSource(900))
        store.screen()
        runCurrent()
        assertEquals(at("-1 00:00"), store.extent.from)
        clock.time = at("1 00:30")
        assertEquals("moving it would move everything", at("-1 00:00"), store.extent.from)
        assertEquals(at("5 00:00"), store.extent.to)
    }

    @Test
    fun `made before the box knew the time, it asks once it does`() = runTest {
        clock.time = now - 30 * DAY
        val source = FakeSource(900)
        val store = store(source)
        clock.time = now
        store.screen()
        runCurrent()
        assertTrue("nothing asked", source.asked.isNotEmpty())
        assertTrue(store.ready)
        assertTrue(store.titleAt(0, now).startsWith("c0 at "))
        assertTrue("the start is today's, not of the wrong clock: ${store.extent}", store.extent.from >= now - 9 * DAY)
    }

    @Test
    fun `a guide that arrived while the clock was wrong does not keep its start`() = runTest {
        clock.time = now - 30 * DAY
        val source = FakeSource(900)
        val store = store(source)
        store.screen(t = clock.time)
        runCurrent()
        assertTrue(store.ready)
        clock.time = now
        store.screen()
        runCurrent()
        assertTrue(store.titleAt(0, now).startsWith("c0 at "))
        assertTrue("${store.extent}", store.extent.from >= now - 9 * DAY)
    }

    @Test
    fun `a saved guide reaches as far as it was told, also when the reach was already read`() = runTest {
        val told = FakeSource(900)
        told.first = at("-2 00:00")
        told.last = at("9 00:00")
        val before = store(told)
        before.screen()
        runCurrent()
        val saved = before.snapshot()

        val store = store(FakeSource(900))
        assertEquals("four days until something says more", at("4 00:00"), store.extent.to)
        store.restore(saved)
        assertEquals(Extent(at("-2 00:00"), at("9 00:00")), store.extent)
    }

    @Test
    fun `the same view is asked further once the guide reaches further`() = runTest {
        val source = FakeSource(900)
        source.last = at("1 08:00")
        val store = store(source)
        store.look(0, 8, at("1 06:00"), at("1 14:00"))
        runCurrent()
        source.asked.clear()
        // Four hours on, what is on now needs the guide to reach past noon.
        clock.time = now + 4 * HOUR
        store.look(0, 8, at("1 06:00"), at("1 14:00"))
        runCurrent()
        assertTrue("${source.pages()}", (0 to at("1 12:00") / PAGE_SECONDS) in source.pages())
    }

    @Test
    fun `a saved guide carries what the server said, not how far this day reached`() = runTest {
        val source = FakeSource(900)
        val store = store(source)
        store.screen()
        runCurrent()
        val saved = store.snapshot()
        assertEquals("the server said nothing", 0L to 0L, saved.first to saved.last)

        source.first = at("-1 00:00")
        source.last = at("2 00:00")
        store.expire()
        runCurrent()
        assertEquals(source.first to source.last, store.snapshot().first to store.snapshot().last)
    }

    /** A source that can also tell where a number is: [places] by number. */
    private class Telling(val answers: FakeSource, val places: (Int) -> Int?) : GuideSource {
        val asked = mutableListOf<Pair<String, Int>>()
        override suspend fun page(request: PageRequest) = answers.page(request)
        override suspend fun indexOf(scope: String, number: Int): Int? {
            asked += scope to number
            return places(number)
        }
    }

    @Test
    fun `a jump to a channel whose page is not here lands on it`() = runTest {
        val source = Telling(FakeSource(9286)) { it - 1 }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        val cursor = GuideCursor(store, WallClock(UTC), clock)
        val viewport = GuideViewport(WallClock(UTC))
        viewport.size(1800f, 480f, 60f, 24f)
        cursor.open(0)
        viewport.follow(cursor, store, true)

        assertEquals(Move.NOT_LOADED, cursor.toNumber(5000))
        val place = store.locate(5000)!!
        assertEquals(listOf("mine" to 5000), source.asked)
        assertEquals(Move.MOVED, cursor.toChannel(place))
        viewport.follow(cursor, store, false)
        store.look(viewport.targetTop, viewport.targetTop + viewport.fullRows, viewport.targetLeft, viewport.targetLeft + viewport.span)
        runCurrent()
        assertEquals(0, cursor.settle())
        assertEquals(5000, store.channel(cursor.channel)?.number)
    }

    @Test
    fun `a number past the end this store knows of is gone to, not to the last row`() = runTest {
        val answers = FakeSource(40)
        val source = Telling(answers) { it - 1 }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        val cursor = GuideCursor(store, WallClock(UTC), clock)
        cursor.open(0)
        // The list grew, and no page has said so yet.
        answers.total = 900
        answers.version = 2
        val place = store.locate(700)!!
        cursor.toChannel(place)
        store.screen(row = cursor.channel)
        runCurrent()
        cursor.settle()
        assertEquals(700, store.channel(cursor.channel)?.number)
    }

    @Test
    fun `a number just past the old end has its page asked, though a short one is here`() = runTest {
        val answers = FakeSource(40)
        val source = Telling(answers) { it - 1 }
        val store = GuideStore("mine", source, backgroundScope, clock, WallClock(UTC))
        store.screen(row = 32) // holds the short page of rows 30 to 39
        runCurrent()
        answers.total = 900
        answers.version = 2
        val place = store.locate(47)!!
        store.screen(row = 38)
        runCurrent()
        assertEquals(47, store.channel(place)?.number)
    }

    @Test
    fun `a place that cannot be is no place`() = runTest {
        val store = GuideStore("mine", Telling(FakeSource(900)) { -1 }, backgroundScope, clock, WallClock(UTC))
        store.screen()
        runCurrent()
        assertNull(store.locate(700))
    }

    @Test
    fun `a house whose list changes with every answer is not asked without end`() = runTest {
        var asked = 0
        val source = object : GuideSource {
            override suspend fun page(request: PageRequest): GuidePage {
                kotlinx.coroutines.delay(20)
                asked++
                val rows = List(request.limit) { ChannelRow("c:${request.offset + it}", "C", request.offset + it, "", "", "", 0, false, "") }
                return GuidePage(request.offset, 900, rows, List(request.limit) { emptyList() }, version = asked.toLong(), first = 0, last = 0)
            }
            override suspend fun indexOf(scope: String, number: Int): Int? = null
        }
        val now = at("20:10")
        val store = GuideStore("mine", source, backgroundScope, FakeClock(now), WallClock(UTC))
        store.look(0, 8, at("22:10"), at("22:10") + 3 * HOUR)
        advanceTimeBy(60_000)
        runCurrent()
        assertTrue("$asked questions in a minute, with nobody touching anything", asked in 5..90)
        assertTrue("and what came is there", store.channel(3) != null)
    }

    @Test
    fun `there is no list of less than nothing`() = runTest {
        val source = object : GuideSource {
            override suspend fun page(request: PageRequest) = GuidePage(0, -1, emptyList(), emptyList(), 1, 0, 0)
            override suspend fun indexOf(scope: String, number: Int): Int? = null
        }
        val now = at("20:10")
        val store = GuideStore("mine", source, backgroundScope, FakeClock(now), WallClock(UTC))
        store.look(0, 8, now, now + 3 * HOUR)
        runCurrent()
        assertEquals(0, store.total)
        GuideCursor(store, WallClock(UTC), FakeClock(now)).down(0, true)
    }
}
