package tallylamp.core.guide

import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CursorTest {
    private val now = at("20:10")
    private val clock = FakeClock(now)

    private val evening = programs(
        "17:00" to "Early", "18:00" to "Six", "19:00" to "Seven", "20:00" to "Eight", "20:30" to "Half",
        "21:00" to "Nine", "22:00" to "Ten", until = "23:00",
    )

    /** A film of five and a half hours that began before now, between two short ones. */
    private val long = programs("18:00" to "Before", "19:00" to "Marathon", until = "1 00:30") +
        programs("1 00:30" to "After", until = "1 01:00")

    private fun table(vararg channels: Pair<Int, List<Program>>, gone: Int = -1): Table {
        val table = Table(
            channels.mapIndexed { i, c -> channel(i + 1, c.first) }.toMutableList(),
            channels.map { it.second },
        )
        if (gone >= 0) table.forget(gone)
        return table
    }

    private fun cursor(table: Listings, open: Int = 0, zone: TimeZone = UTC) =
        GuideCursor(table, WallClock(zone), clock).also { it.open(open) }

    /** Runs a line of moves and checks what each lands on. */
    private fun walk(cursor: GuideCursor, vararg steps: Triple<String, Move, String>) {
        steps.forEachIndexed { i, (key, move, title) ->
            val said = when (key) {
                "left" -> cursor.left()
                "right" -> cursor.right()
                "up" -> cursor.up()
                "down" -> cursor.down()
                else -> error(key)
            }
            assertEquals("step $i $key", move, said)
            assertEquals("step $i $key", title, cursor.on())
        }
    }

    private fun ok(key: String, title: String) = Triple(key, Move.MOVED, title)

    @Test
    fun `up and down keep the moment and land on what is on then`() {
        val movies = programs("19:00" to "Film", "21:30" to "Second film", until = "23:00")
        val cursor = cursor(table(0 to evening, 0 to movies, 0 to evening))
        walk(cursor, ok("right", "Half"), ok("right", "Nine"), ok("right", "Ten"))
        val moment = cursor.moment
        walk(cursor, ok("down", "Second film"), ok("down", "Ten"), ok("up", "Second film"), ok("up", "Ten"))
        assertEquals(moment, cursor.moment)
    }

    @Test
    fun `left and right step by program and coming back onto now is being at now`() {
        val cursor = cursor(table(0 to evening))
        assertEquals("Eight", cursor.on())
        walk(cursor, ok("right", "Half"))
        assertFalse(cursor.onNow)
        walk(cursor, ok("left", "Eight"))
        assertTrue("back on what is on now", cursor.onNow)
        assertEquals(now, cursor.moment)
    }

    @Test
    fun `the past ends where the channel keeps nothing`() {
        val cursor = cursor(table(0 to evening))
        walk(cursor, Triple("left", Move.NO_CATCHUP, "Eight"))
        assertTrue(cursor.onNow)
        walk(cursor, ok("right", "Half"), ok("right", "Nine"), ok("left", "Half"), ok("left", "Eight"))
        walk(cursor, Triple("left", Move.NO_CATCHUP, "Eight"))
    }

    @Test
    fun `with catch-up the past goes back to the archive's edge and no further`() {
        // One day of archive: from yesterday 20:10.
        val old = programs("-1 19:00" to "Gone", "-1 20:00" to "Edge", "-1 21:00" to "Kept", until = "17:00") + evening
        val cursor = cursor(table(1 to old))
        walk(cursor, ok("left", "Seven"), ok("left", "Six"), ok("left", "Early"))
        walk(cursor, ok("left", "Kept"))
        // "Kept" runs for twenty hours: screenfuls, back to where it began.
        while (cursor.moment > at("-1 21:00")) assertEquals(Move.MOVED, cursor.left())
        walk(cursor, ok("left", "Edge"))
        assertEquals("cut to what the archive has", at("-1 20:10"), cursor.moment)
        walk(cursor, Triple("left", Move.ARCHIVE_START, "Edge"))
        assertEquals(at("-1 20:10"), cursor.moment)
    }

    @Test
    fun `a program longer than the view is walked a screenful at a time`() {
        val cursor = cursor(table(0 to long))
        cursor.span = 2 * HOUR
        val screen = cursor.span - HALF_HOUR
        walk(cursor, ok("right", "Marathon"))
        assertEquals(now + screen, cursor.moment)
        walk(cursor, ok("right", "Marathon"))
        assertEquals(now + 2 * screen, cursor.moment)
        walk(cursor, ok("right", "After"))
        assertEquals(at("1 00:30"), cursor.moment)
        // Back into its last screenful, not to a start five hours away.
        walk(cursor, ok("left", "Marathon"))
        assertEquals(at("1 00:30") - screen, cursor.moment)
        walk(cursor, ok("left", "Marathon"))
        assertEquals(at("1 00:30") - 2 * screen, cursor.moment)
        walk(cursor, ok("left", "Marathon"))
        assertTrue("stops at now on the way back", cursor.onNow)
    }

    @Test
    fun `stepping through a long program past now stops at now and then goes on`() {
        val cursor = cursor(table(1 to long))
        cursor.span = HOUR
        // Back inside the film that is on, to its start.
        walk(cursor, ok("left", "Marathon"), ok("left", "Marathon"), ok("left", "Marathon"))
        assertEquals(at("19:00"), cursor.moment)
        walk(cursor, ok("right", "Marathon"), ok("right", "Marathon"))
        assertEquals(at("20:00"), cursor.moment)
        walk(cursor, ok("right", "Marathon"))
        assertTrue("stops at now on the way past it", cursor.onNow)
        walk(cursor, ok("right", "Marathon"))
        assertEquals(now + HALF_HOUR, cursor.moment)
    }

    @Test
    fun `a move from now is not taken for crossing it when a second passes`() {
        // A real clock moves between two looks at it.
        var t = now
        val ticking = Clock { t++ }
        val table = table(0 to long)
        val cursor = GuideCursor(table, WallClock(UTC), ticking)
        cursor.span = 2 * HOUR
        cursor.open(0)
        assertEquals(Move.MOVED, cursor.right())
        assertFalse(cursor.onNow)
        assertTrue(cursor.moment > now + HOUR)
    }

    @Test
    fun `a channel without listings is one flat cell walked by screenfuls`() {
        val cursor = cursor(table(0 to evening, 0 to emptyList(), 2 to emptyList()), open = 1)
        assertEquals("NO_LISTINGS", cursor.on())
        walk(cursor, Triple("left", Move.NO_CATCHUP, "NO_LISTINGS"), ok("right", "NO_LISTINGS"))
        assertEquals(now + cursor.span - HALF_HOUR, cursor.moment)
        walk(cursor, ok("left", "NO_LISTINGS"))
        assertTrue(cursor.onNow)
        walk(cursor, ok("down", "NO_LISTINGS"), ok("left", "NO_LISTINGS"))
        assertEquals("with an archive the past is open also without listings", now - cursor.span + HALF_HOUR, cursor.moment)
    }

    @Test
    fun `a hole in the listings can be stood on and left`() {
        val holed = programs("19:00" to "Seven", until = "20:30") + programs("22:00" to "Ten", until = "23:00")
        val cursor = cursor(table(0 to holed))
        walk(cursor, ok("right", "GAP"))
        assertEquals(at("20:30"), cursor.moment)
        walk(cursor, ok("right", "Ten"), ok("left", "GAP"), ok("left", "Seven"))
    }

    @Test
    fun `holes of a few minutes are the provider rounding and are not stood on`() {
        val rounded = programs("19:00" to "Seven", until = "20:28") + programs("20:30" to "Half", until = "21:00")
        val cursor = cursor(table(0 to rounded))
        walk(cursor, ok("right", "Half"), ok("left", "Seven"))
    }

    @Test
    fun `overlapping and repeated entries leave one program at every moment`() {
        val messy = listOf(
            Program(at("20:00"), at("21:00"), "First"),
            Program(at("20:00"), at("20:30"), "Same start"),
            Program(at("20:30"), at("20:45"), "Inside"),
            Program(at("20:45"), at("21:30"), "Overlaps"),
            Program(at("22:00"), at("22:00"), "Nothing long"),
        )
        val table = table(0 to messy)
        assertEquals("First", table.titleAt(0, at("20:59")))
        assertEquals("Overlaps", table.titleAt(0, at("21:00")))
        assertEquals("GAP", table.titleAt(0, at("22:00")))
    }

    @Test
    fun `a row that is not here is walked forward but not back`() {
        val cursor = cursor(table(1 to evening, 1 to evening, gone = 1), open = 1)
        assertEquals("LOADING", cursor.on())
        assertEquals(Move.NOT_LOADED, cursor.left())
        assertTrue(cursor.onNow)
        assertEquals(Move.MOVED, cursor.right())
        assertEquals(now + cursor.span - HALF_HOUR, cursor.moment)
        assertEquals("a jump into the past waits for the row", Move.NOT_LOADED, cursor.days(-1))
        assertEquals(Move.MOVED, cursor.days(1))
    }

    @Test
    fun `rows move by one, by page and stop at the ends`() {
        val table = table(*Array(20) { 0 to evening })
        val cursor = cursor(table)
        data class Step(val move: () -> Move, val said: Move, val row: Int)
        listOf(
            Step({ cursor.up() }, Move.FIRST_ROW, 0),
            Step({ cursor.rows(8) }, Move.MOVED, 8),
            Step({ cursor.rows(8) }, Move.MOVED, 16),
            Step({ cursor.rows(8) }, Move.MOVED, 19),
            Step({ cursor.down() }, Move.LAST_ROW, 19),
            Step({ cursor.rows(-8) }, Move.MOVED, 11),
            Step({ cursor.toChannel(500) }, Move.MOVED, 19),
            Step({ cursor.toChannel(-3) }, Move.MOVED, 0),
            Step({ cursor.toNumber(7) }, Move.MOVED, 6),
            Step({ cursor.toNumber(700) }, Move.NOT_LOADED, 6),
        ).forEachIndexed { i, step ->
            assertEquals("step $i", step.said, step.move())
            assertEquals("step $i", step.row, cursor.channel)
        }
    }

    @Test
    fun `an empty list has nowhere to go`() {
        val cursor = cursor(table())
        listOf(cursor.down(), cursor.up(), cursor.left(), cursor.right(), cursor.days(1), cursor.toChannel(0))
            .forEach { assertEquals(Move.NO_CHANNELS, it) }
        assertEquals(0, cursor.settle())
    }

    @Test
    fun `a held key goes faster`() {
        val cursor = cursor(table(*Array(200) { 1 to evening }))
        listOf(0 to 1, 7 to 1, 8 to 2, 23 to 2, 24 to 4, 47 to 4, 48 to 8, 500 to 8).forEach { (repeat, rows) ->
            assertEquals("repeat $repeat", rows, cursor.stride(repeat))
        }
        cursor.down(30)
        assertEquals(4, cursor.channel)
        // Sideways: a screenful at a time, whatever the programs are.
        assertEquals(Move.MOVED, cursor.right(repeat = 12))
        assertEquals(now + cursor.span - HALF_HOUR, cursor.moment)
        assertEquals(Move.MOVED, cursor.left(repeat = 12))
        assertTrue(cursor.onNow)
        assertEquals(Move.MOVED, cursor.left(repeat = 12))
        assertEquals(now - cursor.span + HALF_HOUR, cursor.moment)
    }

    @Test
    fun `the guide ends where the listings end`() {
        val table = Table(mutableListOf(channel(1)), listOf(evening), from = at("16:00"), to = at("23:00"))
        val cursor = cursor(table)
        walk(cursor, ok("right", "Half"), ok("right", "Nine"), ok("right", "Ten"))
        walk(cursor, Triple("right", Move.GUIDE_END, "Ten"))
        assertEquals(Move.GUIDE_END, cursor.jump(at("1 12:00")))
        assertEquals(at("23:00") - 1, cursor.moment)
    }

    @Test
    fun `days and times of day are by the clock on the wall`() {
        val zone = TimeZone.getTimeZone("America/New_York")
        val wall = WallClock(zone)
        // 2027-03-14 02:00 in New York jumps to 03:00: that day has 23 hours.
        val saturdayNoon = wall.timeOn(wall.daysOn(wall.midnight(now), 77), 12, 0)
        clock.time = saturdayNoon
        val table = Table(mutableListOf(channel(1, 7)), listOf(emptyList()), from = saturdayNoon - 3 * DAY, to = saturdayNoon + 9 * DAY)
        val cursor = cursor(table, zone = zone)
        assertEquals(Move.MOVED, cursor.days(1))
        assertEquals("noon again", 23 * HOUR, cursor.moment - saturdayNoon)
        assertEquals(Move.MOVED, cursor.toTime(20))
        assertEquals(wall.timeOn(cursor.moment, 20, 0), cursor.moment)
        assertEquals(31 * HOUR, cursor.moment - saturdayNoon)
        assertEquals(Move.MOVED, cursor.toDay(saturdayNoon + 3 * DAY))
        assertEquals(wall.timeOn(saturdayNoon + 3 * DAY, 20, 0), cursor.moment)
        assertEquals(Move.MOVED, cursor.days(-3))
        assertEquals(wall.timeOn(saturdayNoon, 20, 0), cursor.moment)
        cursor.toNow()
        assertEquals(saturdayNoon, cursor.moment)
    }

    @Test
    fun `a jump into the past says why it cannot or how far it got`() {
        val cursor = cursor(table(0 to evening, 2 to evening))
        assertEquals(Move.NO_CATCHUP, cursor.days(-1))
        assertEquals(now, cursor.moment)
        assertEquals("what is on now began before now and can be gone back to", Move.MOVED, cursor.jump(at("20:00")))
        assertEquals(at("20:00"), cursor.moment)
        cursor.toNow()
        cursor.down()
        assertEquals(Move.ARCHIVE_START, cursor.days(-5))
        assertEquals(now - 2 * DAY, cursor.moment)
        assertEquals("already there", Move.ARCHIVE_START, cursor.days(-1))
        assertEquals(now - 2 * DAY, cursor.moment)
    }

    @Test
    fun `the past of a row reached from another is not stepped out of backwards`() {
        val cursor = cursor(table(2 to evening, 0 to evening))
        walk(cursor, ok("left", "Seven"), ok("left", "Six"))
        walk(cursor, ok("down", "Six"), Triple("left", Move.NO_CATCHUP, "Six"), ok("right", "Seven"))
    }

    @Test
    fun `now goes on and the moment with it`() {
        val cursor = cursor(table(0 to evening))
        clock.time = at("20:31")
        assertEquals("Half", cursor.on())
        cursor.right()
        clock.time = at("21:05")
        assertEquals("a moment that was chosen stays", "Nine", cursor.on())
        assertEquals(at("21:00"), cursor.moment)
    }

    @Test
    fun `when the list changes the cursor goes with its channel`() {
        val channels = mutableListOf(channel(1), channel(2), channel(3))
        val table = Table(channels, List(3) { evening })
        val cursor = cursor(table, open = 1)
        assertEquals(0, cursor.settle())
        channels.add(0, channel(9))
        assertEquals(1, cursor.settle())
        assertEquals(2, cursor.channel)
        channels.removeAt(2) // the channel itself is gone: stay in the place
        assertEquals(0, cursor.settle())
        assertEquals("c:3", table.channel(cursor.channel)?.key)
        channels.removeAt(2)
        assertEquals("past the end of a shorter list", -1, cursor.settle())
        assertEquals(1, cursor.channel)
    }
}
