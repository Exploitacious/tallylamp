package tallylamp.core.launcher

import kotlin.random.Random
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.wire.Card

/** Only what is different is written, so that no launcher jumps or blinks. */
class DifferencesTest {
    private fun says(title: String, extra: String? = null) = mapOf("title" to title, "extra" to extra)
    private fun line(row: Long, key: String, title: String = key, shown: Boolean = true) = Line(row, key, shown, says(title))
    private fun want(vararg keys: String) = keys.associateWith { says(it) }

    @Test
    fun `nothing is written when nothing has changed`() {
        assertTrue(changes(listOf(line(1, "a"), line(2, "b")), want("a", "b")).none)
        assertTrue(changes(emptyList(), emptyMap()).none)
    }

    @Test
    fun `of a line that has changed only what has changed is written`() {
        val it = changes(listOf(line(1, "a"), line(2, "b")), mapOf("a" to says("a", "new"), "b" to says("b")))
        assertEquals(Changes(emptyList(), mapOf(1L to mapOf("extra" to "new")), emptyList()), it)
        assertEquals("what is gone is emptied", mapOf(1L to mapOf("extra" to null)), changes(listOf(Line(1, "a", true, says("a", "old"))), want("a")).changed)
    }

    @Test
    fun `what is new comes, what is over goes, and what is there twice is there once`() {
        val it = changes(listOf(line(1, "a"), line(2, "b"), line(3, "b"), line(4, "")), want("b", "c"))
        assertEquals(listOf(1L, 3L, 4L), it.gone)
        assertEquals(listOf(says("c")), it.new)
        assertEquals(emptyMap<Long, Any>(), it.changed)
    }

    @Test
    fun `a line that somebody has taken off is put away, and a new one is made when it is to be there again`() {
        val off = listOf(line(1, "a", shown = false), line(2, "b"))
        assertEquals(Changes(listOf(1), emptyMap(), emptyList()), changes(off, want("b")))
        assertEquals(Changes(listOf(1), emptyMap(), listOf(says("a"))), changes(off, want("a", "b")))
    }

    private fun falls(it: List<Int>) = it.zipWithNext().all { (a, b) -> a > b }

    @Test
    fun `one tile more is one weight written`() {
        val first = weights(listOf(null, null, null, null))
        assertTrue("$first", falls(first))
        assertEquals("as it was", first, weights(first))
        val (a, b, c, d) = first
        fun written(had: List<Int?>) = weights(had).also { assertTrue("$it", falls(it)) }.zip(had).count { (x, y) -> x != y }
        assertEquals("in front", 1, written(listOf(null, a, b, c, d)))
        assertEquals("in the middle", 1, written(listOf(a, null, b, c, d)))
        assertEquals("at the end", 1, written(listOf(a, b, c, d, null)))
        assertEquals("one that moved up", 1, written(listOf(d, a, b, c)))
        assertEquals("one that went", 0, written(listOf(a, c, d)))
        assertEquals("no room between two", listOf(3, 2, 1).size, weights(listOf(10, null, 9)).also { assertTrue(falls(it)) }.size)
        assertEquals(emptyList<Int>(), weights(emptyList()))
        // For years.
        val dice = Random(7)
        var row = first.map<Int, Int?> { it }
        repeat(3000) {
            val next = row.filter { dice.nextInt(6) > 0 }.toMutableList()
            if (dice.nextInt(4) == 0) next.shuffle(dice)
            while (next.size < 20 && dice.nextInt(5) > 0) next.add(dice.nextInt(next.size + 1), null)
            row = weights(next).also { assertTrue("$it", falls(it)) }
        }
    }

    // ---- the order of Watch Next ----

    private val now = 10_000L
    private fun tile(id: String, updated: Long = 0, card: String = id) = Tile(Place.NEXT, id, Kind.EPISODE, id, "", Face(id), Card(card, "episode", id), updated = updated)
    private fun List<Tile>.at() = map { it.watched }

    @Test
    fun `the newest is first, and a next episode stands where it was watched before`() {
        val list = listOf(tile("a", 9000), tile("s:x", card = "s:x/1/3"), tile("b", 7000))
        assertEquals(listOf(9000L, 8000L, 7000L), timed(list, now, seen = mapOf("s:x" to 8000)).at())
        assertEquals("when nobody says, a little after the next one", listOf(9000L, 7061L, 7000L), timed(list, now).at())
        val had = timed(list, now, seen = mapOf("s:x" to 8000)).associateBy { it.key }
        assertEquals("and what was said once holds", listOf(9000L, 8000L, 7000L), timed(list, now + 500, had).at())
        assertTrue("so nobody is asked again", untimed(list, emptyMap()) && !untimed(list, had) && !untimed(listOf(tile("a", 1)), emptyMap()))
        assertTrue("until it is another episode", untimed(listOf(tile("s:x", card = "s:x/1/4")), had))
    }

    @Test
    fun `whatever is said, the order is the house's and nothing is in the future`() {
        fun good(list: List<Tile>, seen: Map<String, Long> = emptyMap()) = timed(list, now, seen = seen).at().also {
            assertTrue("$it", it.zipWithNext().all { (a, b) -> a > b })
            assertTrue("$it", it.all { t -> t <= now })
        }
        good(listOf(tile("a", 9000), tile("b", 9000), tile("c", 9000)))
        good(listOf(tile("a", 12_000), tile("b", 11_000), tile("c", 9_999)))
        good(listOf(tile("s:x"), tile("s:y"), tile("s:z")))
        assertEquals("a time that would stand on the wrong side of another", listOf(9002L, 9001L, 9000L), good(listOf(tile("s:x"), tile("s:y"), tile("b", 9000)), mapOf("s:x" to 100, "s:y" to 200)))
        val dice = Random(5)
        repeat(2000) { good(List(dice.nextInt(12)) { i -> tile("t$i", if (dice.nextInt(3) == 0) 0 else dice.nextLong(1, now)) }.sortedByDescending { it.updated }, (0..12).associate { "t$it" to dice.nextLong(1, now * 2) }) }
    }
}
