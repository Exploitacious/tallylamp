package tallylamp.core.browse

import java.time.ZoneId
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Test

internal val ROOM: ZoneId = ZoneId.of("America/New_York")

/** Saturday, December 26 2026, in the living room. */
internal fun at(hour: Int, minute: Int = 0, day: Int = 26): Long = ZonedDateTime.of(2026, 12, day, hour, minute, 0, 0, ROOM).toEpochSecond()

class SayTest {
    private val say = Say(zone = ROOM)
    private val now = at(19, 0)

    @Test
    fun timesAreSaidTheWayPeopleSayThem() {
        assertEquals("8:30 PM", say.clock(at(20, 30)))
        assertEquals("20:30", Say(h24 = true, zone = ROOM).clock(at(20, 30)))
        assertEquals("12:05 AM", say.clock(at(0, 5)))
        assertEquals("12:00 PM", say.clock(at(12)))
        assertEquals("8 PM", say.hour(at(20)))
        assertEquals("8:00 to 9:30 PM", say.range(at(20), at(21, 30)))
        assertEquals("11:00 AM to 1:00 PM", say.range(at(11), at(13)))
    }

    @Test
    fun aDayIsOneOnTheWallAndNotTwentyFourHours() {
        assertEquals("Tomorrow", say.day(at(0, 30, day = 27), at(23, 50)))
        assertEquals("Yesterday 11:00 PM", say.time(at(23, 0, day = 25), at(0, 10)))
        assertEquals("Wednesday", say.day(at(9, 0, day = 30), now))
        assertEquals("Mon Dec 7", say.day(at(9, 0, day = 7), now))
    }

    @Test
    fun aroundNowItIsMinutesAndLaterATime() {
        assertEquals("In 42 min", say.around(at(19, 42), now))
        assertEquals("Starting now", say.around(now + 20, now))
        assertEquals("Started 25 min ago", say.around(at(18, 35), now))
        assertEquals("9:00 PM", say.around(at(21), now))
    }

    @Test
    fun lengthsPlacesAndNumbers() {
        assertEquals("42 min left", Say.left(42 * 60))
        assertEquals("1 h 5 min", Say.span(65 * 60))
        assertEquals("1:14:22", Say.place(4462.0))
        assertEquals("4:18", Say.place(258.9))
        assertEquals("117,023 movies", Say.many(117_023, "movie"))
        assertEquals("Dec 4, 2019", Say.date("2019-12-04"))
        assertEquals("S2 E4", Say.episode("s:x/2/4"))
        assertEquals("MU", Say.team("Marlow United"))
        assertEquals("LUM", Say.team("Lumberjacks"))
    }

    @Test
    fun aGameBelongsToItsHour() {
        assertEquals(at(19), say.slot(at(19, 10)))
        assertEquals("two minutes before eight is eight", at(20), say.slot(at(19, 58)))
    }
}
