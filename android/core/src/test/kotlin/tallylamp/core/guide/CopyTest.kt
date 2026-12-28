package tallylamp.core.guide

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class CopyTest {
    private val now = at("20:10")
    private val wall = WallClock(UTC)
    private val from = copyFrom(now)
    private val to = from + DAY

    private fun whole(count: Int) = runBlocking { FakeSource(count).page(PageRequest("fav", 0, count, from, to)) }

    @Test
    fun `a copy of a list is on the screen before anybody has answered`() {
        val saved = snapshotOf(whole(400), "fav", from, to, now, "tag-1", near = 200)
        assertEquals("tag-1", saved.tag)
        assertEquals("what is on now, around where they are, comes first", 200 / PAGE_ROWS to from / PAGE_SECONDS, saved.pages.first().let { it.rows to it.block })
        val nobody = FakeSource(400).apply { failure = IllegalStateException("away") }
        val store = GuideStore("fav", nobody, CoroutineScope(Dispatchers.Unconfined), FakeClock(now), wall, retryMillis = 1_000_000)
        store.restore(saved)
        assertTrue(store.ready)
        assertEquals(400, store.total)
        val cell = Cell()
        for (row in listOf(0, 199, 200, 230)) {
            store.cellAt(row, now, cell)
            assertEquals("row $row", "c$row at ${cell.start}", cell.program?.title)
        }
        // A program that reaches over the edge of a page is on both of them.
        store.cellAt(3, from + PAGE_SECONDS, cell)
        assertEquals(CellKind.PROGRAM, cell.kind)
    }

    @Test
    fun `a whole list can be put in another order, listings and all`() {
        val list = WholeList(whole(4), from, to)
        assertEquals(listOf("c:0", "c:1", "c:2", "c:3"), list.keys)
        assertEquals(0, list.move(2, 0))
        assertEquals(listOf("c:2", "c:0", "c:1", "c:3"), list.keys)
        assertTrue(list.titleAt(0, now).startsWith("c2 at"))
        assertEquals("past the end is the end", 3, list.move(0, 9))
        assertEquals(listOf("c:0", "c:1", "c:3", "c:2"), list.keys)
        assertEquals(CellKind.LOADING, Cell().also { list.cellAt(9, now, it) }.kind)
    }

    @Test
    fun `near an end of a list that goes round the other end is asked for too`() {
        val source = FakeSource(400)
        val store = GuideStore("fav", source, CoroutineScope(Dispatchers.Unconfined), FakeClock(now), wall)
        store.look(0, 7, now, now + 3 * HOUR)
        assertTrue("a list that ends", source.asked.none { it.offset > 60 })
        store.around = true
        store.look(1, 8, now, now + 3 * HOUR, dy = 1)
        assertTrue("its last rows", source.asked.any { it.offset == 390 })
    }

    @Test
    fun `a channel that is away keeps its place while the others are put in order`() =
        assertEquals(listOf("d", "gone", "a", "b"), reordered(listOf("a", "gone", "b", "d"), listOf("d", "a", "b")))

    @Test
    fun `Undo puts back what its press moved, and nothing that happened since`() {
        val had = listOf("a", "b", "c", "d")
        assertEquals("a and c were taken out, and nothing else has happened", had, putBack(listOf("b", "d"), had, listOf("a", "c")))
        assertEquals("x came in on another screen, and d went", listOf("a", "b", "c", "x"), putBack(listOf("b", "x"), had, listOf("a", "c")))
        assertEquals("what it stood behind is gone too", listOf("c", "d"), putBack(listOf("d"), had, listOf("c")))
        assertEquals("y and z were put in, and z had been there", listOf("z", "a", "x"), putBack(listOf("z", "a", "x", "y"), listOf("z", "a"), listOf("y", "z")))
        assertEquals(emptyList<String>(), putBack(listOf("y"), emptyList(), listOf("y")))
    }

    @Test
    fun `what a PIN has opened is not written down`() {
        val page = whole(3).let { it.copy(channels = it.channels.mapIndexed { i, c -> if (i == 1) c.copy(lock = "open") else c }) }
        val copy = snapshotOf(page, "fav", from, to, now, "tag-1")
        assertTrue("it is on the screen now", copy.pages.any { it.programs[1].isNotEmpty() })
        val written = copy.veiled()
        assertTrue(written.pages.all { it.channels[1].shut && it.programs[1].isEmpty() })
        assertEquals("the rest is as it was", copy.pages.map { it.programs[0] to it.programs[2] }, written.pages.map { it.programs[0] to it.programs[2] })
        assertEquals("tag-1", written.tag)
    }
}
